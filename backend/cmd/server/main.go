// Command server is the hosted YAP server (PostgreSQL, accounts, sync).
package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/config"
	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/handler"
	"github.com/emre-tiryaki/YAP/backend/internal/mail"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/realtime"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/webpages"
)

// purgeLoop purges old soft-deleted rows at start and then every 24 hours.
func purgeLoop(ctx context.Context, svc *service.SyncService) {
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	for {
		if err := svc.Purge(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Printf("purge: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.LoadServer()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}
	db, err := database.NewPostgres(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database error: %v", err)
	}
	defer db.Close()

	var sender mail.Sender = &mail.LogSender{}
	if cfg.MailMode == "smtp" {
		sender = mail.SMTPSender{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser,
			Password: cfg.SMTPPassword, From: cfg.SMTPFrom}
	}

	authSvc := service.NewAuthService(db, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), sender, cfg.PublicURL)

	invSvc := service.NewInvitationService(authSvc, pgrepo.NewInvitationRepository())
	sessionSvc := service.NewSessionService(db, pgrepo.NewSessionRepository(), pgrepo.NewRoleRepository())

	mux := http.NewServeMux()
	limiter := handler.NewLimiter()
	authH := handler.NewAuthHandler(authSvc, limiter, cfg.TrustProxy)
	authH.Register(mux)
	invH := handler.NewInvitationHandler(handler.ServerSessions(authSvc, sessionSvc), invSvc, authSvc,
		limiter, cfg.TrustProxy, cfg.MailMode == "log")
	invH.Register(mux)
	webpages.New(authSvc, authH.AllowResetConfirm).WithInvitations(invSvc, invH.AllowInfo, invH.AllowAccept).Register(mux)
	sessions := handler.ServerSessions(authSvc, sessionSvc)
	registerWorkspaceRoutes(mux, db, sessions)
	hub := realtime.NewHub()
	go realtime.Listen(ctx, cfg.DatabaseURL, hub)
	syncSvc, err := registerSyncRoutes(ctx, mux, db, sessions, authSvc, sessionSvc, hub)
	if err != nil {
		log.Fatalf("sync error: %v", err)
	}
	go purgeLoop(ctx, syncSvc)
	mux.HandleFunc("GET /healthz", handler.Healthz(db))

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx) // exiting anyway
	}()

	log.Printf("server listening on %s", cfg.Addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

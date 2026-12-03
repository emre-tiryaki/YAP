package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/config"
	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/github"
	"github.com/emre-tiryaki/YAP/backend/internal/handler"
	"github.com/emre-tiryaki/YAP/backend/internal/llm"
	"github.com/emre-tiryaki/YAP/backend/internal/repofetch"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
	"github.com/emre-tiryaki/YAP/backend/internal/secrets"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/storage"
	"github.com/emre-tiryaki/YAP/backend/internal/syncclient"
	"github.com/emre-tiryaki/YAP/backend/internal/webui"
)

func main() {
	log.Println("Server is starting...")
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	db, err := database.New(ctx, cfg.DBPath)
	if err != nil {
		log.Fatalf("Database error: %v", err)
	}
	defer db.Close()

	log.Println("Database has started!")

	sessionRepo := repository.NewSessionRepository()
	projectRepo := repository.NewProjectRepository()
	taskRepo := repository.NewTaskRepository()
	commentRepo := repository.NewCommentRepository()

	roleRepo := repository.NewRoleRepository()
	sessionSvc := service.NewSessionService(db, sessionRepo, roleRepo)
	session, err := sessionSvc.Bootstrap(ctx, cfg.DisplayName)
	if err != nil {
		log.Fatalf("Session error: %v", err)
	}

	identity := service.NewIdentity(session)
	settingsRepo := repository.NewSettingsRepository()
	accessRepo := repository.NewAccessRepository()
	projectSvc := service.NewProjectService(db, projectRepo, settingsRepo).WithAccess(accessRepo)
	taskSvc := service.NewTaskService(db, projectRepo, taskRepo, repository.NewTaskActivityRepository())
	commentSvc := service.NewCommentService(db, taskRepo, commentRepo)
	labelSvc := service.NewLabelService(db, projectRepo, repository.NewLabelRepository())
	workspaceSvc := service.NewWorkspaceService(db, repository.NewWorkspaceRepository())

	store, err := storage.NewFS(cfg.ResourcesPath)
	if err != nil {
		log.Fatalf("Resource storage error: %v", err)
	}
	resourceRepo := repository.NewResourceRepository()
	resourceSvc := service.NewResourceService(db, resourceRepo, taskRepo, store)
	settingsSvc := service.NewSettingsService(db, settingsRepo)
	aiRepo := repository.NewAIRepository()
	aiKeys := secrets.NewAIKeyring()
	router := llm.NewRouter()
	aiConnSvc := service.NewAIConnectionService(db, aiRepo, aiKeys, router)
	fetcher := repofetch.NewFetcher(repofetch.NewGit(), repofetch.DefaultLimits)
	githubSvc := service.NewGitHubService(github.New(cfg.GitHubClientID), secrets.NewKeyring(), fetcher.GitAvailable())
	repositorySvc := service.NewRepositoryService(db, repository.NewRepoRepository(), resourceSvc, githubSvc,
		settingsRepo, store, fetcher)
	go repositorySvc.Run(ctx, identity.Current)

	activityRepo := repository.NewTaskActivityRepository()
	aiPrompt := service.NewAIPrompt(db, service.AIContextSources{
		Tasks: taskRepo, Activity: activityRepo, Comments: commentRepo, Projects: projectRepo,
		Resources: resourceSvc, Repos: repositorySvc, Placement: aiRepo,
	})
	aiChatSvc := service.NewAIChatService(db, aiRepo, aiConnSvc, aiPrompt, settingsRepo, router)
	if err := aiChatSvc.RecoverInterrupted(ctx); err != nil {
		log.Fatalf("AI recovery error: %v", err)
	}
	aiChatSvc.Start(ctx)

	accountSvc := service.NewAccountService(db, repository.NewAccountRepository(), resourceRepo,
		repository.NewWorkspaceRepository(), settingsRepo, store, cfg.DisplayName).WithAI(aiRepo, aiKeys, aiChatSvc)

	sessions := handler.LocalSessions(identity.Current, sessionSvc)
	mux := http.NewServeMux()
	handler.NewWorkspaceListHandler(identity.Current, sessionSvc).Register(mux)
	mux.HandleFunc("/hello-world", handler.HelloWorld)
	handler.NewWorkspaceHandler(sessions, workspaceSvc).Register(mux)
	handler.NewProjectHandler(sessions, projectSvc).Register(mux)
	handler.NewTaskHandler(sessions, taskSvc).Register(mux)
	handler.NewCommentHandler(sessions, commentSvc).Register(mux)
	handler.NewLabelHandler(sessions, labelSvc).Register(mux)
	handler.NewRoleHandler(sessions, service.NewRoleService(db, roleRepo)).Register(mux)
	handler.NewAccessHandler(sessions, service.NewAccessService(db, accessRepo, projectRepo)).Register(mux)
	handler.NewTeamHandler(sessions, service.NewTeamService(db, repository.NewTeamRepository())).Register(mux)
	handler.NewMemberHandler(sessions, service.NewMemberService(db, repository.NewMemberRepository(), roleRepo)).Register(mux)
	handler.NewResourceHandler(sessions, resourceSvc).Register(mux)
	handler.NewRepositoryHandler(sessions, repositorySvc).Register(mux)
	handler.NewGitHubHandler(identity.Current, githubSvc).Register(mux)
	handler.NewSettingsHandler(identity.Current, settingsSvc).Register(mux)
	handler.NewAIHandler(identity.Current, aiChatSvc, aiConnSvc).Register(mux)
	handler.NewAccountHandler(identity.Current, accountSvc).Register(mux)

	keyring := secrets.NewServerKeyring()
	syncHub := syncclient.NewHub()
	engine := syncclient.NewEngine(ctx, db, cfg.ServerURL, identity.Current, keyring, syncHub)
	serverAccountSvc := service.NewServerAccountService(db, repository.NewLocalAccountRepository(), accountSvc, sessionSvc,
		identity, engine, keyring, cfg.ServerURL, filepath.Join(filepath.Dir(cfg.DBPath), "backups"))
	handler.NewServerAccountHandler(serverAccountSvc).Register(mux)
	handler.NewSyncStatusHandler(engine, syncHub).Register(mux)
	engine.Resume()
	proxy := syncclient.NewProxy(engine)
	mux.HandleFunc("POST /api/workspaces", handler.CreateTeamWorkspace(proxy))
	go service.NewLocalPurgeService(db, repository.NewPurgeRepository()).Run(ctx)
	handler.NewSearchHandler(sessions, service.NewSearchService(db, repository.NewSearchRepository())).Register(mux)

	mux.Handle("/", webui.Handler())

	workspaceKind := func(ctx context.Context, ws string) string {
		var kind string
		_ = db.QueryRowContext(ctx, `SELECT kind FROM workspaces WHERE id = ? AND deleted_at IS NULL`, ws).Scan(&kind) // no row: unknown
		return kind
	}
	routed := handler.TeamRouting(workspaceKind, proxy, mux)

	srv := &http.Server{
		Addr:              "127.0.0.1:" + cfg.Port, // local only: the API has no auth
		Handler:           handler.LocalOnly(cfg.Port, os.Getenv("YAP_DEV") == "1", routed),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx) // exiting anyway
	}()

	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listening on http://localhost:%s", cfg.Port)
	if cfg.OpenBrowser {
		webui.OpenBrowser("http://localhost:" + cfg.Port)
	}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
	engine.Stop()
	repositorySvc.Wait()
	aiChatSvc.Wait()
}

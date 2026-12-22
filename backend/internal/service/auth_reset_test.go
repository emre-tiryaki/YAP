package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/mail"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

func resetToken(t *testing.T, m *mail.LogSender) string {
	t.Helper()
	_, tok, ok := strings.Cut(m.Last().Body, "https://yap.test/reset/")
	if !ok {
		t.Fatalf("no reset link in %q", m.Last().Body)
	}
	return strings.Fields(tok)[0]
}

func TestPasswordReset(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnv(t)
	r := e.register(t, "ada@example.com")
	login, _ := e.svc.Login(ctx, "ada@example.com", goodPassword, "a")

	// Unknown email: nothing sent, no error.
	if err := e.svc.RequestPasswordReset(ctx, "who@example.com"); err != nil || e.mail.Last().To != "" {
		t.Fatalf("unknown email: err=%v mail=%+v", err, e.mail.Last())
	}
	if err := e.svc.RequestPasswordReset(ctx, " ADA@example.com "); err != nil || e.mail.Last().To != "ada@example.com" {
		t.Fatalf("known email: err=%v mail=%+v", err, e.mail.Last())
	}
	tok := resetToken(t, e.mail)

	if err := e.svc.ConfirmPasswordReset(ctx, tok, "short"); !errors.Is(err, service.ErrInvalidInput) {
		t.Errorf("short password err = %v", err)
	}
	if err := e.svc.ConfirmPasswordReset(ctx, tok, "a brand new password"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.Authenticate(ctx, login.Token); !errors.Is(err, service.ErrUnauthenticated) {
		t.Errorf("old token still works: %v", err)
	}
	if _, err := e.svc.Login(ctx, "ada@example.com", goodPassword, ""); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Errorf("old password err = %v", err)
	}
	if res, err := e.svc.Login(ctx, "ada@example.com", "a brand new password", ""); err != nil || res.UserID != r.UserID {
		t.Errorf("new password login = %+v %v", res, err)
	}
	if err := e.svc.ConfirmPasswordReset(ctx, tok, "another new password"); !errors.Is(err, service.ErrResetInvalid) {
		t.Errorf("reuse err = %v", err)
	}
	if err := e.svc.ConfirmPasswordReset(ctx, "unknown", "another new password"); !errors.Is(err, service.ErrResetInvalid) {
		t.Errorf("unknown token err = %v", err)
	}
}

func TestPasswordResetExpires(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnv(t)
	e.register(t, "ada@example.com")
	e.svc.RequestPasswordReset(ctx, "ada@example.com")
	tok := resetToken(t, e.mail)

	*e.clock = e.clock.Add(time.Hour)
	if err := e.svc.ConfirmPasswordReset(ctx, tok, "a brand new password"); !errors.Is(err, service.ErrResetInvalid) {
		t.Errorf("expired err = %v", err)
	}
	if _, err := e.svc.Login(ctx, "ada@example.com", goodPassword, ""); err != nil {
		t.Errorf("password changed by expired reset: %v", err)
	}
}

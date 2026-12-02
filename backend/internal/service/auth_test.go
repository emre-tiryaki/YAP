package service_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/mail"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

type authEnv struct {
	db    *sql.DB
	svc   *service.AuthService
	mail  *mail.LogSender
	clock *time.Time
}

func newAuthEnv(t *testing.T) authEnv {
	t.Helper()
	db := testdb.Postgres(t)
	m := &mail.LogSender{}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	e := authEnv{db: db, mail: m, clock: &now}
	e.svc = service.NewAuthService(db, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), m, "https://yap.test").WithClock(func() time.Time { return *e.clock })
	return e
}

const goodPassword = "correct horse battery"

func (e authEnv) register(t *testing.T, email string) service.Registered {
	t.Helper()
	r, err := e.svc.Register(context.Background(), email, goodPassword, "Ada")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	return r
}

func count(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRegister(t *testing.T) {
	e := newAuthEnv(t)
	r := e.register(t, "  Ada@Example.COM ")

	checks := []struct {
		name  string
		query string
		args  []any
		want  int
	}{
		{"user", `SELECT COUNT(*) FROM users WHERE id = $1 AND display_name = 'Ada'`, []any{r.UserID}, 1},
		{"account", `SELECT COUNT(*) FROM accounts WHERE user_id = $1 AND email = 'ada@example.com' AND password_hash LIKE '$argon2id$%'`, []any{r.UserID}, 1},
		{"workspace", `SELECT COUNT(*) FROM workspaces WHERE id = $1 AND kind = 'personal' AND name = 'Personal'`, []any{r.PersonalWorkspaceID}, 1},
		{"sync row", `SELECT COUNT(*) FROM workspace_sync WHERE workspace_id = $1`, []any{r.PersonalWorkspaceID}, 1},
		{"roles", `SELECT COUNT(*) FROM roles WHERE workspace_id = $1`, []any{r.PersonalWorkspaceID}, 4},
		{"owner membership", `SELECT COUNT(*) FROM memberships m JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id
			WHERE m.workspace_id = $1 AND m.user_id = $2 AND r.system_key = 'owner'`, []any{r.PersonalWorkspaceID, r.UserID}, 1},
	}
	for _, c := range checks {
		if got := count(t, e.db, c.query, c.args...); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestRegisterRejects(t *testing.T) {
	e := newAuthEnv(t)
	e.register(t, "taken@example.com")
	tests := []struct {
		name, email, pw, display string
		want                     error
	}{
		{"taken", "TAKEN@example.com", goodPassword, "Bo", service.ErrEmailTaken},
		{"no at", "nope", goodPassword, "Bo", service.ErrInvalidInput},
		{"two at", "a@b@c", goodPassword, "Bo", service.ErrInvalidInput},
		{"empty local", "@c.d", goodPassword, "Bo", service.ErrInvalidInput},
		{"short password", "x@example.com", "123456789", "Bo", service.ErrInvalidInput},
		{"blank name", "x@example.com", goodPassword, "   ", service.ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := e.svc.Register(context.Background(), tt.email, tt.pw, tt.display)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
	if n := count(t, e.db, `SELECT COUNT(*) FROM users`); n != 1 {
		t.Errorf("users = %d, want 1 (failed registrations must not leave rows)", n)
	}
}

func TestLoginAndAuthenticate(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnv(t)
	r := e.register(t, "ada@example.com")

	res, err := e.svc.Login(ctx, "ADA@example.com", goodPassword, "  Laptop ")
	if err != nil {
		t.Fatal(err)
	}
	if res.UserID != r.UserID || res.PersonalWorkspaceID != r.PersonalWorkspaceID || res.DisplayName != "Ada" || res.Token == "" {
		t.Errorf("login = %+v", res)
	}
	uid, tokenID, err := e.svc.Authenticate(ctx, res.Token)
	if err != nil || uid != r.UserID || tokenID == "" {
		t.Fatalf("Authenticate = %q %q %v", uid, tokenID, err)
	}

	devs, err := e.svc.Devices(ctx, r.UserID, tokenID)
	if err != nil || len(devs) != 1 || devs[0].DeviceName != "Laptop" || !devs[0].Current || devs[0].LastUsedAt == "" {
		t.Fatalf("devices = %+v %v", devs, err)
	}

	// last_used_at moves only after 5 minutes.
	first := devs[0].LastUsedAt
	*e.clock = e.clock.Add(time.Minute)
	e.svc.Authenticate(ctx, res.Token)
	devs, _ = e.svc.Devices(ctx, r.UserID, tokenID)
	if devs[0].LastUsedAt != first {
		t.Errorf("last_used_at moved within 5 minutes")
	}
	*e.clock = e.clock.Add(10 * time.Minute)
	e.svc.Authenticate(ctx, res.Token)
	devs, _ = e.svc.Devices(ctx, r.UserID, tokenID)
	if devs[0].LastUsedAt == first {
		t.Errorf("last_used_at did not move after 11 minutes")
	}

	if _, _, err := e.svc.Authenticate(ctx, "bogus"); !errors.Is(err, service.ErrUnauthenticated) {
		t.Errorf("bogus token err = %v", err)
	}
	if _, _, err := e.svc.Authenticate(ctx, ""); !errors.Is(err, service.ErrUnauthenticated) {
		t.Errorf("empty token err = %v", err)
	}
}

func TestLoginDefaultDeviceName(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnv(t)
	r := e.register(t, "ada@example.com")
	if _, err := e.svc.Login(ctx, "ada@example.com", goodPassword, ""); err != nil {
		t.Fatal(err)
	}
	devs, _ := e.svc.Devices(ctx, r.UserID, "")
	if len(devs) != 1 || devs[0].DeviceName != "Device" {
		t.Errorf("devices = %+v", devs)
	}
}

func TestLoginFails(t *testing.T) {
	e := newAuthEnv(t)
	e.register(t, "ada@example.com")
	for name, c := range map[string][2]string{
		"wrong password": {"ada@example.com", "wrong password!!"},
		"unknown email":  {"who@example.com", goodPassword},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.svc.Login(context.Background(), c[0], c[1], "x")
			if !errors.Is(err, service.ErrInvalidCredentials) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestLogoutAndRevoke(t *testing.T) {
	ctx := context.Background()
	e := newAuthEnv(t)
	r := e.register(t, "ada@example.com")
	a, _ := e.svc.Login(ctx, "ada@example.com", goodPassword, "a")
	b, _ := e.svc.Login(ctx, "ada@example.com", goodPassword, "b")
	_, aID, _ := e.svc.Authenticate(ctx, a.Token)
	_, bID, _ := e.svc.Authenticate(ctx, b.Token)

	if err := e.svc.Logout(ctx, r.UserID, aID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.Authenticate(ctx, a.Token); !errors.Is(err, service.ErrUnauthenticated) {
		t.Errorf("after logout err = %v", err)
	}

	other := e.register(t, "bob@example.com")
	if err := e.svc.RevokeDevice(ctx, other.UserID, bID); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("revoking foreign token err = %v, want ErrNotFound", err)
	}
	if err := e.svc.RevokeDevice(ctx, r.UserID, bID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.Authenticate(ctx, b.Token); !errors.Is(err, service.ErrUnauthenticated) {
		t.Errorf("after revoke err = %v", err)
	}
	if err := e.svc.RevokeDevice(ctx, r.UserID, bID); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("second revoke err = %v, want ErrNotFound", err)
	}
}

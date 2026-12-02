package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type invEnv struct {
	authEnv
	inv      *service.InvitationService
	sessions *service.SesionService
	owner    service.Registered
	wsID     string
}

func newInvEnv(t *testing.T) invEnv {
	t.Helper()
	e := invEnv{authEnv: newAuthEnv(t)}
	e.inv = service.NewInvitationService(e.svc, pgrepo.NewInvitationRepository())
	e.sessions = service.NewSessionService(e.db, pgrepo.NewSessionRepository(), pgrepo.NewRoleRepository())
	e.owner = e.register(t, "owner@example.com")
	ws, err := e.svc.CreateTeamWorkspace(context.Background(), e.owner.UserID, "  Team  ")
	if err != nil {
		t.Fatal(err)
	}
	e.wsID = ws.ID
	return e
}

func (e invEnv) session(t *testing.T, userID, wsID string) model.Session {
	t.Helper()
	s, err := e.sessions.ForWorkspace(context.Background(), userID, wsID)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (e invEnv) roleID(t *testing.T, key string) string {
	t.Helper()
	var id string
	if err := e.db.QueryRow(`SELECT id FROM roles WHERE workspace_id = $1 AND system_key = $2`, e.wsID, key).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// invite creates an invitation as the owner and returns its token.
func (e invEnv) invite(t *testing.T, email, roleKey string) string {
	t.Helper()
	got, err := e.inv.Create(context.Background(), e.session(t, e.owner.UserID, e.wsID), email, e.roleID(t, roleKey))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return got.Link[strings.LastIndex(got.Link, "/")+1:]
}

func TestCreateTeamWorkspace(t *testing.T) {
	e := newInvEnv(t)
	for name, c := range map[string]struct {
		query string
		want  int
	}{
		"workspace":  {`SELECT COUNT(*) FROM workspaces WHERE id = $1 AND kind = 'team' AND name = 'Team'`, 1},
		"sync row":   {`SELECT COUNT(*) FROM workspace_sync WHERE workspace_id = $1`, 1},
		"roles":      {`SELECT COUNT(*) FROM roles WHERE workspace_id = $1`, 4},
		"owner only": {`SELECT COUNT(*) FROM memberships m JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id WHERE m.workspace_id = $1 AND r.system_key = 'owner'`, 1},
	} {
		if got := count(t, e.db, c.query, e.wsID); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
	list, err := e.svc.Workspaces(context.Background(), e.owner.UserID)
	if err != nil || len(list) != 2 || list[1].ID != e.wsID || list[1].Kind != "team" || list[1].RoleName != "Owner" {
		t.Errorf("Workspaces = %+v, %v", list, err)
	}
	for _, name := range []string{"", "   ", strings.Repeat("x", 51)} {
		if _, err := e.svc.CreateTeamWorkspace(context.Background(), e.owner.UserID, name); !errors.Is(err, service.ErrInvalidInput) {
			t.Errorf("name %q: %v", name, err)
		}
	}
}

func TestInviteRules(t *testing.T) {
	e := newInvEnv(t)
	ctx := context.Background()
	ownerSess := e.session(t, e.owner.UserID, e.wsID)

	// A viewer and an admin join through real invitations.
	join := func(email, roleKey string) service.Registered {
		tok := e.invite(t, email, roleKey)
		if _, err := e.inv.Accept(ctx, tok, "", goodPassword, "Joiner"); err != nil {
			t.Fatal(err)
		}
		var uid string
		if err := e.db.QueryRow(`SELECT user_id FROM accounts WHERE email = $1`, email).Scan(&uid); err != nil {
			t.Fatal(err)
		}
		return service.Registered{UserID: uid}
	}
	viewer := join("viewer@example.com", "viewer")
	admin := join("admin@example.com", "admin")

	tests := []struct {
		name    string
		session model.Session
		email   string
		role    string
		want    error
	}{
		{"viewer forbidden", e.session(t, viewer.UserID, e.wsID), "x@example.com", e.roleID(t, "member"), service.ErrForbidden},
		{"admin invites owner", e.session(t, admin.UserID, e.wsID), "x@example.com", e.roleID(t, "owner"), service.ErrForbidden},
		{"admin invites member", e.session(t, admin.UserID, e.wsID), "x@example.com", e.roleID(t, "member"), nil},
		{"existing member", ownerSess, "Viewer@Example.com ", e.roleID(t, "member"), service.ErrConflict},
		{"unknown role", ownerSess, "y@example.com", "nope", service.ErrInvalidInput},
		{"bad email", ownerSess, "not-an-email", e.roleID(t, "member"), service.ErrInvalidInput},
		{"owner invites owner", ownerSess, "o2@example.com", e.roleID(t, "owner"), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := e.inv.Create(ctx, tc.session, tc.email, tc.role)
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}

	t.Run("personal workspace", func(t *testing.T) {
		s := e.session(t, e.owner.UserID, e.owner.PersonalWorkspaceID)
		if _, err := e.inv.Create(ctx, s, "z@example.com", "any"); !errors.Is(err, service.ErrInvalidInput) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("viewer cannot list or revoke", func(t *testing.T) {
		s := e.session(t, viewer.UserID, e.wsID)
		if _, err := e.inv.List(ctx, s); !errors.Is(err, service.ErrForbidden) {
			t.Errorf("List = %v", err)
		}
		if err := e.inv.Revoke(ctx, s, "x"); !errors.Is(err, service.ErrForbidden) {
			t.Errorf("Revoke = %v", err)
		}
	})
}

func TestReinviteReplacesOpenInvitation(t *testing.T) {
	e := newInvEnv(t)
	ctx := context.Background()
	old := e.invite(t, "new@example.com", "member")
	cur := e.invite(t, "NEW@example.com", "viewer")

	if _, err := e.inv.Info(ctx, old); !errors.Is(err, service.ErrInvitationInvalid) {
		t.Errorf("old token: %v", err)
	}
	list, err := e.inv.List(ctx, e.session(t, e.owner.UserID, e.wsID))
	if err != nil || len(list) != 1 || list[0].RoleName != "Viewer" || list[0].InvitedByName != "Ada" {
		t.Fatalf("List = %+v, %v", list, err)
	}
	if _, err := e.inv.Info(ctx, cur); err != nil {
		t.Errorf("current token: %v", err)
	}
	if err := e.inv.Revoke(ctx, e.session(t, e.owner.UserID, e.wsID), list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.inv.Info(ctx, cur); !errors.Is(err, service.ErrInvitationInvalid) {
		t.Errorf("revoked: %v", err)
	}
	if err := e.inv.Revoke(ctx, e.session(t, e.owner.UserID, e.wsID), list[0].ID); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("second revoke: %v", err)
	}
}

func TestInviteMail(t *testing.T) {
	e := newInvEnv(t)
	tok := e.invite(t, "m@example.com", "member")
	m := e.mail.Last()
	if m.To != "m@example.com" || !strings.Contains(m.Body, "https://yap.test/invite/"+tok) {
		t.Errorf("mail = %+v", m)
	}
}

func TestAcceptNewUser(t *testing.T) {
	e := newInvEnv(t)
	ctx := context.Background()
	tok := e.invite(t, "bob@example.com", "member")

	info, err := e.inv.Info(ctx, tok)
	if err != nil || info.AccountExists || info.WorkspaceName != "Team" || info.RoleName != "Member" || info.Email != "bob@example.com" {
		t.Fatalf("Info = %+v, %v", info, err)
	}
	// A new account needs a display name and a valid password.
	if _, err := e.inv.Accept(ctx, tok, "", goodPassword, ""); !errors.Is(err, service.ErrInvalidInput) {
		t.Errorf("no display name: %v", err)
	}
	if _, err := e.inv.Accept(ctx, tok, "", "short", "Bob"); !errors.Is(err, service.ErrInvalidInput) {
		t.Errorf("short password: %v", err)
	}
	res, err := e.inv.Accept(ctx, tok, "", goodPassword, "Bob")
	if err != nil || res.WorkspaceID != e.wsID {
		t.Fatalf("Accept = %+v, %v", res, err)
	}
	login, err := e.svc.Login(ctx, "bob@example.com", goodPassword, "")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if got := count(t, e.db, `SELECT COUNT(*) FROM memberships m JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id
		WHERE m.workspace_id = $1 AND m.user_id = $2 AND r.system_key = 'member' AND m.left_at IS NULL`, e.wsID, login.UserID); got != 1 {
		t.Errorf("membership count = %d", got)
	}
	// Used once.
	if _, err := e.inv.Accept(ctx, tok, "", goodPassword, "Bob"); !errors.Is(err, service.ErrInvitationInvalid) {
		t.Errorf("reuse: %v", err)
	}
	if _, err := e.inv.Info(ctx, tok); !errors.Is(err, service.ErrInvitationInvalid) {
		t.Errorf("Info after accept: %v", err)
	}
}

func TestAcceptExistingUser(t *testing.T) {
	e := newInvEnv(t)
	ctx := context.Background()
	bob := e.register(t, "bob@example.com")

	tok := e.invite(t, "bob@example.com", "member")
	if info, _ := e.inv.Info(ctx, tok); !info.AccountExists {
		t.Error("account_exists = false")
	}
	if _, err := e.inv.Accept(ctx, tok, "", "wrong password!!", ""); !errors.Is(err, service.ErrInvalidCredentials) {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := e.inv.Accept(ctx, tok, "", goodPassword, ""); err != nil {
		t.Fatalf("Accept: %v", err)
	}
	if s := e.session(t, bob.UserID, e.wsID); s.RoleKey != "member" {
		t.Errorf("role = %q", s.RoleKey)
	}
}

func TestAcceptWithBearer(t *testing.T) {
	e := newInvEnv(t)
	ctx := context.Background()
	bob := e.register(t, "bob@example.com")
	eve := e.register(t, "eve@example.com")
	tok := e.invite(t, "bob@example.com", "viewer")

	if _, err := e.inv.Accept(ctx, tok, eve.UserID, "", ""); !errors.Is(err, service.ErrForbidden) {
		t.Errorf("email mismatch: %v", err)
	}
	if _, err := e.inv.Accept(ctx, tok, bob.UserID, "", ""); err != nil {
		t.Fatalf("Accept: %v", err)
	}
	// Open again: a live member cannot be invited, and an accepted token is dead.
	if _, err := e.inv.Create(ctx, e.session(t, e.owner.UserID, e.wsID), "bob@example.com", e.roleID(t, "member")); !errors.Is(err, service.ErrConflict) {
		t.Errorf("invite member: %v", err)
	}
}

func TestAcceptExpiredAndRevoked(t *testing.T) {
	e := newInvEnv(t)
	ctx := context.Background()
	tok := e.invite(t, "bob@example.com", "member")
	*e.clock = e.clock.Add(7*24*time.Hour + time.Second)
	if _, err := e.inv.Accept(ctx, tok, "", goodPassword, "Bob"); !errors.Is(err, service.ErrInvitationInvalid) {
		t.Errorf("expired: %v", err)
	}
	if _, err := e.inv.Info(ctx, tok); !errors.Is(err, service.ErrInvitationInvalid) {
		t.Errorf("expired info: %v", err)
	}
	if list, _ := e.inv.List(ctx, e.session(t, e.owner.UserID, e.wsID)); len(list) != 0 {
		t.Errorf("expired listed: %+v", list)
	}

	tok = e.invite(t, "carl@example.com", "member")
	list, _ := e.inv.List(ctx, e.session(t, e.owner.UserID, e.wsID))
	if err := e.inv.Revoke(ctx, e.session(t, e.owner.UserID, e.wsID), list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.inv.Accept(ctx, tok, "", goodPassword, "Carl"); !errors.Is(err, service.ErrInvitationInvalid) {
		t.Errorf("revoked: %v", err)
	}
	if _, err := e.inv.Accept(ctx, "garbage", "", goodPassword, "Carl"); !errors.Is(err, service.ErrInvitationInvalid) {
		t.Errorf("unknown: %v", err)
	}
}

func TestAcceptRejoinAfterLeaving(t *testing.T) {
	e := newInvEnv(t)
	ctx := context.Background()
	tok := e.invite(t, "bob@example.com", "viewer")
	if _, err := e.inv.Accept(ctx, tok, "", goodPassword, "Bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Exec(`UPDATE memberships SET left_at = '2026-01-01T00:00:00Z' WHERE workspace_id = $1 AND user_id = (SELECT user_id FROM accounts WHERE email = 'bob@example.com')`, e.wsID); err != nil {
		t.Fatal(err)
	}
	tok = e.invite(t, "bob@example.com", "admin")
	if _, err := e.inv.Accept(ctx, tok, "", goodPassword, ""); err != nil {
		t.Fatalf("rejoin: %v", err)
	}
	if got := count(t, e.db, `SELECT COUNT(*) FROM memberships m JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id
		JOIN accounts a ON a.user_id = m.user_id WHERE m.workspace_id = $1 AND a.email = 'bob@example.com' AND m.left_at IS NULL AND r.system_key = 'admin'`, e.wsID); got != 1 {
		t.Errorf("reactivated memberships = %d", got)
	}
}

package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/mail"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

func newInviteEnv(t *testing.T, exposeLink bool) serverEnv {
	t.Helper()
	db := testdb.Postgres(t)
	m := &mail.LogSender{}
	authSvc := service.NewAuthService(db, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), m, "https://yap.test")
	sessions := service.NewSessionService(db, pgrepo.NewSessionRepository(), pgrepo.NewRoleRepository())
	lim := NewLimiter()
	mux := http.NewServeMux()
	NewAuthHandler(authSvc, lim, false).Register(mux)
	NewInvitationHandler(ServerSessions(authSvc, sessions), service.NewInvitationService(authSvc, pgrepo.NewInvitationRepository()),
		authSvc, lim, false, exposeLink).Register(mux)
	return serverEnv{mux: mux, mail: m}
}

// signup registers and logs in, returning the bearer token.
func (e serverEnv) signup(t *testing.T, email string) string {
	t.Helper()
	body := `{"email":"` + email + `","password":"correct horse battery","display_name":"Ada"}`
	if rec := e.do("POST", "/v1/auth/register", "", "10.0.0.9", body); rec.Code != 201 {
		t.Fatalf("register = %d %s", rec.Code, rec.Body)
	}
	rec := e.do("POST", "/v1/auth/login", "", "10.0.0.9", `{"email":"`+email+`","password":"correct horse battery"}`)
	return jsonField(t, rec, "token")
}

func TestWorkspaceAndInvitationRoutes(t *testing.T) {
	e := newInviteEnv(t, true)
	owner := e.signup(t, "ada@example.com")

	if rec := e.do("POST", "/v1/workspaces", "", "10.0.0.1", `{"name":"T"}`); rec.Code != 401 {
		t.Errorf("no token = %d", rec.Code)
	}
	if rec := e.do("POST", "/v1/workspaces", owner, "10.0.0.1", `{"name":"  "}`); rec.Code != 400 {
		t.Errorf("blank name = %d", rec.Code)
	}
	rec := e.do("POST", "/v1/workspaces", owner, "10.0.0.1", `{"name":"Team"}`)
	if rec.Code != 201 || jsonField(t, rec, "kind") != "team" {
		t.Fatalf("create workspace = %d %s", rec.Code, rec.Body)
	}
	ws := jsonField(t, rec, "id")

	rec = e.do("GET", "/v1/workspaces", owner, "10.0.0.1", "")
	var list []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != 200 || len(list) != 2 || list[1]["role_name"] != "Owner" {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	roleID, _ := list[1]["role_id"].(string) // the owner role; the caller is the owner

	base := "/api/w/" + ws + "/invitations"
	if rec := e.do("GET", base, "", "10.0.0.1", ""); rec.Code != 401 {
		t.Errorf("list without token = %d", rec.Code)
	}
	if rec := e.do("POST", base, owner, "10.0.0.1", `{"email":"bob@example.com","role_id":"nope"}`); rec.Code != 400 {
		t.Errorf("bad role = %d", rec.Code)
	}
	rec = e.do("POST", base, owner, "10.0.0.1", `{"email":"Bob@example.com","role_id":"`+roleID+`"}`)
	if rec.Code != 201 || !strings.HasPrefix(jsonField(t, rec, "link"), "https://yap.test/invite/") {
		t.Fatalf("invite = %d %s", rec.Code, rec.Body)
	}
	id := jsonField(t, rec, "id")
	token := strings.TrimPrefix(jsonField(t, rec, "link"), "https://yap.test/invite/")

	if rec := e.do("GET", base, owner, "10.0.0.1", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"invited_by_name":"Ada"`) {
		t.Errorf("list = %d %s", rec.Code, rec.Body)
	}
	// Public info, then accept by a stranger without a body fails, with a body works.
	rec = e.do("GET", "/v1/invitations/"+token, "", "10.0.0.2", "")
	if rec.Code != 200 || jsonField(t, rec, "workspace_name") != "Team" || strings.Contains(rec.Body.String(), "true") {
		t.Errorf("info = %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("POST", "/v1/invitations/"+token+"/accept", "", "10.0.0.2", `{"password":"correct horse battery"}`); rec.Code != 400 {
		t.Errorf("accept w/o display name = %d", rec.Code)
	}
	rec = e.do("POST", "/v1/invitations/"+token+"/accept", "", "10.0.0.2", `{"password":"correct horse battery","display_name":"Bob"}`)
	if rec.Code != 200 || jsonField(t, rec, "workspace_id") != ws {
		t.Fatalf("accept = %d %s", rec.Code, rec.Body)
	}
	rec = e.do("POST", "/v1/invitations/"+token+"/accept", "", "10.0.0.2", `{"password":"correct horse battery"}`)
	if rec.Code != 410 || jsonField(t, rec, "error") != "invitation_invalid" {
		t.Errorf("reuse = %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("GET", "/v1/invitations/"+token, "", "10.0.0.2", ""); rec.Code != 410 {
		t.Errorf("info after accept = %d", rec.Code)
	}
	if rec := e.do("DELETE", base+"/"+id, owner, "10.0.0.1", ""); rec.Code != 404 {
		t.Errorf("revoke accepted = %d", rec.Code)
	}

	// Bearer accept: email mismatch is 403.
	rec = e.do("POST", base, owner, "10.0.0.1", `{"email":"eve@example.com","role_id":"`+roleID+`"}`)
	token = strings.TrimPrefix(jsonField(t, rec, "link"), "https://yap.test/invite/")
	id = jsonField(t, rec, "id")
	other := e.signup(t, "mallory@example.com")
	if rec := e.do("POST", "/v1/invitations/"+token+"/accept", other, "10.0.0.3", ""); rec.Code != 403 {
		t.Errorf("mismatch = %d", rec.Code)
	}
	if rec := e.do("DELETE", base+"/"+id, owner, "10.0.0.1", ""); rec.Code != 204 {
		t.Errorf("revoke = %d", rec.Code)
	}
	// Non-members cannot reach the workspace routes.
	if rec := e.do("GET", base, other, "10.0.0.3", ""); rec.Code != 404 {
		t.Errorf("non-member list = %d", rec.Code)
	}
}

func TestInviteLinkHiddenOutsideLogMode(t *testing.T) {
	e := newInviteEnv(t, false)
	owner := e.signup(t, "ada@example.com")
	ws := jsonField(t, e.do("POST", "/v1/workspaces", owner, "10.0.0.1", `{"name":"Team"}`), "id")
	var list []map[string]any
	_ = json.Unmarshal(e.do("GET", "/v1/workspaces", owner, "10.0.0.1", "").Body.Bytes(), &list)
	rec := e.do("POST", "/api/w/"+ws+"/invitations", owner, "10.0.0.1",
		`{"email":"bob@example.com","role_id":"`+list[1]["role_id"].(string)+`"}`)
	if rec.Code != 201 || strings.Contains(rec.Body.String(), "link") {
		t.Errorf("invite = %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(e.mail.Last().Body, "https://yap.test/invite/") {
		t.Error("mail has no link")
	}
}

func TestInviteRateLimits(t *testing.T) {
	e := newInviteEnv(t, true)
	for i := 0; i < 60; i++ {
		e.do("GET", "/v1/invitations/x", "", "10.0.0.5", "")
	}
	if rec := e.do("GET", "/v1/invitations/x", "", "10.0.0.5", ""); rec.Code != 429 {
		t.Errorf("info over limit = %d", rec.Code)
	}
	for i := 0; i < 10; i++ {
		e.do("POST", "/v1/invitations/x/accept", "", "10.0.0.6", `{}`)
	}
	if rec := e.do("POST", "/v1/invitations/x/accept", "", "10.0.0.6", `{}`); rec.Code != 429 {
		t.Errorf("accept over limit = %d", rec.Code)
	}
}

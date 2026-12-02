package webpages_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/handler"
	"github.com/emre-tiryaki/YAP/backend/internal/mail"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
	"github.com/emre-tiryaki/YAP/backend/internal/webpages"
)

func TestInvitePage(t *testing.T) {
	db := testdb.Postgres(t)
	m := &mail.LogSender{}
	authSvc := service.NewAuthService(db, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), m, "https://yap.test")
	invSvc := service.NewInvitationService(authSvc, pgrepo.NewInvitationRepository())
	sessions := service.NewSessionService(db, pgrepo.NewSessionRepository(), pgrepo.NewRoleRepository())
	mux := http.NewServeMux()
	authH := handler.NewAuthHandler(authSvc, handler.NewLimiter(), false)
	invH := handler.NewInvitationHandler(handler.ServerSessions(authSvc, sessions), invSvc, authSvc, handler.NewLimiter(), false, false)
	webpages.New(authSvc, authH.AllowResetConfirm).WithInvitations(invSvc, invH.AllowInfo, invH.AllowAccept).Register(mux)

	ctx := t.Context()
	owner, err := authSvc.Register(ctx, "ada@example.com", "correct horse battery", "Ada")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := authSvc.CreateTeamWorkspace(ctx, owner.UserID, "Team <b>")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := sessions.ForWorkspace(ctx, owner.UserID, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	roles, err := pgrepo.NewRoleRepository().List(ctx, db, ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	invite := func(email string) string {
		inv, err := invSvc.Create(ctx, sess, email, roles[len(roles)-1].ID)
		if err != nil {
			t.Fatal(err)
		}
		return inv.Link[strings.LastIndex(inv.Link, "/")+1:]
	}
	do := func(method, tok, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/invite/"+tok, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	tok := invite("bob@example.com")
	rec := do("GET", tok, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "display_name") || !strings.Contains(rec.Body.String(), "Team &lt;b&gt;") {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Error("missing security headers")
	}
	if rec := do("GET", "nope", ""); rec.Code != 410 {
		t.Errorf("unknown = %d", rec.Code)
	}
	if rec := do("POST", tok, url.Values{"password": {"short"}, "display_name": {"Bob"}}.Encode()); rec.Code != 400 || !strings.Contains(rec.Body.String(), "<form") {
		t.Errorf("short password = %d", rec.Code)
	}
	rec = do("POST", tok, url.Values{"password": {"a brand new password"}, "display_name": {"Bob"}}.Encode())
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "You joined Team &lt;b&gt;") || !strings.Contains(rec.Body.String(), "bob@example.com") {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", tok, url.Values{"password": {"a brand new password"}}.Encode()); rec.Code != 410 {
		t.Errorf("reuse = %d", rec.Code)
	}

	// Existing account: wrong password shows the form again with 401.
	tok = invite("ada2@example.com")
	if _, err := authSvc.Register(ctx, "ada2@example.com", "correct horse battery", "Ada Two"); err != nil {
		t.Fatal(err)
	}
	if rec := do("GET", tok, ""); strings.Contains(rec.Body.String(), "display_name") {
		t.Error("existing account sees display name field")
	}
	rec = do("POST", tok, url.Values{"password": {"wrong password!!"}}.Encode())
	if rec.Code != 401 || !strings.Contains(rec.Body.String(), "<form") {
		t.Errorf("wrong password = %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", tok, url.Values{"password": {"correct horse battery"}}.Encode()); rec.Code != 200 {
		t.Errorf("existing accept = %d %s", rec.Code, rec.Body)
	}
}

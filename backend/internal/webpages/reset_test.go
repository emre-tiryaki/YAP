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

func TestResetPage(t *testing.T) {
	db := testdb.Postgres(t)
	m := &mail.LogSender{}
	svc := service.NewAuthService(db, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), m, "https://yap.test")
	mux := http.NewServeMux()
	authH := handler.NewAuthHandler(svc, handler.NewLimiter(), false)
	webpages.New(svc, authH.AllowResetConfirm).Register(mux)
	authH.Register(mux)

	if _, err := svc.Register(t.Context(), "ada@example.com", "correct horse battery", "Ada"); err != nil {
		t.Fatal(err)
	}
	// Request through the API, as the app would.
	req := httptest.NewRequest("POST", "/v1/auth/password-reset/request", strings.NewReader(`{"email":"ada@example.com"}`))
	req.RemoteAddr = "10.0.0.1:1"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 204 {
		t.Fatalf("request = %d", rec.Code)
	}
	_, tok, _ := strings.Cut(m.Last().Body, "https://yap.test/reset/")
	tok = strings.Fields(tok)[0]

	do := func(method, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/reset/"+tok, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	rec = do("GET", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `action="/reset/`+tok+`"`) {
		t.Fatalf("GET = %d %s", rec.Code, rec.Body)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'" {
		t.Errorf("CSP = %q", csp)
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("missing X-Frame-Options")
	}

	if rec = do("POST", url.Values{"password": {"short"}}.Encode()); rec.Code != 400 {
		t.Errorf("short password = %d", rec.Code)
	}
	if rec = do("POST", url.Values{"password": {"a brand new password"}}.Encode()); rec.Code != 200 || !strings.Contains(rec.Body.String(), "password was changed") {
		t.Errorf("POST = %d %s", rec.Code, rec.Body)
	}
	if rec = do("POST", url.Values{"password": {"a brand new password"}}.Encode()); rec.Code != 410 {
		t.Errorf("reuse = %d", rec.Code)
	}
	// 3 submits so far; fill the 10/hour budget per IP.
	for i := 0; i < 7; i++ {
		do("POST", "password=x")
	}
	if rec = do("POST", url.Values{"password": {"a brand new password"}}.Encode()); rec.Code != 429 {
		t.Errorf("over limit = %d", rec.Code)
	}
}

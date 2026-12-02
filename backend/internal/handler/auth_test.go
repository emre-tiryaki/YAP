package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/mail"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

type serverEnv struct {
	mux  *http.ServeMux
	mail *mail.LogSender
}

func newServerEnv(t *testing.T) serverEnv {
	t.Helper()
	db := testdb.Postgres(t)
	m := &mail.LogSender{}
	svc := service.NewAuthService(db, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), m, "https://yap.test")
	mux := http.NewServeMux()
	NewAuthHandler(svc, NewLimiter(), false).Register(mux)
	mux.HandleFunc("GET /healthz", Healthz(db))
	return serverEnv{mux: mux, mail: m}
}

// do sends a JSON request from the given remote address.
func (e serverEnv) do(method, path, token, remote, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = remote + ":1234"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func jsonField(t *testing.T, rec *httptest.ResponseRecorder, key string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", rec.Body.String(), err)
	}
	s, _ := m[key].(string)
	return s
}

const regBody = `{"email":"ada@example.com","password":"correct horse battery","display_name":"Ada"}`

func TestAuthFlow(t *testing.T) {
	e := newServerEnv(t)

	if rec := e.do("POST", "/v1/auth/register", "", "10.0.0.1", regBody); rec.Code != 201 {
		t.Fatalf("register = %d %s", rec.Code, rec.Body)
	}
	rec := e.do("POST", "/v1/auth/register", "", "10.0.0.1", regBody)
	if rec.Code != 409 || jsonField(t, rec, "error") != "email_taken" {
		t.Errorf("duplicate register = %d %s", rec.Code, rec.Body)
	}
	rec = e.do("POST", "/v1/auth/login", "", "10.0.0.1", `{"email":"ada@example.com","password":"nope nope nope"}`)
	if rec.Code != 401 || jsonField(t, rec, "error") != "invalid_credentials" {
		t.Errorf("bad login = %d %s", rec.Code, rec.Body)
	}
	rec = e.do("POST", "/v1/auth/login", "", "10.0.0.1",
		`{"email":"ada@example.com","password":"correct horse battery","device_name":"Laptop"}`)
	if rec.Code != 200 {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	token := jsonField(t, rec, "token")

	rec = e.do("GET", "/v1/auth/devices", token, "10.0.0.1", "")
	var devs []struct {
		ID         string  `json:"id"`
		DeviceName string  `json:"device_name"`
		Current    bool    `json:"current"`
		LastUsedAt *string `json:"last_used_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &devs); err != nil || rec.Code != 200 {
		t.Fatalf("devices = %d %s", rec.Code, rec.Body)
	}
	if len(devs) != 1 || devs[0].DeviceName != "Laptop" || !devs[0].Current {
		t.Errorf("devices = %+v", devs)
	}

	rec = e.do("GET", "/v1/auth/devices", "", "10.0.0.1", "")
	if rec.Code != 401 || jsonField(t, rec, "error") != "unauthenticated" {
		t.Errorf("no token = %d %s", rec.Code, rec.Body)
	}
	if rec := e.do("DELETE", "/v1/auth/devices/"+devs[0].ID+"x", token, "10.0.0.1", ""); rec.Code != 404 {
		t.Errorf("unknown device = %d", rec.Code)
	}
	if rec := e.do("POST", "/v1/auth/logout", token, "10.0.0.1", ""); rec.Code != 204 {
		t.Errorf("logout = %d", rec.Code)
	}
	if rec := e.do("GET", "/v1/auth/devices", token, "10.0.0.1", ""); rec.Code != 401 {
		t.Errorf("after logout = %d", rec.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	e := newServerEnv(t)
	for i := 1; i <= 11; i++ {
		body := fmt.Sprintf(`{"email":"u%d@example.com","password":"whatever whatever"}`, i)
		rec := e.do("POST", "/v1/auth/login", "", "10.0.0.2", body)
		want := 401
		if i == 11 {
			want = 429
		}
		if rec.Code != want {
			t.Fatalf("attempt %d = %d, want %d", i, rec.Code, want)
		}
	}
	if jsonField(t, e.do("POST", "/v1/auth/login", "", "10.0.0.2", `{}`), "error") != "rate_limited" {
		t.Error("want rate_limited body")
	}
	// Another IP is unaffected.
	if rec := e.do("POST", "/v1/auth/login", "", "10.0.0.3", `{"email":"z@example.com","password":"x"}`); rec.Code != 401 {
		t.Errorf("other ip = %d", rec.Code)
	}
}

func TestLoginEmailRateLimit(t *testing.T) {
	e := newServerEnv(t)
	for i := 1; i <= 6; i++ {
		ip := fmt.Sprintf("10.0.1.%d", i)
		rec := e.do("POST", "/v1/auth/login", "", ip, `{"email":"same@example.com","password":"whatever whatever"}`)
		want := 401
		if i == 6 {
			want = 429
		}
		if rec.Code != want {
			t.Fatalf("attempt %d = %d, want %d", i, rec.Code, want)
		}
	}
}

func TestServerSessions(t *testing.T) {
	db := testdb.Postgres(t)
	auth := service.NewAuthService(db, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), &mail.LogSender{}, "https://yap.test")
	sessions := service.NewSessionService(db, pgrepo.NewSessionRepository(), pgrepo.NewRoleRepository())
	reg, err := auth.Register(t.Context(), "ada@example.com", "correct horse battery", "Ada")
	if err != nil {
		t.Fatal(err)
	}
	login, err := auth.Login(t.Context(), "ada@example.com", "correct horse battery", "")
	if err != nil {
		t.Fatal(err)
	}
	fn := ServerSessions(auth, sessions)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /w/{ws}", func(w http.ResponseWriter, r *http.Request) {
		s, err := fn(r)
		if err != nil {
			writeError(w, r, err)
			return
		}
		w.Write([]byte(s.UserID + " " + s.RoleKey))
	})
	get := func(path, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	if rec := get("/w/"+reg.PersonalWorkspaceID, login.Token); rec.Code != 200 || rec.Body.String() != reg.UserID+" owner" {
		t.Errorf("valid = %d %q", rec.Code, rec.Body)
	}
	if rec := get("/w/"+reg.PersonalWorkspaceID, ""); rec.Code != 401 {
		t.Errorf("no token = %d", rec.Code)
	}
	if rec := get("/w/"+reg.PersonalWorkspaceID, "bad"); rec.Code != 401 {
		t.Errorf("bad token = %d", rec.Code)
	}
	if rec := get("/w/"+reg.UserID, login.Token); rec.Code != 404 {
		t.Errorf("foreign workspace = %d", rec.Code)
	}
}

func TestResetConfirmRateLimit(t *testing.T) {
	e := newServerEnv(t)
	body := `{"token":"garbage","new_password":"a brand new password"}`
	for i := 1; i <= 11; i++ {
		rec := e.do("POST", "/v1/auth/password-reset/confirm", "", "10.0.0.4", body)
		want := 410
		if i == 11 {
			want = 429
		}
		if rec.Code != want {
			t.Fatalf("attempt %d = %d, want %d", i, rec.Code, want)
		}
	}
}

func TestHealthz(t *testing.T) {
	e := newServerEnv(t)
	if rec := e.do("GET", "/healthz", "", "10.0.0.1", ""); rec.Code != 200 || rec.Body.String() != "ok" {
		t.Errorf("healthz = %d %q", rec.Code, rec.Body)
	}
}

func TestLimiterWindowExpires(t *testing.T) {
	l := NewLimiter()
	now := time.Now()
	l.now = func() time.Time { return now }
	for i := 0; i < 2; i++ {
		if !l.Allow("k", 2, time.Minute) {
			t.Fatalf("hit %d denied", i)
		}
	}
	if l.Allow("k", 2, time.Minute) {
		t.Error("third hit allowed")
	}
	now = now.Add(2 * time.Minute)
	if !l.Allow("other", 2, time.Minute) || len(l.windows) != 1 {
		t.Errorf("expired window not swept: %d", len(l.windows))
	}
	if !l.Allow("k", 2, time.Minute) {
		t.Error("new window denied")
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "1.2.3.4:5"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 9.9.9.9")
	if got := clientIP(r, false); got != "1.2.3.4" {
		t.Errorf("untrusted = %q", got)
	}
	if got := clientIP(r, true); got != "9.9.9.9" {
		t.Errorf("trusted = %q", got)
	}
}

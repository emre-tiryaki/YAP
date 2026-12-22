package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/handler"
	"github.com/emre-tiryaki/YAP/backend/internal/mail"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

func TestWorkspaceRoutesOnPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth := service.NewAuthService(db, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), &mail.LogSender{}, "https://yap.test")
	sessions := service.NewSessionService(db, pgrepo.NewSessionRepository(), pgrepo.NewRoleRepository())
	mux := http.NewServeMux()
	handler.NewAuthHandler(auth, handler.NewLimiter(), false).Register(mux)
	registerWorkspaceRoutes(mux, db, handler.ServerSessions(auth, sessions))

	do := func(method, path, token, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = "10.0.0.1:1"
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m) // list bodies are arrays and stay nil
		return rec.Code, m
	}
	signUp := func(email string) (token, ws string) {
		t.Helper()
		body := `{"email":"` + email + `","password":"correct horse battery","display_name":"U"}`
		if code, _ := do("POST", "/v1/auth/register", "", body); code != 201 {
			t.Fatalf("register = %d", code)
		}
		code, m := do("POST", "/v1/auth/login", "", `{"email":"`+email+`","password":"correct horse battery"}`)
		if code != 200 {
			t.Fatalf("login = %d", code)
		}
		return m["token"].(string), m["personal_workspace_id"].(string)
	}
	token, ws := signUp("ada@example.com")
	_, otherWS := signUp("bob@example.com")

	code, project := do("POST", "/api/w/"+ws+"/projects", token, `{"name":"Apollo"}`)
	if code != 201 {
		t.Fatalf("create project = %d %v", code, project)
	}
	pid := project["id"].(string)
	if code, task := do("POST", "/api/w/"+ws+"/projects/"+pid+"/tasks", token, `{"title":"Launch"}`); code != 201 {
		t.Fatalf("create task = %d %v", code, task)
	}
	if code, got := do("GET", "/api/w/"+ws+"/projects/"+pid, token, ""); code != 200 || got["name"] != "Apollo" || got["task_count"] != float64(1) {
		t.Errorf("read project = %d %v", code, got)
	}
	if code, _ := do("GET", "/api/w/"+ws+"/projects/"+pid+"/plans", token, ""); code != 200 {
		t.Errorf("list plans = %d", code)
	}

	if code, _ := do("GET", "/api/w/"+ws+"/projects", "", ""); code != 401 {
		t.Errorf("no token = %d, want 401", code)
	}
	if code, _ := do("GET", "/api/w/"+otherWS+"/projects", token, ""); code != 404 {
		t.Errorf("foreign workspace = %d, want 404", code)
	}
	if code, _ := do("GET", "/api/w/"+ws+"/resources", token, ""); code != 404 {
		t.Errorf("resources route = %d, want 404 (not served)", code)
	}
}

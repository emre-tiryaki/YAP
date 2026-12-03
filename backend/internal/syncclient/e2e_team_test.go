package syncclient_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/handler"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	sc "github.com/emre-tiryaki/YAP/backend/internal/syncclient"
)

// api is the device's local HTTP surface as main.go wires it (the parts these tests need).
func (d *device) api() http.Handler {
	sessionSvc := service.NewSessionService(d.db, repository.NewSessionRepository(), repository.NewRoleRepository())
	sessions := handler.LocalSessions(d.identity.Current, sessionSvc)
	mux := http.NewServeMux()
	handler.NewWorkspaceListHandler(d.identity.Current, sessionSvc).Register(mux)
	handler.NewProjectHandler(sessions, d.projects).Register(mux)
	handler.NewTaskHandler(sessions, d.tasks).Register(mux)
	proxy := sc.NewProxy(d.engine)
	mux.HandleFunc("POST /api/workspaces", handler.CreateTeamWorkspace(proxy))
	kind := func(ctx context.Context, ws string) string {
		var k string
		_ = d.db.QueryRowContext(ctx, `SELECT kind FROM workspaces WHERE id = ? AND deleted_at IS NULL`, ws).Scan(&k)
		return k
	}
	return handler.TeamRouting(kind, proxy, mux)
}

func (d *device) call(method, target, body string) *httptest.ResponseRecorder {
	d.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	d.api().ServeHTTP(rec, req)
	return rec
}

func (d *device) callOK(status int, method, target, body string) map[string]any {
	d.t.Helper()
	rec := d.call(method, target, body)
	if rec.Code != status {
		d.t.Fatalf("%s %s = %d %s, want %d", method, target, rec.Code, rec.Body, status)
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (d *device) wantError(status int, code, method, target, body string) {
	d.t.Helper()
	rec := d.call(method, target, body)
	if rec.Code != status || !strings.Contains(rec.Body.String(), `"`+code+`"`) {
		d.t.Errorf("%s %s = %d %s, want %d %s", method, target, rec.Code, rec.Body, status, code)
	}
}

// accept makes the device's user a member of the workspace through an invitation link.
func (w *world) accept(d *device, link string) {
	w.t.Helper()
	req, _ := http.NewRequest("POST", w.srv.URL+"/v1/invitations/"+path.Base(link)+"/accept", bytes.NewReader(nil))
	req.Header.Set("Authorization", "Bearer "+d.tokens[d.session().UserID])
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		w.t.Fatalf("accept: %v %v", resp, err)
	}
	resp.Body.Close()
}

func TestE2ETeamWorkspaceProxy(t *testing.T) {
	w := newWorld(t)
	owner, bob, vic := w.newDevice(), w.newDevice(), w.newDevice()
	owner.signUp("owner@example.com")
	bob.signUp("bob@example.com")
	vic.signUp("vic@example.com")

	// Create the team workspace through the local route.
	ws := owner.callOK(201, "POST", "/api/workspaces", `{"name":"Team"}`)["id"].(string)
	rec := owner.call("GET", "/api/workspaces", "")
	if !strings.Contains(rec.Body.String(), ws) || !strings.Contains(rec.Body.String(), `"kind":"team"`) {
		t.Fatalf("workspace list lacks the new team: %s", rec.Body)
	}

	// Invite bob (member) and vic (viewer); the invitation API is always proxied.
	invite := func(email, roleKey string) string {
		role := w.str(`SELECT id FROM roles WHERE workspace_id = $1 AND system_key = $2`, ws, roleKey)
		out := owner.callOK(201, "POST", "/api/w/"+ws+"/invitations", `{"email":"`+email+`","role_id":"`+role+`"}`)
		return out["link"].(string)
	}
	w.accept(bob, invite("bob@example.com", "member"))
	w.accept(vic, invite("vic@example.com", "viewer"))
	if rec := owner.call("GET", "/api/w/"+ws+"/invitations", ""); rec.Code != 200 || rec.Body.String() != "[]\n" { // both were accepted
		t.Errorf("invitations GET = %d %s", rec.Code, rec.Body)
	}
	bob.pull()
	vic.pull()
	if bob.count(`SELECT count(*) FROM workspaces WHERE id = ?`, ws) != 1 {
		t.Fatal("bob's cache lacks the team workspace")
	}

	// Owner makes a project; bob writes a task through his own local route.
	project := owner.callOK(201, "POST", "/api/w/"+ws+"/projects", `{"name":"Apollo"}`)["id"].(string)
	bob.pull()
	vic.pull()
	tasks := "/api/w/" + ws + "/projects/" + project + "/tasks"
	task := bob.callOK(201, "POST", tasks, `{"title":"from bob"}`)["id"].(string)
	if bob.title(task) != "from bob" {
		t.Errorf("bob's cache lacks his own write")
	}
	owner.pull()
	if owner.title(task) != "from bob" {
		t.Errorf("owner did not get bob's task")
	}

	// The server's refusal passes through and changes nothing locally.
	vic.wantError(403, "forbidden", "POST", tasks, `{"title":"from vic"}`)
	if vic.count(`SELECT count(*) FROM tasks WHERE title = 'from vic'`) != 0 {
		t.Error("a refused write reached the cache")
	}

	// Resources and repositories never live in a team workspace.
	bob.wantError(404, "not_found", "GET", "/api/w/"+ws+"/resources", "")
	bob.wantError(404, "not_found", "POST", "/api/w/"+ws+"/repositories", "{}")

	// Server down: the write fails with nothing written.
	now := time.Now()
	bob.engine.SetClock(func() time.Time { return now })
	w.srv.Close()
	bob.wantError(502, "server_unavailable", "POST", tasks, `{"title":"lost"}`)
	if bob.count(`SELECT count(*) FROM tasks WHERE title = 'lost'`) != 0 {
		t.Error("a failed write reached the cache")
	}
	// Reads stay on the cache; after 60 s without a good call writes are refused.
	now = now.Add(61 * time.Second)
	bob.wantError(503, "offline_read_only", "POST", tasks, `{"title":"lost"}`)
	bob.wantError(503, "offline_read_only", "GET", "/api/w/"+ws+"/invitations", "")
	plan := bob.str(`SELECT id FROM plans WHERE project_id = ?`, project)
	rec = bob.call("GET", "/api/w/"+ws+"/projects/"+project+"/plans/"+plan+"/tasks", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "from bob") {
		t.Errorf("offline read = %d %s, want the cache", rec.Code, rec.Body)
	}
}

// SERVER_URL emptied after team workspaces were synced: they stay read-only.
func TestE2ETeamStaysReadOnlyWithoutAServer(t *testing.T) {
	w := newWorld(t)
	d := w.newDevice()
	d.signUp("owner@example.com")
	ws := d.callOK(201, "POST", "/api/workspaces", `{"name":"Team"}`)["id"].(string)
	d.engine = sc.NewEngine(context.Background(), d.db, "", d.identity.Current, d.tokens, sc.NewHub())

	d.wantError(503, "offline_read_only", "PATCH", "/api/w/"+ws+"/workspace", `{"name":"x"}`)
	d.wantError(503, "offline_read_only", "GET", "/api/w/"+ws+"/invitations", "")
	d.wantError(409, "login_required", "POST", "/api/workspaces", `{"name":"T"}`)
	if got := d.str(`SELECT name FROM workspaces WHERE id = ?`, ws); got != "Team" {
		t.Errorf("team cache changed locally: %q", got)
	}
}

func TestE2ETeamWriteNeedsALogin(t *testing.T) {
	w := newWorld(t)
	d := w.newDevice()
	d.wantError(409, "login_required", "POST", "/api/workspaces", `{"name":"T"}`)
}

func TestE2EPersonalWritesStayLocal(t *testing.T) {
	w := newWorld(t)
	d := w.newDevice()
	d.signUp("solo@example.com")
	project := d.callOK(201, "POST", "/api/w/"+d.session().WorkspaceID+"/projects", `{"name":"Mine"}`)["id"].(string)
	if d.count(`SELECT count(*) FROM projects WHERE id = ?`, project) != 1 {
		t.Error("personal write did not stay local")
	}
	if n := w.str(`SELECT count(*)::text FROM projects WHERE id = $1`, project); n != "0" {
		t.Errorf("personal project reached the server by the proxy, count %s", n)
	}
}

package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/handler"
	"github.com/emre-tiryaki/YAP/backend/internal/mail"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/realtime"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

const tsNow = "2026-01-01T00:00:00Z"

type syncEnv struct {
	t    *testing.T
	db   *sql.DB
	srv  *httptest.Server
	sync *service.SyncService
	hub  *realtime.Hub
}

type user struct{ token, ws, id, member string }

func newSyncEnv(t *testing.T) *syncEnv {
	t.Helper()
	db := testdb.Postgres(t)
	auth := service.NewAuthService(db, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), &mail.LogSender{}, "https://yap.test")
	sessionSvc := service.NewSessionService(db, pgrepo.NewSessionRepository(), pgrepo.NewRoleRepository())
	mux := http.NewServeMux()
	handler.NewAuthHandler(auth, handler.NewLimiter(), false).Register(mux)
	hub := realtime.NewHub()
	syncSvc, err := registerSyncRoutes(context.Background(), mux, db, handler.ServerSessions(auth, sessionSvc), auth, sessionSvc, hub)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &syncEnv{t: t, db: db, srv: srv, sync: syncSvc, hub: hub}
}

func (e *syncEnv) do(method, path, token string, body any) (int, map[string]any) {
	e.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, r)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp.StatusCode, m
}

func (e *syncEnv) signUp(email string) user {
	e.t.Helper()
	code, _ := e.do("POST", "/v1/auth/register", "", map[string]string{"email": email, "password": "correct horse battery", "display_name": "U " + email})
	if code != 201 {
		e.t.Fatalf("register = %d", code)
	}
	code, m := e.do("POST", "/v1/auth/login", "", map[string]string{"email": email, "password": "correct horse battery"})
	if code != 200 {
		e.t.Fatalf("login = %d", code)
	}
	u := user{token: m["token"].(string), ws: m["personal_workspace_id"].(string)}
	err := e.db.QueryRow(`SELECT id, user_id FROM memberships WHERE workspace_id = $1`, u.ws).Scan(&u.member, &u.id)
	if err != nil {
		e.t.Fatal(err)
	}
	return u
}

type row = map[string]any

func tableRow(table string, r row) row { return row{"table": table, "row": r} }

func project(id, ws string, extra row) row {
	r := row{"id": id, "workspace_id": ws, "name": "P " + id[:8], "next_task_number": 1, "restricted": 0, "created_at": tsNow, "updated_at": tsNow}
	for k, v := range extra {
		r[k] = v
	}
	return tableRow("projects", r)
}

func plan(id, ws, project string) row {
	return tableRow("plans", row{"id": id, "workspace_id": ws, "project_id": project, "name": "Plan", "restricted": 0, "created_at": tsNow, "updated_at": tsNow})
}

func status(id, ws, plan string) row {
	return tableRow("statuses", row{"id": id, "workspace_id": ws, "plan_id": plan, "title": "Todo", "color": "gray", "category": "todo", "position": "a", "updated_at": tsNow})
}

func task(id, ws, project, plan, status, member string, extra row) row {
	r := row{"id": id, "workspace_id": ws, "project_id": project, "plan_id": plan, "status_id": status, "created_by": member,
		"title": "T", "position": "a", "created_at": tsNow, "updated_at": tsNow}
	for k, v := range extra {
		r[k] = v
	}
	return tableRow("tasks", r)
}

// chain is a project with a plan, a status and a task, parent first.
func chain(u user) (rows []row, project_, plan_, status_, task_ string) {
	project_, plan_, status_, task_ = model.NewID(), model.NewID(), model.NewID(), model.NewID()
	return []row{project(project_, u.ws, nil), plan(plan_, u.ws, project_), status(status_, u.ws, plan_),
		task(task_, u.ws, project_, plan_, status_, u.member, nil)}, project_, plan_, status_, task_
}

func (e *syncEnv) push(u user, rows ...row) (int, map[string]any) {
	e.t.Helper()
	return e.do("POST", "/v1/w/"+u.ws+"/sync/push", u.token, row{"rows": rows})
}

func (e *syncEnv) pull(u user, query string) (int, map[string]any) {
	e.t.Helper()
	return e.do("GET", "/v1/w/"+u.ws+"/sync/pull?"+query, u.token, nil)
}

func rejects(m map[string]any) []string {
	var out []string
	for _, r := range m["rejected"].([]any) {
		out = append(out, r.(map[string]any)["table"].(string)+":"+r.(map[string]any)["reason"].(string))
	}
	return out
}

// pulledIDs lists the ids of the pulled rows of a table.
func pulledIDs(m map[string]any, table string) []string {
	var out []string
	for _, r := range m["rows"].([]any) {
		rr := r.(map[string]any)
		if rr["table"] == table {
			out = append(out, rr["row"].(map[string]any)["id"].(string))
		}
	}
	return out
}

func has(list []string, id string) bool {
	for _, s := range list {
		if s == id {
			return true
		}
	}
	return false
}

func TestPushRejectsPerRow(t *testing.T) {
	e := newSyncEnv(t)
	ada := e.signUp("ada@example.com")
	bob := e.signUp("bob@example.com")

	bobProject := model.NewID()
	if code, m := e.push(bob, project(bobProject, bob.ws, nil)); code != 200 || m["accepted"] != float64(1) {
		t.Fatalf("bob push = %d %v", code, m)
	}
	good := model.NewID()
	identA, identB := model.NewID(), model.NewID()
	chainRows, _, _, _, _ := chain(ada)
	badTask := task(model.NewID(), ada.ws, model.NewID(), model.NewID(), model.NewID(), ada.member, nil)
	badPriority := project(model.NewID(), ada.ws, row{"restricted": 7})
	tests := []struct {
		name string
		rows []row
		want string
	}{
		{"team-only table", []row{tableRow("teams", row{"id": model.NewID(), "workspace_id": ada.ws})}, "teams:not_allowed"},
		{"users table", []row{tableRow("users", row{"id": model.NewID()})}, "users:not_allowed"},
		{"unknown table", []row{tableRow("accounts", row{"id": model.NewID()})}, "accounts:not_allowed"},
		{"unknown column", []row{project(model.NewID(), ada.ws, row{"nope": 1})}, "projects:invalid_row"},
		{"server_seq column", []row{project(model.NewID(), ada.ws, row{"server_seq": 9})}, "projects:invalid_row"},
		{"nested value", []row{project(model.NewID(), ada.ws, row{"name": row{"a": 1}})}, "projects:invalid_row"},
		{"missing pk", []row{tableRow("projects", row{"workspace_id": ada.ws, "name": "x"})}, "projects:invalid_row"},
		{"wrong workspace", []row{project(model.NewID(), bob.ws, nil)}, "projects:workspace_mismatch"},
		{"id of another workspace", []row{project(bobProject, ada.ws, nil)}, "projects:conflict"},
		{"team workspace kind", []row{tableRow("workspaces", row{"id": ada.ws, "kind": "team"})}, "workspaces:invalid_row"},
		{"other user membership", []row{tableRow("memberships", row{"id": model.NewID(), "workspace_id": ada.ws, "user_id": bob.id})}, "memberships:invalid_row"},
		{"missing parent", []row{badTask}, "tasks:foreign_key"},
		{"check constraint", []row{badPriority}, "projects:check"},
		{"unique violation keeps the rest", []row{project(good, ada.ws, nil), project(identA, ada.ws, row{"identifier": "AB"}),
			project(identB, ada.ws, row{"identifier": "AB"})}, "projects:unique"},
		{"child before parent", []row{chainRows[3], chainRows[2], chainRows[1], chainRows[0]}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, m := e.push(ada, tc.rows...)
			if code != 200 {
				t.Fatalf("push = %d %v", code, m)
			}
			got := rejects(m)
			if tc.want == "" {
				if len(got) != 0 || m["accepted"] != float64(len(tc.rows)) {
					t.Errorf("accepted %v rejected %v, want all accepted", m["accepted"], got)
				}
				return
			}
			if len(got) != 1 || got[0] != tc.want {
				t.Errorf("rejected = %v, want [%s]", got, tc.want)
			}
		})
	}

	// the unique violation did not roll back the good row or the first identifier
	_, m := e.pull(ada, "")
	ids := pulledIDs(m, "projects")
	if !has(ids, good) || !has(ids, identA) || has(ids, identB) {
		t.Errorf("projects after unique violation = %v", ids)
	}
	// the rejected row of another workspace did not change it
	var name string
	if err := e.db.QueryRow(`SELECT workspace_id FROM projects WHERE id = $1`, bobProject).Scan(&name); err != nil || name != bob.ws {
		t.Errorf("foreign project workspace = %q, %v", name, err)
	}
}

func TestPushRules(t *testing.T) {
	e := newSyncEnv(t)
	ada := e.signUp("ada@example.com")
	bob := e.signUp("bob@example.com")

	code, m := e.do("POST", "/v1/workspaces", ada.token, row{"name": "Team"})
	if code != 201 {
		t.Fatalf("create workspace = %d", code)
	}
	team := user{token: ada.token, ws: m["id"].(string)}
	if code, m := e.push(team); code != 403 || m["error"] != "forbidden" {
		t.Errorf("team push = %d %v, want 403 forbidden", code, m)
	}
	if code, _ := e.push(user{token: bob.token, ws: ada.ws}); code != 404 {
		t.Errorf("push into another user's personal workspace = %d, want 404", code)
	}
	if code, _ := e.push(user{ws: ada.ws}); code != 401 {
		t.Errorf("push without token = %d, want 401", code)
	}
	many := make([]row, 1001)
	for i := range many {
		many[i] = tableRow("projects", row{})
	}
	if code, m := e.push(ada, many...); code != 400 {
		t.Errorf("1001 rows = %d %v, want 400", code, m)
	}
	if code, _ := e.do("POST", "/v1/w/"+ada.ws+"/sync/push", ada.token, "not an object"); code != 400 {
		t.Errorf("malformed body = %d, want 400", code)
	}
}

func TestPushLastWriterWinsAndPull(t *testing.T) {
	e := newSyncEnv(t)
	ada := e.signUp("ada@example.com")
	rows, pid, _, _, tid := chain(ada)

	code, m := e.push(ada, rows...)
	if code != 200 || m["cursor"].(float64) < 1 {
		t.Fatalf("push = %d %v", code, m)
	}
	cursor := m["cursor"].(float64)
	e.push(ada, project(pid, ada.ws, row{"name": "first"}))
	code, m = e.push(ada, project(pid, ada.ws, row{"name": "second"}))
	if code != 200 || m["accepted"] != float64(1) || m["cursor"].(float64) <= cursor {
		t.Fatalf("second push = %d %v", code, m)
	}
	if code, m := e.push(ada); code != 200 || m["cursor"] != float64(0) || m["accepted"] != float64(0) {
		t.Errorf("empty push = %d %v, want cursor 0", code, m)
	}

	code, m = e.pull(ada, "since=0")
	if code != 200 {
		t.Fatalf("pull = %d", code)
	}
	var name string
	for _, r := range m["rows"].([]any) {
		rr := r.(map[string]any)
		if rr["table"] == "projects" && rr["row"].(map[string]any)["id"] == pid {
			name = rr["row"].(map[string]any)["name"].(string)
			if _, ok := rr["row"].(map[string]any)["server_seq"]; ok {
				t.Error("server_seq must not be part of a pulled row")
			}
		}
	}
	if name != "second" || !has(pulledIDs(m, "tasks"), tid) || m["more"] != false {
		t.Errorf("pulled name %q, tasks %v, more %v", name, pulledIDs(m, "tasks"), m["more"])
	}
	users := m["users"].([]any)
	if len(users) != 1 || users[0].(map[string]any)["id"] != ada.id {
		t.Errorf("users = %v, want only ada", users)
	}
	var last float64
	if err := e.db.QueryRow(`SELECT last_seq FROM workspace_sync WHERE workspace_id = $1`, ada.ws).Scan(&last); err != nil {
		t.Fatal(err)
	}
	if m["next_cursor"] != last {
		t.Errorf("next_cursor = %v, want %v", m["next_cursor"], last)
	}
	// nothing new: the cursor stays
	if _, again := e.pull(ada, "since="+jsonNum(m["next_cursor"])); len(again["rows"].([]any)) != 0 || again["next_cursor"] != m["next_cursor"] || again["more"] != false {
		t.Errorf("pull after cursor = %v", again)
	}
}

func jsonNum(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestPullPagesNeverSplitATransaction(t *testing.T) {
	e := newSyncEnv(t)
	ada := e.signUp("ada@example.com")
	rows, pid, planID, statusID, _ := chain(ada) // one transaction, four rows
	e.push(ada, rows...)
	e.push(ada, project(model.NewID(), ada.ws, nil))
	e.push(ada, project(model.NewID(), ada.ws, nil), project(model.NewID(), ada.ws, nil))

	_, all := e.pull(ada, "")
	total := len(all["rows"].([]any))
	seen := map[string]bool{}
	var cursors []float64
	since, pages := "0", 0
	for {
		code, m := e.pull(ada, "limit=1&since="+since)
		if code != 200 {
			t.Fatalf("pull = %d", code)
		}
		pages++
		ids := pulledIDs(m, "projects")
		if has(ids, pid) { // the whole chain arrives with its project
			if !has(pulledIDs(m, "plans"), planID) || !has(pulledIDs(m, "statuses"), statusID) || len(pulledIDs(m, "tasks")) != 1 {
				t.Errorf("transaction split: plans %v statuses %v", pulledIDs(m, "plans"), pulledIDs(m, "statuses"))
			}
		}
		for _, r := range m["rows"].([]any) {
			rr := r.(map[string]any)["row"].(map[string]any)
			key := r.(map[string]any)["table"].(string) + "/" + jsonNum(rr["id"]) + jsonNum(rr["task_id"])
			if seen[key] && rr["id"] != nil {
				t.Errorf("row %s delivered twice", key)
			}
			seen[key] = true
		}
		cursors = append(cursors, m["next_cursor"].(float64))
		since = jsonNum(m["next_cursor"])
		if m["more"] == false {
			break
		}
		if pages > 50 {
			t.Fatal("paging does not end")
		}
	}
	for i := 1; i < len(cursors); i++ {
		if cursors[i] <= cursors[i-1] {
			t.Errorf("cursors not increasing: %v", cursors)
		}
	}
	if pages < 3 || len(seen) != total {
		t.Errorf("pages = %d, distinct rows = %d, want >= 3 pages and %d rows", pages, len(seen), total)
	}
	if cursors[len(cursors)-1] != all["next_cursor"] {
		t.Errorf("last cursor %v, want %v", cursors[len(cursors)-1], all["next_cursor"])
	}
}

func TestPullVisibility(t *testing.T) {
	e := newSyncEnv(t)
	ada := e.signUp("ada@example.com")
	bob := e.signUp("bob@example.com")
	code, m := e.do("POST", "/v1/workspaces", ada.token, row{"name": "Team"})
	if code != 201 {
		t.Fatalf("create workspace = %d", code)
	}
	ws := m["id"].(string)
	var memberRole, adminRole string
	for key, dst := range map[string]*string{"member": &memberRole, "admin": &adminRole} {
		if err := e.db.QueryRow(`SELECT id FROM roles WHERE workspace_id = $1 AND system_key = $2`, ws, key).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	var adaMember string
	if err := e.db.QueryRow(`SELECT id FROM memberships WHERE workspace_id = $1`, ws).Scan(&adaMember); err != nil {
		t.Fatal(err)
	}
	bobMember := model.NewID()
	pid, openPlan, secretPlan := model.NewID(), model.NewID(), model.NewID()
	openStatus, secretStatus, openTask, secretTask := model.NewID(), model.NewID(), model.NewID(), model.NewID()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO memberships (id, workspace_id, user_id, role_id, joined_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`, bobMember, ws, bob.id, memberRole, tsNow)
	exec(`INSERT INTO projects (id, workspace_id, name, created_at, updated_at) VALUES ($1, $2, 'p', $3, $3)`, pid, ws, tsNow)
	for _, p := range []struct {
		id         string
		restricted int
	}{{openPlan, 0}, {secretPlan, 1}} {
		exec(`INSERT INTO plans (id, workspace_id, project_id, name, restricted, created_at, updated_at) VALUES ($1, $2, $3, $1, $4, $5, $5)`, p.id, ws, pid, p.restricted, tsNow)
	}
	exec(`INSERT INTO plan_access (id, workspace_id, plan_id, role_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`, model.NewID(), ws, secretPlan, adminRole, tsNow)
	for _, s := range [][2]string{{openStatus, openPlan}, {secretStatus, secretPlan}} {
		exec(`INSERT INTO statuses (id, workspace_id, plan_id, title, color, category, position, updated_at) VALUES ($1, $2, $3, 's', 'c', 'todo', 'a', $4)`, s[0], ws, s[1], tsNow)
	}
	for _, k := range [][3]string{{openTask, openPlan, openStatus}, {secretTask, secretPlan, secretStatus}} {
		exec(`INSERT INTO tasks (id, workspace_id, project_id, plan_id, status_id, created_by, title, position, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, 't', 'a', $7, $7)`,
			k[0], ws, pid, k[1], k[2], adaMember, tsNow)
	}
	exec(`INSERT INTO task_relations (workspace_id, project_id, task_id, related_task_id, kind, created_at, updated_at) VALUES ($1, $2, $3, $4, 'relates', $5, $5)`, ws, pid, openTask, secretTask, tsNow)
	exec(`INSERT INTO task_events (id, workspace_id, task_id, actor_id, action, created_at, updated_at) VALUES ($1, $2, $3, $4, 'created', $5, $5)`, model.NewID(), ws, secretTask, adaMember, tsNow)

	pullAs := func(token string) map[string]any {
		code, m := e.do("GET", "/v1/w/"+ws+"/sync/pull", token, nil)
		if code != 200 {
			t.Fatalf("pull = %d %v", code, m)
		}
		return m
	}
	owner, member := pullAs(ada.token), pullAs(bob.token)
	for _, tc := range []struct {
		table   string
		id      string
		owner   bool
		visible bool
	}{
		{"projects", pid, true, true},
		{"plans", openPlan, true, true},
		{"plans", secretPlan, true, false},
		{"statuses", secretStatus, true, false},
		{"tasks", openTask, true, true},
		{"tasks", secretTask, true, false},
	} {
		if got := has(pulledIDs(owner, tc.table), tc.id); got != tc.owner {
			t.Errorf("owner sees %s %s = %v", tc.table, tc.id, got)
		}
		if got := has(pulledIDs(member, tc.table), tc.id); got != tc.visible {
			t.Errorf("member sees %s %s = %v, want %v", tc.table, tc.id, got, tc.visible)
		}
	}
	if len(pulledIDs(owner, "task_events")) != 1 || len(pulledIDs(member, "task_events")) != 0 {
		t.Errorf("task_events owner %d member %d, want 1 and 0", len(pulledIDs(owner, "task_events")), len(pulledIDs(member, "task_events")))
	}
	count := func(m map[string]any, table string) int {
		n := 0
		for _, r := range m["rows"].([]any) {
			if r.(map[string]any)["table"] == table {
				n++
			}
		}
		return n
	}
	if count(owner, "task_relations") != 1 || count(member, "task_relations") != 0 {
		t.Errorf("task_relations with a hidden end: owner %d member %d, want 1 and 0", count(owner, "task_relations"), count(member, "task_relations"))
	}
	if count(member, "memberships") != 2 || count(member, "roles") != 4 || count(member, "workspaces") != 1 {
		t.Errorf("always-visible rows missing for the member")
	}
	if len(member["users"].([]any)) != 2 {
		t.Errorf("users = %v, want ada and bob", member["users"])
	}
	if member["access_epoch"].(float64) < 1 { // the plan_access insert
		t.Errorf("access_epoch = %v", member["access_epoch"])
	}
}

func TestSyncStatusCodes(t *testing.T) {
	e := newSyncEnv(t)
	ada := e.signUp("ada@example.com")
	bob := e.signUp("bob@example.com")
	if code, _ := e.do("GET", "/v1/w/"+ada.ws+"/sync/pull", "", nil); code != 401 {
		t.Errorf("no token = %d", code)
	}
	if code, _ := e.do("GET", "/v1/w/"+ada.ws+"/sync/pull", bob.token, nil); code != 404 {
		t.Errorf("foreign workspace = %d", code)
	}
	if code, _ := e.pull(ada, "since=abc"); code != 400 {
		t.Errorf("bad since = %d", code)
	}
	if code, _ := e.pull(ada, "since=-1"); code != 400 {
		t.Errorf("negative since = %d", code)
	}
	if code, _ := e.do("GET", "/v1/events", "", nil); code != 401 {
		t.Errorf("events without token = %d", code)
	}
}

func TestPurge(t *testing.T) {
	e := newSyncEnv(t)
	ada := e.signUp("ada@example.com")
	rows, pid, planID, statusID, oldTask := chain(ada)
	youngTask, parentTask, childTask := model.NewID(), model.NewID(), model.NewID()
	old := "2020-01-01T00:00:00Z"
	young := time.Now().UTC().Format(time.RFC3339)
	label := model.NewID()
	rows[3] = task(oldTask, ada.ws, pid, planID, statusID, ada.member, row{"deleted_at": old})
	rows = append(rows,
		task(youngTask, ada.ws, pid, planID, statusID, ada.member, row{"deleted_at": young}),
		// an old deleted parent keeps living while its child does
		task(parentTask, ada.ws, pid, planID, statusID, ada.member, row{"deleted_at": old}),
		task(childTask, ada.ws, pid, planID, statusID, ada.member, row{"parent_id": parentTask}),
		tableRow("labels", row{"id": label, "workspace_id": ada.ws, "project_id": pid, "name": "l", "color": "c", "position": "a", "created_at": tsNow, "updated_at": tsNow}),
		tableRow("task_labels", row{"workspace_id": ada.ws, "project_id": pid, "task_id": youngTask, "label_id": label, "created_at": tsNow, "updated_at": tsNow, "removed_at": old}),
		tableRow("task_comments", row{"id": model.NewID(), "workspace_id": ada.ws, "task_id": oldTask, "author_id": ada.member, "body": "b", "created_at": tsNow, "updated_at": tsNow}),
		tableRow("task_comments", row{"id": model.NewID(), "workspace_id": ada.ws, "task_id": youngTask, "author_id": ada.member, "body": "old", "created_at": tsNow, "updated_at": tsNow, "deleted_at": old}),
		tableRow("task_comments", row{"id": model.NewID(), "workspace_id": ada.ws, "task_id": youngTask, "author_id": ada.member, "body": "young", "created_at": tsNow, "updated_at": tsNow, "deleted_at": young}),
		tableRow("task_events", row{"id": model.NewID(), "workspace_id": ada.ws, "task_id": oldTask, "actor_id": ada.member, "action": "created", "created_at": tsNow, "updated_at": tsNow}),
	)
	code, m := e.push(ada, rows...)
	if code != 200 || len(rejects(m)) != 0 {
		t.Fatalf("push = %d %v", code, m)
	}
	pushSeq := m["cursor"].(float64)

	if code, _ := e.pull(ada, "since=1"); code != 200 {
		t.Fatalf("pull before purge = %d", code)
	}
	if err := e.sync.Purge(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
	count := func(q string, args ...any) int {
		var n int
		if err := e.db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, tc := range []struct {
		name string
		q    string
		args []any
		want int
	}{
		{"old deleted task", `SELECT count(*) FROM tasks WHERE id = $1`, []any{oldTask}, 0},
		{"its comment", `SELECT count(*) FROM task_comments WHERE task_id = $1`, []any{oldTask}, 0},
		{"its event", `SELECT count(*) FROM task_events WHERE task_id = $1`, []any{oldTask}, 0},
		{"young deleted task", `SELECT count(*) FROM tasks WHERE id = $1`, []any{youngTask}, 1},
		{"old deleted parent with a live child", `SELECT count(*) FROM tasks WHERE id = $1`, []any{parentTask}, 1},
		{"old removed task_label", `SELECT count(*) FROM task_labels WHERE task_id = $1`, []any{youngTask}, 0},
		{"old deleted comment", `SELECT count(*) FROM task_comments WHERE body = 'old'`, nil, 0},
		{"young deleted comment", `SELECT count(*) FROM task_comments WHERE body = 'young'`, nil, 1},
		{"project stays", `SELECT count(*) FROM projects WHERE id = $1`, []any{pid}, 1},
	} {
		if got := count(tc.q, tc.args...); got != tc.want {
			t.Errorf("%s: %d rows, want %d", tc.name, got, tc.want)
		}
	}
	var purged float64
	if err := e.db.QueryRow(`SELECT purged_before_seq FROM workspace_sync WHERE workspace_id = $1`, ada.ws).Scan(&purged); err != nil {
		t.Fatal(err)
	}
	if purged != pushSeq {
		t.Errorf("purged_before_seq = %v, want %v (the push)", purged, pushSeq)
	}
	if code, m := e.pull(ada, "since=1"); code != 410 || m["error"] != "resync_required" {
		t.Errorf("pull behind the watermark = %d %v, want 410 resync_required", code, m)
	}
	for _, since := range []string{"0", jsonNum(purged)} {
		if code, _ := e.pull(ada, "since="+since); code != 200 {
			t.Errorf("pull since=%s = %d, want 200", since, code)
		}
	}
	// a second run has nothing to do and keeps the watermark
	if err := e.sync.Purge(context.Background(), time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestEventsStream(t *testing.T) {
	e := newSyncEnv(t)
	ada := e.signUp("ada@example.com")
	bob := e.signUp("bob@example.com")
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	go realtime.Listen(ctx, os.Getenv("YAP_TEST_PG_DSN"), e.hub)

	connect := func(token string) <-chan string {
		req, _ := http.NewRequestWithContext(ctx, "GET", e.srv.URL+"/v1/events", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatalf("events = %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		lines := make(chan string, 64)
		go func() {
			defer resp.Body.Close()
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
				lines <- sc.Text()
			}
		}()
		return lines
	}
	adaLines, bobLines := connect(ada.token), connect(bob.token)

	// The listener may not be connected yet; every write is a new event.
	deadline := time.After(15 * time.Second)
	var event, data string
	for i := 0; data == ""; i++ {
		e.push(ada, project(model.NewID(), ada.ws, nil))
		select {
		case line := <-adaLines:
			if line == "event: changed" {
				event = line
				data = <-adaLines
			}
		case <-time.After(200 * time.Millisecond):
		case <-deadline:
			t.Fatal("no changed event")
		}
	}
	var got struct {
		WS  string `json:"ws"`
		Seq int64  `json:"seq"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(data, "data: ")), &got); err != nil || got.WS != ada.ws || got.Seq < 1 || event == "" {
		t.Errorf("event %q data %q", event, data)
	}
	select {
	case line := <-bobLines:
		t.Errorf("bob received %q for ada's workspace", line)
	case <-time.After(200 * time.Millisecond):
	}
}

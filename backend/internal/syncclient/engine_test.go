package syncclient_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	sc "github.com/emre-tiryaki/YAP/backend/internal/syncclient"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

func TestMain(m *testing.M) { os.Exit(testdb.Run(m)) }

const ts = "2026-01-01T00:00:00Z"

// fakeServer scripts the server's answers.
type fakeServer struct {
	mu         sync.Mutex
	workspaces []sc.Workspace
	pull       func(ws string, since int64) (int, any)
	push       func(ws string, rows []sc.Row) sc.PushResult
	pushed     [][]sc.Row
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == "/v1/workspaces":
		_ = json.NewEncoder(w).Encode(f.workspaces)
	case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/sync/pull"):
		var since int64
		_ = json.Unmarshal([]byte(r.URL.Query().Get("since")), &since)
		status, body := f.pull(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v1/w/"), "/sync/pull"), since)
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	case r.Method == "POST":
		var req struct{ Rows []sc.Row }
		_ = json.NewDecoder(r.Body).Decode(&req)
		f.pushed = append(f.pushed, req.Rows)
		res := sc.PushResult{Accepted: len(req.Rows), Rejected: []sc.Rejected{}}
		if f.push != nil {
			res = f.push("", req.Rows)
		}
		_ = json.NewEncoder(w).Encode(res)
	}
}

type tokens map[string]string

func (t tokens) Get(u string) (string, error) {
	if v, ok := t[u]; ok {
		return v, nil
	}
	return "", model.ErrNoCredential
}
func (t tokens) Set(u, v string) error { t[u] = v; return nil }
func (t tokens) Delete(u string) error { delete(t, u); return nil }

type env struct {
	t       *testing.T
	db      *sql.DB
	fake    *fakeServer
	engine  *sc.Engine
	session model.Session
	tokens  tokens
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	db, err := database.New(ctx, testdb.Path(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	session, err := service.NewSessionService(db, repository.NewSessionRepository(), repository.NewRoleRepository()).Bootstrap(ctx, "me")
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeServer{}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	tok := tokens{session.UserID: "tok"}
	e := &env{t: t, db: db, fake: fake, session: session, tokens: tok}
	e.engine = sc.NewEngine(ctx, db, srv.URL, func() model.Session { return session }, tok, sc.NewHub())
	e.engine.SetToken("tok")
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.db.Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) login() {
	e.exec(`INSERT INTO local_account (id, user_id, email, server_url) VALUES (1, ?, 'a@b.c', 'x')`, e.session.UserID)
}

func project(id, ws, name string) sc.Row {
	return sc.Row{Table: "projects", Row: map[string]any{"id": id, "workspace_id": ws, "name": name,
		"created_at": ts, "updated_at": ts, "next_task_number": json.Number("1"), "restricted": json.Number("0"),
		"server_only_column": "ignored"}}
}

func teamWorkspace(id string) sc.Row {
	return sc.Row{Table: "workspaces", Row: map[string]any{"id": id, "kind": "team", "name": "T", "created_at": ts, "updated_at": ts}}
}

func page(next, epoch int64, rows ...sc.Row) map[string]any {
	return map[string]any{"rows": rows, "users": []sc.User{{ID: model.NewID(), DisplayName: "Other", UpdatedAt: ts}},
		"next_cursor": next, "more": false, "access_epoch": epoch}
}

func TestPullAppliesRowsAndKeepsPendingEdits(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ws := e.session.WorkspaceID
	e.login()
	edited, fresh := model.NewID(), model.NewID()
	e.exec(`INSERT INTO projects (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, 'local edit', ?, ?)`, edited, ws, ts, ts)
	if n := e.count(`SELECT count(*) FROM sync_outbox`); n != 1 {
		t.Fatalf("outbox = %d, want 1", n)
	}
	e.fake.workspaces = []sc.Workspace{{ID: ws, Kind: "personal"}}
	e.fake.pull = func(string, int64) (int, any) {
		return 200, page(7, 3, project(edited, ws, "server version"), project(fresh, ws, "from server"),
			sc.Row{Table: "widgets", Row: map[string]any{"id": "x"}})
	}
	if err := e.engine.PullOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var name string
	e.db.QueryRow(`SELECT name FROM projects WHERE id = ?`, edited).Scan(&name)
	if name != "local edit" {
		t.Errorf("pending local edit overwritten: %q", name)
	}
	e.db.QueryRow(`SELECT name FROM projects WHERE id = ?`, fresh).Scan(&name)
	if name != "from server" {
		t.Errorf("pulled row = %q", name)
	}
	var cursor, epoch int64
	e.db.QueryRow(`SELECT cursor, access_epoch FROM sync_state WHERE workspace_id = ?`, ws).Scan(&cursor, &epoch)
	if cursor != 7 || epoch != 3 {
		t.Errorf("state = cursor %d epoch %d, want 7 and 3", cursor, epoch)
	}
	if n := e.count(`SELECT count(*) FROM sync_outbox`); n != 1 || e.count(`SELECT active FROM sync_apply`) != 0 {
		t.Errorf("applying queued rows or left the triggers off")
	}
	if e.count(`SELECT count(*) FROM users WHERE display_name = 'Other'`) != 1 {
		t.Errorf("pulled user missing")
	}
}

func TestPullReloadsWhenTheAccessEpochChanges(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	team, keep, hidden := model.NewID(), model.NewID(), model.NewID()
	e.fake.workspaces = []sc.Workspace{{ID: team, Kind: "team"}}
	epoch := int64(1)
	e.fake.pull = func(ws string, since int64) (int, any) {
		if epoch == 1 {
			return 200, page(3, 1, teamWorkspace(team), project(keep, team, "keep"), project(hidden, team, "hidden"))
		}
		if since != 0 && since != 3 { // the probe with the old cursor, then from zero
			t.Errorf("reload pulled since=%d", since)
		}
		return 200, page(4, 2, teamWorkspace(team), project(keep, team, "keep"))
	}
	if err := e.engine.PullOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM projects WHERE workspace_id = ?`, team) != 2 {
		t.Fatal("first pull did not apply")
	}
	epoch = 2
	if err := e.engine.PullOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM projects WHERE id = ?`, hidden) != 0 || e.count(`SELECT count(*) FROM projects WHERE id = ?`, keep) != 1 {
		t.Errorf("cache not reloaded after the epoch change")
	}
}

func TestPullDropsATeamWorkspaceTheAccountLost(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	team := model.NewID()
	e.fake.workspaces = []sc.Workspace{{ID: team, Kind: "team"}}
	e.fake.pull = func(string, int64) (int, any) {
		return 200, page(2, 1, teamWorkspace(team), project(model.NewID(), team, "p"))
	}
	if err := e.engine.PullOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.fake.workspaces = nil
	if err := e.engine.PullOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM workspaces WHERE id = ?`, team) != 0 || e.count(`SELECT count(*) FROM projects WHERE workspace_id = ?`, team) != 0 ||
		e.count(`SELECT count(*) FROM sync_state WHERE workspace_id = ?`, team) != 0 {
		t.Errorf("cache of the lost workspace is still there")
	}
	if e.count(`SELECT count(*) FROM users WHERE display_name = 'Other'`) != 0 {
		t.Errorf("user without a shared workspace kept")
	}
	if e.count(`SELECT count(*) FROM users WHERE id = ?`, e.session.UserID) != 1 {
		t.Errorf("identity user deleted")
	}
}

func TestPullSkipsRowsALocalConstraintRefuses(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ws := e.session.WorkspaceID
	e.exec(`INSERT INTO projects (id, workspace_id, name, identifier, created_at, updated_at) VALUES (?, ?, 'a', 'AB', ?, ?)`, model.NewID(), ws, ts, ts)
	clash := project(model.NewID(), ws, "b")
	clash.Row["identifier"] = "AB"
	e.fake.workspaces = []sc.Workspace{{ID: ws, Kind: "personal"}}
	e.fake.pull = func(string, int64) (int, any) { return 200, page(9, 1, clash) }
	if err := e.engine.PullOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var cursor int64
	e.db.QueryRow(`SELECT cursor FROM sync_state WHERE workspace_id = ?`, ws).Scan(&cursor)
	if cursor != 0 {
		t.Errorf("cursor = %d, want 0 so the skipped row comes again", cursor)
	}
}

func TestPushSendsRowsAndKeepsRejections(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ws := e.session.WorkspaceID
	e.login()
	pid, gone := model.NewID(), model.NewID()
	e.exec(`INSERT INTO projects (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, 'p', ?, ?)`, pid, ws, ts, ts)
	e.exec(`INSERT INTO projects (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, 'g', ?, ?)`, gone, ws, ts, ts)
	e.exec(`DELETE FROM projects WHERE id = ?`, gone)
	reject := true
	e.fake.push = func(_ string, rows []sc.Row) sc.PushResult {
		if reject {
			return sc.PushResult{Accepted: 0, Rejected: []sc.Rejected{{Table: "projects", PK: map[string]any{"id": pid}, Reason: "unique"}}}
		}
		return sc.PushResult{Accepted: len(rows), Rejected: []sc.Rejected{}}
	}
	if err := e.engine.PushOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.fake.pushed) != 1 || len(e.fake.pushed[0]) != 1 || e.fake.pushed[0][0].Row["id"] != pid {
		t.Fatalf("pushed = %+v, want only the live project", e.fake.pushed)
	}
	if e.count(`SELECT count(*) FROM sync_outbox`) != 0 {
		t.Errorf("sent entries stay in the outbox")
	}
	st, err := e.engine.Status(ctx)
	if err != nil || st.Workspaces[0].State != "rejected" || len(st.Workspaces[0].Rejected) != 1 || st.Workspaces[0].Rejected[0].Reason != "unique" {
		t.Fatalf("status = %+v, %v", st, err)
	}

	// The user fixes the row: the next push is accepted and clears the rejection.
	reject = false
	e.exec(`UPDATE projects SET name = 'fixed' WHERE id = ?`, pid)
	if err := e.engine.PushOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM sync_rejected`) != 0 {
		t.Errorf("rejection not cleared after an accepted push")
	}
	if st, _ = e.engine.Status(ctx); st.Workspaces[0].State != "synced" {
		t.Errorf("state = %q, want synced", st.Workspaces[0].State)
	}
}

func TestResyncPushesThenReloads(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ws := e.session.WorkspaceID
	e.login()
	e.exec(`INSERT INTO sync_state (workspace_id, cursor, access_epoch) VALUES (?, 5, 1)`, ws)
	e.exec(`INSERT INTO projects (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, 'p', ?, ?)`, model.NewID(), ws, ts, ts)
	e.fake.workspaces = []sc.Workspace{{ID: ws, Kind: "personal"}}
	var calls []int64
	e.fake.pull = func(_ string, since int64) (int, any) {
		calls = append(calls, since)
		if since > 0 {
			return 410, map[string]string{"error": "resync_required"}
		}
		return 200, page(9, 1)
	}
	if err := e.engine.PullOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.fake.pushed) != 1 {
		t.Errorf("outbox not pushed before the reload: %d pushes", len(e.fake.pushed))
	}
	if len(calls) != 2 || calls[0] != 5 || calls[1] != 0 {
		t.Errorf("pull cursors = %v, want [5 0]", calls)
	}
}

func TestUnauthorizedLogsOut(t *testing.T) {
	e := newEnv(t)
	e.login()
	e.fake.workspaces = nil
	e.fake.pull = func(string, int64) (int, any) { return 200, page(0, 0) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":"unauthenticated"}`))
	}))
	defer srv.Close()
	engine := sc.NewEngine(context.Background(), e.db, srv.URL, func() model.Session { return e.session }, e.tokens, sc.NewHub())
	engine.SetToken("tok")
	if stopped := engine.Tick(context.Background(), true); !stopped {
		t.Error("engine kept running after a 401")
	}
	if _, err := e.tokens.Get(e.session.UserID); err == nil {
		t.Error("token not deleted")
	}
	if got := engine.State(context.Background()); got != "logged_out" {
		t.Errorf("state = %q, want logged_out", got)
	}
}

func TestClientErrors(t *testing.T) {
	status := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"some_code"}`))
	}))
	c := sc.NewClient(srv.URL, func() string { return "" })
	ctx := context.Background()
	for _, tc := range []struct {
		status int
		is     error
	}{{401, sc.ErrUnauthorized}, {500, sc.ErrOffline}, {409, nil}} {
		status = tc.status
		_, err := c.Pull(ctx, "ws", 0, 10)
		var api *sc.APIError
		if tc.is != nil && !errors.Is(err, tc.is) || tc.status == 409 && (!errors.As(err, &api) || api.Code != "some_code") {
			t.Errorf("status %d: err = %v", tc.status, err)
		}
	}
	srv.Close()
	if _, err := c.Pull(ctx, "ws", 0, 10); !errors.Is(err, sc.ErrOffline) {
		t.Errorf("closed server: err = %v, want ErrOffline", err)
	}
}

func TestEventsReadsChangedLines(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(": ping\n\nevent: changed\ndata: {\"ws\":\"w1\",\"seq\":3}\n\nevent: other\ndata: {\"ws\":\"no\"}\n\nevent: changed\ndata: {\"ws\":\"w2\",\"seq\":4}\n\n"))
	}))
	defer srv.Close()
	var got []string
	err := sc.NewClient(srv.URL, func() string { return "t" }).Events(context.Background(), func(ws string) { got = append(got, ws) })
	if !errors.Is(err, sc.ErrOffline) || len(got) != 2 || got[0] != "w1" || got[1] != "w2" {
		t.Errorf("events = %v, err = %v", got, err)
	}
}

func TestStartPullsRightAwayAndStopEndsTheLoop(t *testing.T) {
	e := newEnv(t)
	e.login()
	pulled := make(chan struct{}, 1)
	e.fake.workspaces = []sc.Workspace{{ID: e.session.WorkspaceID, Kind: "personal"}}
	e.fake.pull = func(string, int64) (int, any) {
		select {
		case pulled <- struct{}{}:
		default:
		}
		return 200, page(1, 1)
	}
	e.engine.Start()
	<-pulled
	e.engine.Stop()
	if st := e.engine.State(context.Background()); st != "ok" && st != "syncing" {
		t.Errorf("state = %q", st)
	}
}

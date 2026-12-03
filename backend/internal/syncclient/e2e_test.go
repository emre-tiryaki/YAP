package syncclient_test

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/handler"
	"github.com/emre-tiryaki/YAP/backend/internal/mail"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/realtime"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/storage"
	sc "github.com/emre-tiryaki/YAP/backend/internal/syncclient"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

// The end-to-end tests run the real server routes on PostgreSQL and two or
// three local SQLite devices. Rounds are driven by hand (no loop, no sleeps).

const password = "correct horse battery"

type world struct {
	t    *testing.T
	pg   *sql.DB
	srv  *httptest.Server
	sync *service.SyncService
}

func newWorld(t *testing.T) *world {
	t.Helper()
	pg := testdb.Postgres(t)
	auth := service.NewAuthService(pg, pgrepo.NewAccountRepository(), pgrepo.NewSessionRepository(),
		pgrepo.NewRoleRepository(), &mail.LogSender{}, "https://yap.test")
	sessionSvc := service.NewSessionService(pg, pgrepo.NewSessionRepository(), pgrepo.NewRoleRepository())
	repo, err := pgrepo.NewSyncRepository(context.Background(), pg)
	if err != nil {
		t.Fatal(err)
	}
	syncSvc := service.NewSyncService(pg, repo)
	mux := http.NewServeMux()
	handler.NewAuthHandler(auth, handler.NewLimiter(), false).Register(mux)
	sessions := handler.ServerSessions(auth, sessionSvc)
	handler.NewSyncHandler(sessions, syncSvc, auth, sessionSvc, realtime.NewHub()).Register(mux)
	projectRepo, taskRepo := pgrepo.NewProjectRepository(), pgrepo.NewTaskRepository()
	handler.NewProjectHandler(sessions, service.NewProjectService(pg, projectRepo, pgrepo.NewSettingsRepository()).
		WithAccess(pgrepo.NewAccessRepository())).Register(mux)
	handler.NewTaskHandler(sessions, service.NewTaskService(pg, projectRepo, taskRepo, pgrepo.NewTaskActivityRepository())).Register(mux)
	handler.NewInvitationHandler(sessions, service.NewInvitationService(auth, pgrepo.NewInvitationRepository()), auth,
		handler.NewLimiter(), false, true).Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &world{t: t, pg: pg, srv: srv, sync: syncSvc}
}

func (w *world) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.pg.Exec(q, args...); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
}

func (w *world) str(q string, args ...any) string {
	w.t.Helper()
	var s string
	if err := w.pg.QueryRow(q, args...).Scan(&s); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
	return s
}

type device struct {
	t        *testing.T
	db       *sql.DB
	identity *service.Identity
	engine   *sc.Engine
	accounts *service.ServerAccountService
	projects *service.ProjectService
	tasks    *service.TaskService
	labels   *service.LabelService
	tokens   tokens
	backups  string
}

func (w *world) newDevice() *device {
	t := w.t
	ctx := context.Background()
	db, err := database.New(ctx, testdb.Path(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	sessionSvc := service.NewSessionService(db, repository.NewSessionRepository(), repository.NewRoleRepository())
	session, err := sessionSvc.Bootstrap(ctx, "device")
	if err != nil {
		t.Fatal(err)
	}
	identity := service.NewIdentity(session)
	store, err := storage.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	settings := repository.NewSettingsRepository()
	accountSvc := service.NewAccountService(db, repository.NewAccountRepository(), repository.NewResourceRepository(),
		repository.NewWorkspaceRepository(), settings, store, "device")
	d := &device{t: t, db: db, identity: identity, tokens: tokens{}, backups: t.TempDir()}
	d.engine = sc.NewEngine(ctx, db, w.srv.URL, identity.Current, d.tokens, sc.NewHub())
	d.engine.ManualRounds = true
	d.accounts = service.NewServerAccountService(db, repository.NewLocalAccountRepository(), accountSvc, sessionSvc,
		identity, d.engine, d.tokens, w.srv.URL, d.backups)
	projectRepo := repository.NewProjectRepository()
	taskRepo := repository.NewTaskRepository()
	d.projects = service.NewProjectService(db, projectRepo, settings).WithAccess(repository.NewAccessRepository())
	d.tasks = service.NewTaskService(db, projectRepo, taskRepo, repository.NewTaskActivityRepository())
	d.labels = service.NewLabelService(db, projectRepo, repository.NewLabelRepository())
	return d
}

func (d *device) session() model.Session { return d.identity.Current() }

func (d *device) str(q string, args ...any) string {
	d.t.Helper()
	var s sql.NullString
	if err := d.db.QueryRow(q, args...).Scan(&s); err != nil && !errors.Is(err, sql.ErrNoRows) {
		d.t.Fatalf("%s: %v", q, err)
	}
	return s.String
}

func (d *device) count(q string, args ...any) int {
	d.t.Helper()
	var n int
	if err := d.db.QueryRow(q, args...).Scan(&n); err != nil {
		d.t.Fatalf("%s: %v", q, err)
	}
	return n
}

// seed makes a project with one task and returns their ids.
func (d *device) seed(project, title string) (projectID, taskID string) {
	d.t.Helper()
	ctx := context.Background()
	p, err := d.projects.Create(ctx, d.session(), service.CreateProjectInput{Name: project, UserID: d.session().UserID})
	if err != nil {
		d.t.Fatal(err)
	}
	task, err := d.tasks.Create(ctx, d.session(), p.ID, service.CreateTaskInput{Title: title})
	if err != nil {
		d.t.Fatal(err)
	}
	return p.ID, task.ID
}

func (d *device) retitle(taskID, title string) {
	d.t.Helper()
	if _, err := d.tasks.Update(context.Background(), d.session(), taskID, service.UpdateTaskInput{Title: &title}); err != nil {
		d.t.Fatal(err)
	}
}

func (d *device) title(taskID string) string {
	return d.str(`SELECT title FROM tasks WHERE id = ?`, taskID)
}

func (d *device) push() {
	d.t.Helper()
	if err := d.engine.PushOnce(context.Background()); err != nil {
		d.t.Fatalf("push: %v", err)
	}
}

func (d *device) pull() {
	d.t.Helper()
	if err := d.engine.PullOnce(context.Background()); err != nil {
		d.t.Fatalf("pull: %v", err)
	}
}

// signUp registers on the server from this device (merging its data).
func (d *device) signUp(email string) {
	d.t.Helper()
	if _, err := d.accounts.Register(context.Background(), email, password, "User "+email); err != nil {
		d.t.Fatalf("register: %v", err)
	}
}

func (d *device) login(email string) service.ServerLoginResult {
	d.t.Helper()
	res, err := d.accounts.Login(context.Background(), email, password)
	if err != nil {
		d.t.Fatalf("login: %v", err)
	}
	return res
}

// twoDevices returns devices a and b of one account; a has a project and a
// task that b already pulled.
func twoDevices(t *testing.T) (w *world, a, b *device, taskID string) {
	w = newWorld(t)
	a, b = w.newDevice(), w.newDevice()
	a.seed("Apollo", "first title")
	a.signUp("ada@example.com")
	a.push()
	taskID = a.str(`SELECT id FROM tasks WHERE title = 'first title' AND workspace_id = ?`, a.session().WorkspaceID)
	if res := b.login("ada@example.com"); res.NeedsResolve || res.BackupPath != "" {
		t.Fatalf("empty device login = %+v, want a silent replace", res)
	}
	return w, a, b, taskID
}

func TestE2ERegisterMergesThenAnEmptyDeviceReplaces(t *testing.T) {
	w, a, b, taskID := twoDevices(t)
	if got := b.title(taskID); got != "first title" {
		t.Fatalf("device b sees title %q, want the one device a pushed", got)
	}
	if a.session().WorkspaceID != b.session().WorkspaceID || a.session().UserID != b.session().UserID {
		t.Errorf("devices disagree on the identity: %+v vs %+v", a.session(), b.session())
	}
	if got := w.str(`SELECT title FROM tasks WHERE workspace_id = $1`, a.session().WorkspaceID); got != "first title" {
		t.Errorf("server has %q", got)
	}
	if n := a.count(`SELECT count(*) FROM sync_outbox`); n != 0 {
		t.Errorf("outbox after push = %d", n)
	}
	if got := a.str(`SELECT user_id FROM local_account`); got != a.session().UserID {
		t.Errorf("local_account user = %q", got)
	}
	st, err := b.engine.Status(context.Background())
	if err != nil || st.State != "ok" && st.State != "syncing" {
		t.Errorf("status = %+v, %v", st, err)
	}
}

func TestE2ELaterArrivalWins(t *testing.T) {
	_, a, b, taskID := twoDevices(t)
	a.retitle(taskID, "A title")
	b.retitle(taskID, "B title")
	a.push()
	b.push()
	a.pull()
	b.pull()
	if a.title(taskID) != "B title" || b.title(taskID) != "B title" {
		t.Errorf("titles = %q and %q, want B title on both", a.title(taskID), b.title(taskID))
	}
}

func TestE2EPullKeepsAPendingLocalEdit(t *testing.T) {
	_, a, b, taskID := twoDevices(t)
	a.retitle(taskID, "A edit")
	a.push()
	b.retitle(taskID, "B edit")
	b.pull() // a's version arrives while b's edit still waits
	if got := b.title(taskID); got != "B edit" {
		t.Fatalf("pull overwrote the pending edit: %q", got)
	}
	if n := b.count(`SELECT count(*) FROM sync_outbox`); n == 0 {
		t.Fatal("pending edit dropped from the outbox")
	}
	b.push()
	a.pull()
	b.pull()
	if a.title(taskID) != "B edit" || b.title(taskID) != "B edit" {
		t.Errorf("titles = %q and %q, want B edit on both", a.title(taskID), b.title(taskID))
	}
}

func TestE2EConstraintRejectionIsKeptAndShown(t *testing.T) {
	_, a, b, _ := twoDevices(t)
	ctx := context.Background()
	projectID := a.str(`SELECT id FROM projects WHERE workspace_id = ?`, a.session().WorkspaceID)
	if _, err := a.labels.Create(ctx, a.session(), projectID, service.CreateLabelInput{Name: "bug", Color: "red"}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.labels.Create(ctx, b.session(), projectID, service.CreateLabelInput{Name: "bug", Color: "red"}); err != nil {
		t.Fatal(err)
	}
	a.push()
	b.push() // the same name in the same project: the server refuses the second
	if got := b.str(`SELECT reason FROM sync_rejected WHERE table_name = 'labels'`); got != "unique" {
		t.Fatalf("sync_rejected reason = %q, want unique", got)
	}
	st, err := b.engine.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var personal sc.WorkspaceStatus
	for _, ws := range st.Workspaces {
		if ws.WorkspaceID == b.session().WorkspaceID {
			personal = ws
		}
	}
	if personal.State != "rejected" || len(personal.Rejected) != 1 || personal.Rejected[0].Table != "labels" {
		t.Errorf("status = %+v, want rejected labels", personal)
	}
	if n := b.count(`SELECT count(*) FROM labels WHERE name = 'bug' AND deleted_at IS NULL`); n != 1 {
		t.Errorf("b's local label lost: %d", n)
	}
	b.pull() // a's label clashes locally: skipped, not an error
}

func TestE2EResyncPushesThenReloads(t *testing.T) {
	w, a, b, taskID := twoDevices(t)
	ctx := context.Background()
	doomed, err := a.tasks.Create(ctx, a.session(), a.str(`SELECT id FROM projects WHERE workspace_id = ?`, a.session().WorkspaceID), service.CreateTaskInput{Title: "doomed"})
	if err != nil {
		t.Fatal(err)
	}
	a.push()
	b.pull()
	if err := a.tasks.Delete(ctx, a.session(), doomed.ID); err != nil {
		t.Fatal(err)
	}
	a.push()
	if err := w.sync.Purge(ctx, time.Now().AddDate(0, 0, 40)); err != nil {
		t.Fatal(err)
	}
	b.retitle(taskID, "b offline edit")
	b.pull() // the cursor is behind the purge: push, then reload from zero
	if got := w.str(`SELECT title FROM tasks WHERE id = $1`, taskID); got != "b offline edit" {
		t.Errorf("the outbox was not pushed before the reload: server has %q", got)
	}
	if n := b.count(`SELECT count(*) FROM tasks WHERE id = ?`, doomed.ID); n != 0 {
		t.Errorf("purged task still on b")
	}
	if got := b.title(taskID); got != "b offline edit" {
		t.Errorf("b title after reload = %q", got)
	}
}

func TestE2EAccessEpochDropsHiddenRows(t *testing.T) {
	w := newWorld(t)
	ada, bob := w.newDevice(), w.newDevice()
	ada.signUp("ada@example.com")
	bob.signUp("bob@example.com")

	token := ada.tokens[ada.session().UserID]
	body, _ := json.Marshal(map[string]string{"name": "Team"})
	req, _ := http.NewRequest("POST", w.srv.URL+"/v1/workspaces", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 201 {
		t.Fatalf("create workspace: %v %v", resp, err)
	}
	var ws struct{ ID string }
	_ = json.NewDecoder(resp.Body).Decode(&ws)
	resp.Body.Close()

	memberRole := w.str(`SELECT id FROM roles WHERE workspace_id = $1 AND system_key = 'member'`, ws.ID)
	adminRole := w.str(`SELECT id FROM roles WHERE workspace_id = $1 AND system_key = 'admin'`, ws.ID)
	adaMember := w.str(`SELECT id FROM memberships WHERE workspace_id = $1`, ws.ID)
	now := "2026-01-01T00:00:00Z"
	w.exec(`INSERT INTO memberships (id, workspace_id, user_id, role_id, joined_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`,
		model.NewID(), ws.ID, bob.session().UserID, memberRole, now)
	pid, openPlan, secretPlan := model.NewID(), model.NewID(), model.NewID()
	openTask, secretTask := model.NewID(), model.NewID()
	w.exec(`INSERT INTO projects (id, workspace_id, name, created_at, updated_at) VALUES ($1, $2, 'p', $3, $3)`, pid, ws.ID, now)
	for _, p := range [][2]string{{openPlan, openTask}, {secretPlan, secretTask}} {
		status := model.NewID()
		w.exec(`INSERT INTO plans (id, workspace_id, project_id, name, created_at, updated_at) VALUES ($1, $2, $3, $1, $4, $4)`, p[0], ws.ID, pid, now)
		w.exec(`INSERT INTO statuses (id, workspace_id, plan_id, title, color, category, position, updated_at) VALUES ($1, $2, $3, 's', 'c', 'todo', 'a', $4)`, status, ws.ID, p[0], now)
		w.exec(`INSERT INTO tasks (id, workspace_id, project_id, plan_id, status_id, created_by, title, position, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, 't', 'a', $7, $7)`,
			p[1], ws.ID, pid, p[0], status, adaMember, now)
	}

	bob.pull()
	if bob.count(`SELECT count(*) FROM tasks WHERE workspace_id = ?`, ws.ID) != 2 {
		t.Fatalf("member did not get both tasks of the team workspace")
	}
	w.exec(`UPDATE plans SET restricted = 1 WHERE id = $1`, secretPlan)
	w.exec(`INSERT INTO plan_access (id, workspace_id, plan_id, role_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`,
		model.NewID(), ws.ID, secretPlan, adminRole, now)
	bob.pull()
	if bob.count(`SELECT count(*) FROM tasks WHERE id = ?`, secretTask) != 0 || bob.count(`SELECT count(*) FROM tasks WHERE id = ?`, openTask) != 1 {
		t.Errorf("member cache after the epoch change: secret %d open %d, want 0 and 1",
			bob.count(`SELECT count(*) FROM tasks WHERE id = ?`, secretTask), bob.count(`SELECT count(*) FROM tasks WHERE id = ?`, openTask))
	}
	if bob.count(`SELECT count(*) FROM plans WHERE id = ?`, secretPlan) != 0 {
		t.Errorf("the hidden plan stays on the member's device")
	}
	// Losing the membership drops the whole workspace.
	w.exec(`UPDATE memberships SET left_at = $1 WHERE workspace_id = $2 AND user_id = $3`, now, ws.ID, bob.session().UserID)
	bob.pull()
	if bob.count(`SELECT count(*) FROM workspaces WHERE id = ?`, ws.ID) != 0 {
		t.Errorf("workspace cache stays after the member left")
	}
}

func TestE2ERevokedTokenLogsOutAndKeepsData(t *testing.T) {
	w, a, _, taskID := twoDevices(t)
	w.exec(`UPDATE device_tokens SET revoked_at = now()`)
	if stopped := a.engine.Tick(context.Background(), true); !stopped {
		t.Fatal("engine kept going with a revoked token")
	}
	if _, err := a.tokens.Get(a.session().UserID); !errors.Is(err, model.ErrNoCredential) {
		t.Errorf("token still in the keychain: %v", err)
	}
	if got := a.engine.State(context.Background()); got != "logged_out" {
		t.Errorf("state = %q, want logged_out", got)
	}
	if a.title(taskID) != "first title" {
		t.Errorf("personal data lost on logout")
	}
}

func TestE2EReplaceWithDataWritesABackup(t *testing.T) {
	w, _, _, taskID := twoDevices(t)
	ctx := context.Background()
	dev := w.newDevice()
	dev.seed("Local only", "mine")
	res := dev.login("ada@example.com")
	if !res.NeedsResolve {
		t.Fatalf("a device with data logged in without asking: %+v", res)
	}
	if st, _ := dev.accounts.Status(ctx); !st.NeedsResolve || st.LoggedIn {
		t.Errorf("status while pending = %+v", st)
	}
	if dev.engine.Token() != "" {
		t.Error("sync started before the user chose")
	}
	if _, err := dev.accounts.Resolve(ctx, "nonsense"); !errors.Is(err, service.ErrInvalidInput) {
		t.Errorf("bad mode: %v", err)
	}
	res, err := dev.accounts.Resolve(ctx, "replace")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(res.BackupPath)
	if err != nil {
		t.Fatalf("backup %q: %v", res.BackupPath, err)
	}
	defer zr.Close()
	var hasData bool
	for _, f := range zr.File {
		hasData = hasData || f.Name == "data.json"
	}
	if !hasData {
		t.Error("backup holds no data.json")
	}
	if dev.title(taskID) != "first title" || dev.count(`SELECT count(*) FROM tasks WHERE title = 'mine' AND workspace_id = ?`, dev.session().WorkspaceID) != 0 {
		t.Errorf("replace did not switch to the account's data")
	}
	if dev.engine.Token() == "" {
		t.Error("sync not started after resolve")
	}
	if _, err := dev.accounts.Resolve(ctx, "merge"); !errors.Is(err, service.ErrNotFound) {
		t.Errorf("second resolve: %v, want not found", err)
	}
}

func TestE2EMergeKeepsBothAndQueuesTheLocalRows(t *testing.T) {
	w, _, _, taskID := twoDevices(t)
	dev := w.newDevice()
	dev.seed("Local only", "mine")
	if res := dev.login("ada@example.com"); !res.NeedsResolve {
		t.Fatal("expected to be asked")
	}
	if res, err := dev.accounts.Resolve(context.Background(), "merge"); err != nil || res.BackupPath != "" {
		t.Fatalf("merge = %+v, %v", res, err)
	}
	if dev.title(taskID) != "first title" || dev.count(`SELECT count(*) FROM tasks WHERE title = 'mine' AND workspace_id = ?`, dev.session().WorkspaceID) != 1 {
		t.Errorf("merge lost a side")
	}
	if dev.count(`SELECT count(*) FROM sync_outbox`) == 0 {
		t.Error("imported rows were not queued")
	}
	dev.push()
	if dev.count(`SELECT count(*) FROM sync_rejected`) != 0 {
		t.Errorf("merged rows rejected: %s", dev.str(`SELECT group_concat(table_name || ':' || reason) FROM sync_rejected`))
	}
	if entries, _ := os.ReadDir(dev.backups); len(entries) != 0 {
		t.Errorf("merge left files behind: %v", entries)
	}
}

func TestE2ELogoutKeepsDataAndTheSameUserSkipsAdopt(t *testing.T) {
	w, a, _, taskID := twoDevices(t)
	ctx := context.Background()
	ws := a.session().WorkspaceID
	if err := a.accounts.Logout(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.tokens.Get(a.session().UserID); err == nil {
		t.Error("token kept after logout")
	}
	if st, _ := a.accounts.Status(ctx); st.LoggedIn || st.Email != "ada@example.com" {
		t.Errorf("status after logout = %+v", st)
	}
	if a.engine.State(ctx) != "logged_out" {
		t.Errorf("state = %q", a.engine.State(ctx))
	}
	a.retitle(taskID, "edited while logged out")
	if a.count(`SELECT count(*) FROM sync_outbox`) == 0 {
		t.Fatal("offline edit not queued")
	}
	if res := a.login("ada@example.com"); res.NeedsResolve || res.BackupPath != "" {
		t.Fatalf("same user login = %+v, want no questions", res)
	}
	if a.session().WorkspaceID != ws || a.count(`SELECT count(*) FROM sync_outbox`) == 0 {
		t.Error("login of the same user touched the identity or the outbox")
	}
	a.push()
	if got := w.str(`SELECT title FROM tasks WHERE id = $1`, taskID); got != "edited while logged out" {
		t.Errorf("server has %q", got)
	}

	// Another account on a device that has data must ask.
	if err := a.accounts.Logout(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := a.accounts.Register(ctx, "bob@example.com", password, "Bob"); err != nil {
		t.Fatalf("register as another user: %v", err)
	}
	if a.session().UserID == "" || a.str(`SELECT user_id FROM local_account`) != a.session().UserID {
		t.Errorf("identity not switched to the new account")
	}
}

func TestE2EServerErrorsPassThrough(t *testing.T) {
	w := newWorld(t)
	d := w.newDevice()
	_, err := d.accounts.Login(context.Background(), "nobody@example.com", "wrong password here")
	var api *sc.APIError
	if !errors.As(err, &api) || api.Status != 401 || api.Code != "invalid_credentials" {
		t.Errorf("login error = %v, want a 401 invalid_credentials", err)
	}
	w.srv.Close()
	if _, err := d.accounts.Login(context.Background(), "x@example.com", password); !errors.Is(err, service.ErrServerUnavailable) {
		t.Errorf("closed server: %v, want ErrServerUnavailable", err)
	}
}

func TestE2EFailedMergeKeepsTheArchive(t *testing.T) {
	w, _, _, _ := twoDevices(t)
	dev := w.newDevice()
	dev.seed("Local only", "mine")
	dev.accounts.WithImporter(func(context.Context, model.Session, io.Reader) (service.ImportResult, error) {
		return service.ImportResult{}, errors.New("boom")
	})
	if res := dev.login("ada@example.com"); !res.NeedsResolve {
		t.Fatal("expected to be asked")
	}
	_, err := dev.accounts.Resolve(context.Background(), "merge")
	var mf *service.MergeFailedError
	if !errors.As(err, &mf) {
		t.Fatalf("err = %v, want MergeFailedError", err)
	}
	zr, zerr := zip.OpenReader(mf.BackupPath)
	if zerr != nil {
		t.Fatalf("backup %q: %v", mf.BackupPath, zerr)
	}
	zr.Close()
	entries, _ := os.ReadDir(dev.backups)
	if len(entries) != 1 {
		t.Errorf("backups dir holds %d files, want only the kept archive", len(entries))
	}
}

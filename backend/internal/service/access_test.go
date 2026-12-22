package service

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
)

func TestSetAccessExcludesSelf(t *testing.T) { eachBackend(t, testSetAccessExcludesSelf) }

func testSetAccessExcludesSelf(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	team := e.team(t, owner, "Core")
	other := e.team(t, owner, "Other")
	lead := e.customRole(t, "lead", model.PermProjectManage, model.PermPlanManage)
	member := e.addToTeam(t, owner, team.ID, e.member(t, lead))
	bypass := e.member(t, e.customRole(t, "bypasser", model.PermProjectManage, model.PermAccessBypass))
	project, err := e.projects.Create(ctx, owner, CreateProjectInput{Name: "P"})
	if err != nil {
		t.Fatal(err)
	}
	other2 := e.customRole(t, "other", model.PermProjectManage)

	tests := []struct {
		name string
		who  model.Session
		in   model.AccessList
		want error
	}{
		{"own role listed", member, model.AccessList{Restricted: true, RoleIDs: []string{lead}}, nil},
		{"own team listed", member, model.AccessList{Restricted: true, TeamIDs: []string{team.ID}}, nil},
		{"neither listed", member, model.AccessList{Restricted: true, RoleIDs: []string{other2}, TeamIDs: []string{other.ID}}, ErrAccessListExcludesSelf},
		{"empty list", member, model.AccessList{Restricted: true}, ErrAccessListExcludesSelf},
		{"bypass may exclude self", bypass, model.AccessList{Restricted: true, RoleIDs: []string{other2}}, nil},
		{"owner may exclude self", owner, model.AccessList{Restricted: true}, nil},
		{"unrestricted ignores the list", member, model.AccessList{RoleIDs: []string{other2}}, nil},
		{"unknown role", owner, model.AccessList{Restricted: true, RoleIDs: []string{model.NewID()}}, ErrInvalidInput},
		{"unknown team", owner, model.AccessList{Restricted: true, TeamIDs: []string{model.NewID()}}, ErrInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Owner resets so every case starts from the same state.
			if _, err := e.access.SetProject(ctx, owner, project.ID, model.AccessList{Restricted: true, RoleIDs: []string{lead}}); err != nil {
				t.Fatal(err)
			}
			_, err := e.access.SetProject(ctx, tt.who, project.ID, tt.in)
			if !errors.Is(err, tt.want) {
				t.Errorf("SetProject() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSetAccessRulesPerKind(t *testing.T) { eachBackend(t, testSetAccessRulesPerKind) }

func testSetAccessRulesPerKind(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	viewer := e.member(t, e.roles[model.RoleViewer])
	project, _ := e.projects.Create(ctx, owner, CreateProjectInput{Name: "P"})
	plan, _ := e.projects.CreatePlan(ctx, owner, project.ID, CreatePlanInput{Name: "B"})

	if _, err := e.access.SetProject(ctx, viewer, project.ID, model.AccessList{}); !errors.Is(err, ErrForbidden) {
		t.Errorf("viewer SetProject() error = %v, want ErrForbidden", err)
	}
	if _, err := e.access.SetPlan(ctx, viewer, project.ID, plan.ID, model.AccessList{}); !errors.Is(err, ErrForbidden) {
		t.Errorf("viewer SetPlan() error = %v, want ErrForbidden", err)
	}
	// project.manage alone does not edit plan lists, plan.manage alone not project lists.
	onlyProject := e.member(t, e.customRole(t, "pm", model.PermProjectManage))
	onlyPlan := e.member(t, e.customRole(t, "plm", model.PermPlanManage))
	if _, err := e.access.SetPlan(ctx, onlyProject, project.ID, plan.ID, model.AccessList{}); !errors.Is(err, ErrForbidden) {
		t.Errorf("project.manage SetPlan() error = %v, want ErrForbidden", err)
	}
	if _, err := e.access.SetProject(ctx, onlyPlan, project.ID, model.AccessList{}); !errors.Is(err, ErrForbidden) {
		t.Errorf("plan.manage SetProject() error = %v, want ErrForbidden", err)
	}
	if _, err := e.access.SetProject(ctx, owner, "missing", model.AccessList{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetProject(missing) error = %v, want ErrNotFound", err)
	}
	if _, err := e.access.SetPlan(ctx, owner, project.ID, "missing", model.AccessList{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetPlan(missing) error = %v, want ErrNotFound", err)
	}
}

func TestAccessPersonalWorkspaceRejected(t *testing.T) {
	ctx := context.Background()
	db, session := newTestDB(t)
	projectRepo := repository.NewProjectRepository()
	accessRepo := repository.NewAccessRepository()
	projects := NewProjectService(db, projectRepo, repository.NewSettingsRepository()).WithAccess(accessRepo)
	access := NewAccessService(db, accessRepo, projectRepo)
	p, err := projects.Create(ctx, session, CreateProjectInput{Name: "P"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range []model.AccessList{{}, {Restricted: true}} {
		if _, err := access.SetProject(ctx, session, p.ID, l); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("SetProject(%+v) error = %v, want ErrInvalidInput", l, err)
		}
	}
	if _, err := projects.Create(ctx, session, CreateProjectInput{Name: "Q", Access: &model.AccessList{Restricted: true}}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("Create() restricted error = %v, want ErrInvalidInput", err)
	}
}

func TestSetAccessReconciles(t *testing.T) { eachBackend(t, testSetAccessReconciles) }

func testSetAccessReconciles(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	roleA, roleB := e.customRole(t, "a"), e.customRole(t, "b")
	team := e.team(t, owner, "Core")
	project, _ := e.projects.Create(ctx, owner, CreateProjectInput{Name: "P"})

	count := func(where string) int {
		var n int
		if err := e.db.QueryRow(e.repos.rebind(`SELECT COUNT(*) FROM project_access WHERE project_id = ? `+where), project.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	set := func(l model.AccessList) model.AccessList {
		t.Helper()
		got, err := e.access.SetProject(ctx, owner, project.ID, l)
		if err != nil {
			t.Fatalf("SetProject() error = %v", err)
		}
		return got
	}

	got := set(model.AccessList{Restricted: true, RoleIDs: []string{roleA, roleB, roleA}, TeamIDs: []string{team.ID}})
	if !got.Restricted || len(got.RoleIDs) != 2 || len(got.TeamIDs) != 1 || count("") != 3 {
		t.Fatalf("after first set: %+v, rows %d", got, count(""))
	}

	// Drop roleB: its row is closed, not deleted.
	got = set(model.AccessList{Restricted: true, RoleIDs: []string{roleA}, TeamIDs: []string{team.ID}})
	if !slices.Equal(got.RoleIDs, []string{roleA}) || count("") != 3 || count("AND removed_at IS NULL") != 2 {
		t.Fatalf("after removing roleB: %+v, rows %d live %d", got, count(""), count("AND removed_at IS NULL"))
	}

	// Re-add roleB: the old row is reopened, no duplicate.
	got = set(model.AccessList{Restricted: true, RoleIDs: []string{roleA, roleB}, TeamIDs: []string{team.ID}})
	if len(got.RoleIDs) != 2 || count("") != 3 || count("AND removed_at IS NULL") != 3 {
		t.Fatalf("after re-adding roleB: %+v, rows %d live %d", got, count(""), count("AND removed_at IS NULL"))
	}

	// Unrestricted clears the list but keeps the rows for sync.
	got = set(model.AccessList{})
	if got.Restricted || len(got.RoleIDs) != 0 || len(got.TeamIDs) != 0 || count("AND removed_at IS NULL") != 0 || count("") != 3 {
		t.Fatalf("after unrestricting: %+v, rows %d", got, count(""))
	}
	read, err := e.access.Project(ctx, owner, project.ID)
	if err != nil || read.Restricted || len(read.RoleIDs) != 0 {
		t.Errorf("Project() = %+v, %v", read, err)
	}
}

func TestPlanAccessReconciles(t *testing.T) { eachBackend(t, testPlanAccessReconciles) }

func testPlanAccessReconciles(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	role := e.customRole(t, "a")
	project, _ := e.projects.Create(ctx, owner, CreateProjectInput{Name: "P"})
	plan, _ := e.projects.CreatePlan(ctx, owner, project.ID, CreatePlanInput{Name: "B"})
	if _, err := e.access.SetPlan(ctx, owner, project.ID, plan.ID, model.AccessList{Restricted: true, RoleIDs: []string{role}}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.access.SetPlan(ctx, owner, project.ID, plan.ID, model.AccessList{Restricted: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.access.SetPlan(ctx, owner, project.ID, plan.ID, model.AccessList{Restricted: true, RoleIDs: []string{role}}); err != nil {
		t.Fatal(err)
	}
	var rows, live int
	e.db.QueryRow(e.repos.rebind(`SELECT COUNT(*), COUNT(*) FILTER (WHERE removed_at IS NULL) FROM plan_access WHERE plan_id = ?`), plan.ID).Scan(&rows, &live)
	if rows != 1 || live != 1 {
		t.Errorf("plan_access rows = %d, live = %d; want 1 and 1", rows, live)
	}
	got, err := e.projects.GetPlan(ctx, owner, project.ID, plan.ID)
	if err != nil || !got.Restricted {
		t.Errorf("GetPlan() = %+v, %v; want restricted", got, err)
	}
}

func TestCreateWithAccess(t *testing.T) { eachBackend(t, testCreateWithAccess) }

func testCreateWithAccess(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	creator := e.member(t, e.customRole(t, "creator", model.PermProjectManage, model.PermPlanManage))
	role := e.customRole(t, "a")

	// A list that would hide the item from its creator is refused and nothing is stored.
	_, err := e.projects.Create(ctx, creator, CreateProjectInput{Name: "Hidden", Access: &model.AccessList{Restricted: true, RoleIDs: []string{role}}})
	if !errors.Is(err, ErrAccessListExcludesSelf) {
		t.Fatalf("Create() error = %v, want ErrAccessListExcludesSelf", err)
	}
	var n int
	e.db.QueryRow(e.repos.rebind(`SELECT COUNT(*) FROM projects WHERE name = 'Hidden'`)).Scan(&n)
	if n != 0 {
		t.Errorf("failed create left %d projects, want 0", n)
	}
	if _, err := e.projects.Create(ctx, owner, CreateProjectInput{Name: "Bad", Access: &model.AccessList{Restricted: true, RoleIDs: []string{"nope"}}}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("Create() with unknown role error = %v, want ErrInvalidInput", err)
	}

	p, err := e.projects.Create(ctx, creator, CreateProjectInput{Name: "Secret", Access: &model.AccessList{Restricted: true, RoleIDs: []string{creator.RoleID}}})
	if err != nil || !p.Restricted {
		t.Fatalf("Create() = %+v, %v; want a restricted project", p, err)
	}
	outsider := e.member(t, e.roles[model.RoleMember])
	if _, err := e.projects.Get(ctx, outsider, p.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("outsider Get() error = %v, want ErrNotFound", err)
	}
	if _, err := e.projects.Get(ctx, creator, p.ID); err != nil {
		t.Errorf("creator Get() error = %v", err)
	}

	plan, err := e.projects.CreatePlan(ctx, creator, p.ID, CreatePlanInput{Name: "B", Access: &model.AccessList{Restricted: true, RoleIDs: []string{creator.RoleID}}})
	if err != nil || !plan.Restricted {
		t.Fatalf("CreatePlan() = %+v, %v; want a restricted plan", plan, err)
	}
	if _, err := e.projects.CreatePlan(ctx, creator, p.ID, CreatePlanInput{Name: "C", Access: &model.AccessList{Restricted: true}}); !errors.Is(err, ErrAccessListExcludesSelf) {
		t.Errorf("CreatePlan() error = %v, want ErrAccessListExcludesSelf", err)
	}
}

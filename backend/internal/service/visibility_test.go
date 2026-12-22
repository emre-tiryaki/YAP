package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// visFixture is a restricted workspace layout: project "Zebra" with its
// default plan and a plan "Zebra B", a task in plan B with a subtask, a comment,
// a label and a relation to a task of an always-open project.
type visFixture struct {
	project   model.Project
	plan      model.Plan
	task      model.Task
	subtask   model.Task
	openTask  model.Task
	listed    model.AccessList
	viewers   map[string]model.Session
	ownerSess model.Session
}

func newVisFixture(t *testing.T, e accessEnv, restrictProject, restrictPlan bool) visFixture {
	t.Helper()
	ctx := context.Background()
	owner := e.member(t, e.roles[model.RoleOwner])
	qa := e.customRole(t, "qa")
	team := e.team(t, owner, "Core")
	lister := e.member(t, qa)
	viaTeam := e.addToTeam(t, owner, team.ID, e.member(t, e.roles[model.RoleMember]))

	f := visFixture{ownerSess: owner, listed: model.AccessList{Restricted: true, RoleIDs: []string{qa}, TeamIDs: []string{team.ID}}}
	f.viewers = map[string]model.Session{
		"owner":       owner,
		"bypass role": e.member(t, e.customRole(t, "bypasser", model.PermAccessBypass)),
		"listed role": lister,
		"listed team": viaTeam,
		"not listed":  e.member(t, e.roles[model.RoleMember]),
	}

	var err error
	if f.project, err = e.projects.Create(ctx, owner, CreateProjectInput{Name: "Zebra", UserID: owner.UserID}); err != nil {
		t.Fatal(err)
	}
	if f.plan, err = e.projects.CreatePlan(ctx, owner, f.project.ID, CreatePlanInput{Name: "Zebra B", UserID: owner.UserID}); err != nil {
		t.Fatal(err)
	}
	if f.task, err = e.tasks.Create(ctx, owner, f.project.ID, CreateTaskInput{Title: "Zebra task", PlanID: f.plan.ID}); err != nil {
		t.Fatal(err)
	}
	if f.subtask, err = e.tasks.CreateSubtask(ctx, owner, f.task.ID, "Zebra sub"); err != nil {
		t.Fatal(err)
	}
	if _, err = e.comments.Create(ctx, e.member(t, e.roles[model.RoleAdmin]), f.task.ID, "hello"); err != nil {
		t.Fatal(err)
	}
	if _, err = e.labels.Create(ctx, owner, f.project.ID, CreateLabelInput{Name: "bug", Color: "red"}); err != nil {
		t.Fatal(err)
	}
	open, err := e.projects.Create(ctx, owner, CreateProjectInput{Name: "Open", UserID: owner.UserID})
	if err != nil {
		t.Fatal(err)
	}
	if f.openTask, err = e.tasks.Create(ctx, owner, open.ID, CreateTaskInput{Title: "Open task"}); err != nil {
		t.Fatal(err)
	}
	if err = e.tasks.AddRelation(ctx, owner, f.openTask.ID, f.task.ID, model.RelationRelates); err != nil {
		t.Fatal(err)
	}
	// Every viewer gets the task assigned so it shows up in their upcoming list.
	for name, s := range f.viewers {
		if s.MembershipID == owner.MembershipID {
			continue
		}
		if _, err := e.db.Exec(e.repos.rebind(`INSERT INTO task_assignees (workspace_id, task_id, membership_id, assigned_at, updated_at) VALUES (?, ?, ?, ?, ?)`),
			e.workspaceID, f.task.ID, s.MembershipID, nowUTC(), nowUTC()); err != nil {
			t.Fatalf("assign %s: %v", name, err)
		}
	}
	if restrictProject {
		if _, err := e.access.SetProject(ctx, owner, f.project.ID, f.listed); err != nil {
			t.Fatal(err)
		}
	}
	if restrictPlan {
		if _, err := e.access.SetPlan(ctx, owner, f.project.ID, f.plan.ID, f.listed); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestVisibilityMatrix(t *testing.T) { eachBackend(t, testVisibilityMatrix) }

func testVisibilityMatrix(t *testing.T, rp testRepos) {
	ctx := context.Background()
	scenarios := []struct {
		name                          string
		restrictProject, restrictPlan bool
	}{
		{"restricted project", true, false},
		{"restricted plan", false, true},
		{"restricted project and plan", true, true},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			e := newAccessEnv(t, rp)
			f := newVisFixture(t, e, sc.restrictProject, sc.restrictPlan)
			// Project-level reads depend on the project only; everything below
			// the plan depends on the plan and its project.
			// reads return (found, err); a missing item is ErrNotFound or absent from a list.
			reads := []struct {
				name         string
				projectLevel bool
				run          func(s model.Session) (bool, error)
			}{
				{"project list", true, func(s model.Session) (bool, error) {
					ps, err := e.projects.List(ctx, s)
					return slices.ContainsFunc(ps, func(p model.Project) bool { return p.ID == f.project.ID }), err
				}},
				{"project get", true, func(s model.Session) (bool, error) {
					_, err := e.projects.Get(ctx, s, f.project.ID)
					return err == nil, err
				}},
				{"labels", true, func(s model.Session) (bool, error) {
					l, err := e.labels.List(ctx, s, f.project.ID)
					return len(l) == 1, err
				}},
				{"plan list", false, func(s model.Session) (bool, error) {
					ps, err := e.projects.Plans(ctx, s, f.project.ID)
					return slices.ContainsFunc(ps, func(p model.Plan) bool { return p.ID == f.plan.ID }), err
				}},
				{"plan get", false, func(s model.Session) (bool, error) {
					_, err := e.projects.GetPlan(ctx, s, f.project.ID, f.plan.ID)
					return err == nil, err
				}},
				{"statuses", false, func(s model.Session) (bool, error) {
					st, err := e.projects.Statuses(ctx, s, f.project.ID, f.plan.ID)
					return len(st) > 0, err
				}},
				{"tasks by plan", false, func(s model.Session) (bool, error) {
					ts, err := e.tasks.ListByPlan(ctx, s, f.project.ID, f.plan.ID)
					return len(ts) > 0, err
				}},
				{"upcoming", false, func(s model.Session) (bool, error) {
					ts, err := e.tasks.Upcoming(ctx, s)
					return slices.ContainsFunc(ts, func(x model.Task) bool { return x.ID == f.task.ID }), err
				}},
				{"subtasks", false, func(s model.Session) (bool, error) {
					ts, err := e.tasks.Subtasks(ctx, s, f.task.ID)
					return len(ts) == 1, err
				}},
				{"comments", false, func(s model.Session) (bool, error) {
					cs, err := e.comments.List(ctx, s, f.task.ID)
					return len(cs) == 1, err
				}},
				{"recent comments", false, func(s model.Session) (bool, error) {
					cs, err := e.comments.Recent(ctx, s, time.Now().Add(-time.Hour))
					return len(cs) > 0, err
				}},
				{"activity", false, func(s model.Session) (bool, error) {
					ev, err := e.tasks.Activity(ctx, s, f.task.ID)
					return len(ev) > 0, err
				}},
				{"relations", false, func(s model.Session) (bool, error) {
					rs, err := e.tasks.Relations(ctx, s, f.openTask.ID)
					return len(rs) == 1, err
				}},
				{"search task", false, func(s model.Session) (bool, error) {
					r, err := e.search.Search(ctx, s, "zebra")
					return slices.ContainsFunc(r.Tasks, func(x model.SearchTask) bool { return x.ID == f.task.ID }), err
				}},
				{"search plan", false, func(s model.Session) (bool, error) {
					r, err := e.search.Search(ctx, s, "zebra b")
					return slices.ContainsFunc(r.Plans, func(x model.SearchPlan) bool { return x.ID == f.plan.ID }), err
				}},
				{"search project", true, func(s model.Session) (bool, error) {
					r, err := e.search.Search(ctx, s, "zebra")
					return slices.ContainsFunc(r.Projects, func(x model.SearchProject) bool { return x.ID == f.project.ID }), err
				}},
				{"search by key", false, func(s model.Session) (bool, error) {
					r, err := e.search.Search(ctx, s, fmt.Sprintf("%s-%d", f.project.Identifier, f.task.Number))
					return slices.ContainsFunc(r.Tasks, func(x model.SearchTask) bool { return x.ID == f.task.ID }), err
				}},
			}
			for viewer, s := range f.viewers {
				ownerLike := slices.Contains([]string{"owner", "bypass role", "listed role", "listed team"}, viewer)
				for _, r := range reads {
					hidden := !ownerLike && (sc.restrictProject || (sc.restrictPlan && !r.projectLevel))
					t.Run(viewer+"/"+r.name, func(t *testing.T) {
						found, err := r.run(s)
						if hidden {
							// A list hides the item; a direct lookup says not found.
							if err != nil && !errors.Is(err, ErrNotFound) {
								t.Fatalf("error = %v, want nil or ErrNotFound", err)
							}
							if found {
								t.Errorf("hidden item was visible")
							}
							return
						}
						if err != nil || !found {
							t.Errorf("visible item: found = %v, error = %v", found, err)
						}
					})
				}
			}
		})
	}
}

// TestInvisibleTargetWritesAreNotFound checks that a write on something the
// member cannot see says not found, never forbidden.
func TestInvisibleTargetWritesAreNotFound(t *testing.T) {
	eachBackend(t, testInvisibleTargetWritesAreNotFound)
}

func testInvisibleTargetWritesAreNotFound(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	f := newVisFixture(t, e, true, false)
	s := f.viewers["not listed"]
	// The not-listed member holds the member role: task, comment, label and plan rights.
	title := "x"
	name := "renamed"
	writes := map[string]func() error{
		"update task": func() error { _, err := e.tasks.Update(ctx, s, f.task.ID, UpdateTaskInput{Title: &title}); return err },
		"move task":   func() error { return e.tasks.Move(ctx, s, f.task.ID, MoveTaskInput{StatusID: "x"}) },
		"delete task": func() error { return e.tasks.Delete(ctx, s, f.task.ID) },
		"set done":    func() error { _, err := e.tasks.SetDone(ctx, s, f.task.ID, true); return err },
		"subtask":     func() error { _, err := e.tasks.CreateSubtask(ctx, s, f.task.ID, "s"); return err },
		"create task": func() error { _, err := e.tasks.Create(ctx, s, f.project.ID, CreateTaskInput{Title: "t"}); return err },
		"comment":     func() error { _, err := e.comments.Create(ctx, s, f.task.ID, "hi"); return err },
		"add label": func() error {
			_, err := e.labels.Create(ctx, s, f.project.ID, CreateLabelInput{Name: "n", Color: "red"})
			return err
		},
		"update project": func() error {
			_, err := e.projects.Update(ctx, s, f.project.ID, UpdateProjectInput{Name: &name})
			return err
		},
		"create plan": func() error {
			_, err := e.projects.CreatePlan(ctx, s, f.project.ID, CreatePlanInput{Name: "p"})
			return err
		},
		"create status": func() error {
			_, err := e.projects.CreateStatus(ctx, s, f.project.ID, f.plan.ID, CreateStatusInput{Title: "s", Color: "#000000", Category: model.StatusToDo})
			return err
		},
		"add relation": func() error {
			return e.tasks.AddRelation(ctx, s, f.openTask.ID, f.task.ID, model.RelationRelates)
		},
		"read project access": func() error { _, err := e.access.Project(ctx, s, f.project.ID); return err },
	}
	for name, run := range writes {
		t.Run(name, func(t *testing.T) {
			if err := run(); !errors.Is(err, ErrNotFound) {
				t.Errorf("error = %v, want ErrNotFound", err)
			}
		})
	}
}

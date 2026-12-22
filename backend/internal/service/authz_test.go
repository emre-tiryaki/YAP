package service

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
	"github.com/emre-tiryaki/YAP/backend/internal/storage"
)

func TestRequire(t *testing.T) {
	tests := []struct {
		name string
		s    model.Session
		want error
	}{
		{"owner without stored list", model.Session{RoleKey: model.RoleOwner}, nil},
		{"has permission", model.Session{Permissions: []string{model.PermTaskEdit}}, nil},
		{"lacks permission", model.Session{Permissions: []string{model.PermTaskCreate}}, ErrForbidden},
		{"custom role named owner is not owner", model.Session{RoleKey: ""}, ErrForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := require(tt.s, model.PermTaskEdit); !errors.Is(err, tt.want) {
				t.Errorf("require() = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSessionCarriesRole(t *testing.T) { eachBackend(t, testSessionCarriesRole) }

func testSessionCarriesRole(t *testing.T, rp testRepos) {
	e := newTeamEnv(t, rp)
	bypass := e.customRole(t, "bypasser", model.PermAccessBypass)
	tests := []struct {
		name       string
		roleID     string
		wantKey    string
		wantBypass bool
	}{
		{"owner", e.roles[model.RoleOwner], model.RoleOwner, true},
		{"admin has access.bypass", e.roles[model.RoleAdmin], model.RoleAdmin, true},
		{"member", e.roles[model.RoleMember], model.RoleMember, false},
		{"viewer", e.roles[model.RoleViewer], model.RoleViewer, false},
		{"custom with bypass", bypass, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := e.member(t, tt.roleID)
			if s.RoleID != tt.roleID || s.RoleKey != tt.wantKey || s.Bypass != tt.wantBypass {
				t.Errorf("session role = (%q, %q, bypass %v), want (%q, %q, bypass %v)",
					s.RoleID, s.RoleKey, s.Bypass, tt.roleID, tt.wantKey, tt.wantBypass)
			}
		})
	}
}

// TestWritePermissionMatrix calls every guarded write method with every kind
// of role. The checks run before any lookup, so ids can be bogus: a call that
// passes the check fails later with some other error, never ErrForbidden.
func TestWritePermissionMatrix(t *testing.T) { eachBackend(t, testWritePermissionMatrix) }

func testWritePermissionMatrix(t *testing.T, rp testRepos) {
	e := newTeamEnv(t, rp)
	ctx := context.Background()
	projects := NewProjectService(e.db, rp.project, rp.settings)
	tasks := NewTaskService(e.db, rp.project, rp.task, rp.activity)
	comments := NewCommentService(e.db, rp.task, rp.comment)
	labels := NewLabelService(e.db, rp.project, rp.label)
	workspace := NewWorkspaceService(e.db, rp.workspace)
	roles := NewRoleService(e.db, e.roleRepo)
	store, err := storage.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	resources := NewResourceService(e.db, repository.NewResourceRepository(), repository.NewTaskRepository(), store)

	id := model.NewID()
	name := "x"
	done := true
	type action struct {
		name string
		perm string
		call func(s model.Session) error
	}
	actions := []action{
		{"project create", model.PermProjectManage, func(s model.Session) error {
			_, err := projects.Create(ctx, s, CreateProjectInput{Name: "p"})
			return err
		}},
		{"project update", model.PermProjectManage, func(s model.Session) error {
			_, err := projects.Update(ctx, s, id, UpdateProjectInput{Name: &name})
			return err
		}},
		{"project delete", model.PermProjectDelete, func(s model.Session) error { return projects.Delete(ctx, s, id) }},
		{"plan create", model.PermPlanManage, func(s model.Session) error {
			_, err := projects.CreatePlan(ctx, s, id, CreatePlanInput{Name: "p"})
			return err
		}},
		{"plan update", model.PermPlanManage, func(s model.Session) error {
			_, err := projects.UpdatePlan(ctx, s, id, id, UpdatePlanInput{Name: &name})
			return err
		}},
		{"plan delete", model.PermPlanDelete, func(s model.Session) error { return projects.DeletePlan(ctx, s, id, id) }},
		{"status create", model.PermPlanManage, func(s model.Session) error {
			_, err := projects.CreateStatus(ctx, s, id, id, CreateStatusInput{Title: "s"})
			return err
		}},
		{"status update", model.PermPlanManage, func(s model.Session) error {
			_, err := projects.UpdateStatus(ctx, s, id, id, id, UpdateStatusInput{Title: &name})
			return err
		}},
		{"status move", model.PermPlanManage, func(s model.Session) error { return projects.MoveStatus(ctx, s, id, id, id, 0) }},
		{"status delete", model.PermPlanManage, func(s model.Session) error { return projects.DeleteStatus(ctx, s, id, id, id) }},
		{"task create", model.PermTaskCreate, func(s model.Session) error {
			_, err := tasks.Create(ctx, s, id, CreateTaskInput{Title: "t"})
			return err
		}},
		{"subtask create", model.PermTaskCreate, func(s model.Session) error {
			_, err := tasks.CreateSubtask(ctx, s, id, "t")
			return err
		}},
		{"task update (labels, dates)", model.PermTaskEdit, func(s model.Session) error {
			_, err := tasks.Update(ctx, s, id, UpdateTaskInput{Title: &name})
			return err
		}},
		{"task move", model.PermTaskEdit, func(s model.Session) error { return tasks.Move(ctx, s, id, MoveTaskInput{StatusID: id}) }},
		{"task set done", model.PermTaskEdit, func(s model.Session) error {
			_, err := tasks.SetDone(ctx, s, id, done)
			return err
		}},
		{"relation add", model.PermTaskEdit, func(s model.Session) error {
			return tasks.AddRelation(ctx, s, id, model.NewID(), model.RelationBlocks)
		}},
		{"relation remove", model.PermTaskEdit, func(s model.Session) error { return tasks.RemoveRelation(ctx, s, id, model.NewID()) }},
		{"task delete", model.PermTaskDelete, func(s model.Session) error { return tasks.Delete(ctx, s, id) }},
		{"comment create", model.PermCommentCreate, func(s model.Session) error {
			_, err := comments.Create(ctx, s, id, "hi")
			return err
		}},
		{"comment update", model.PermCommentCreate, func(s model.Session) error {
			_, err := comments.Update(ctx, s, id, "hi")
			return err
		}},
		{"comment delete", model.PermCommentCreate, func(s model.Session) error { return comments.Delete(ctx, s, id) }},
		{"label create", model.PermLabelManage, func(s model.Session) error {
			_, err := labels.Create(ctx, s, id, CreateLabelInput{Name: "l", Color: "#000000"})
			return err
		}},
		{"label update", model.PermLabelManage, func(s model.Session) error {
			_, err := labels.Update(ctx, s, id, UpdateLabelInput{Name: &name})
			return err
		}},
		{"label delete", model.PermLabelManage, func(s model.Session) error { return labels.Delete(ctx, s, id) }},
		{"workspace update", model.PermWorkspaceManage, func(s model.Session) error {
			_, err := workspace.Update(ctx, s, UpdateProfileInput{WorkspaceName: &name})
			return err
		}},
		{"role create", model.PermRoleManage, func(s model.Session) error {
			_, err := roles.Create(ctx, s, CreateRoleInput{Name: "r-" + model.NewID()})
			return err
		}},
		{"role update", model.PermRoleManage, func(s model.Session) error {
			_, err := roles.Update(ctx, s, id, UpdateRoleInput{Name: &name})
			return err
		}},
		{"role delete", model.PermRoleManage, func(s model.Session) error { return roles.Delete(ctx, s, id) }},
	}
	if !rp.pg { // the server has no resources
		actions = append(actions,
			action{"resource link", model.PermTaskEdit, func(s model.Session) error { return resources.Link(ctx, s, id, id) }},
			action{"resource unlink", model.PermTaskEdit, func(s model.Session) error { return resources.Unlink(ctx, s, id, id) }},
		)
	}

	seed := func(key string) []string {
		for _, r := range model.SeedRoles {
			if r.Key == key {
				return r.Permissions
			}
		}
		return nil
	}
	for _, a := range actions {
		roleSets := []struct {
			name    string
			roleID  string
			allowed bool
		}{
			{"owner", e.roles[model.RoleOwner], true},
			{"admin", e.roles[model.RoleAdmin], slices.Contains(seed(model.RoleAdmin), a.perm)},
			{"member", e.roles[model.RoleMember], slices.Contains(seed(model.RoleMember), a.perm)},
			{"viewer", e.roles[model.RoleViewer], false},
			{"custom only this permission", e.customRole(t, "only-"+a.name, a.perm), true},
			{"custom empty", e.customRole(t, "empty-"+a.name), false},
		}
		for _, rs := range roleSets {
			t.Run(a.name+"/"+rs.name, func(t *testing.T) {
				err := a.call(e.member(t, rs.roleID))
				if forbidden := errors.Is(err, ErrForbidden); forbidden == rs.allowed {
					t.Errorf("error = %v, allowed = %v", err, rs.allowed)
				}
			})
		}
	}
}

func TestMembersCanRenameThemselves(t *testing.T) { eachBackend(t, testMembersCanRenameThemselves) }

func testMembersCanRenameThemselves(t *testing.T, rp testRepos) {
	e := newTeamEnv(t, rp)
	svc := NewWorkspaceService(e.db, rp.workspace)
	name := "New Name"
	for key, roleID := range map[string]string{"viewer": e.roles[model.RoleViewer], "custom empty": e.customRole(t, "empty")} {
		t.Run(key, func(t *testing.T) {
			s := e.member(t, roleID)
			if _, err := svc.Update(context.Background(), s, UpdateProfileInput{DisplayName: &name}); err != nil {
				t.Errorf("display name update error = %v", err)
			}
			if _, err := svc.Update(context.Background(), s, UpdateProfileInput{DisplayName: &name, WorkspaceName: &name}); !errors.Is(err, ErrForbidden) {
				t.Errorf("workspace rename error = %v, want ErrForbidden", err)
			}
		})
	}
}

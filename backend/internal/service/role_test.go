package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

func newRoleEnv(t *testing.T, rp testRepos) (teamEnv, *RoleService, model.Session) {
	t.Helper()
	e := newTeamEnv(t, rp)
	return e, NewRoleService(e.db, e.roleRepo), e.member(t, e.roles[model.RoleOwner])
}

func TestRoleCreateValidation(t *testing.T) { eachBackend(t, testRoleCreateValidation) }

func testRoleCreateValidation(t *testing.T, rp testRepos) {
	_, svc, owner := newRoleEnv(t, rp)
	ctx := context.Background()
	tests := []struct {
		name    string
		in      CreateRoleInput
		want    error
		perms   []string
		newName string
	}{
		{"trimmed, sorted, deduplicated", CreateRoleInput{Name: "  QA  ", Permissions: []string{model.PermTaskEdit, model.PermLabelManage, model.PermTaskEdit}},
			nil, []string{model.PermLabelManage, model.PermTaskEdit}, "QA"},
		{"no permissions", CreateRoleInput{Name: "Empty"}, nil, []string{}, "Empty"},
		{"blank name", CreateRoleInput{Name: "   "}, ErrInvalidInput, nil, ""},
		{"name too long", CreateRoleInput{Name: strings.Repeat("ö", 51)}, ErrInvalidInput, nil, ""},
		{"50 runes ok", CreateRoleInput{Name: strings.Repeat("ö", 50)}, nil, []string{}, strings.Repeat("ö", 50)},
		{"unknown permission", CreateRoleInput{Name: "Bad", Permissions: []string{"task.fly"}}, ErrInvalidInput, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.Create(ctx, owner, tt.in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Create() error = %v, want %v", err, tt.want)
			}
			if err != nil {
				return
			}
			if got.Name != tt.newName || !slices.Equal(got.Permissions, tt.perms) || got.SystemKey != "" {
				t.Errorf("Create() = %+v, want name %q perms %v custom", got, tt.newName, tt.perms)
			}
		})
	}
}

func TestRoleNameUniqueAmongLiveRoles(t *testing.T) { eachBackend(t, testRoleNameUniqueAmongLiveRoles) }

func testRoleNameUniqueAmongLiveRoles(t *testing.T, rp testRepos) {
	_, svc, owner := newRoleEnv(t, rp)
	ctx := context.Background()

	r, err := svc.Create(ctx, owner, CreateRoleInput{Name: "QA"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, owner, CreateRoleInput{Name: "QA"}); !errors.Is(err, ErrRoleNameTaken) || !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate create error = %v, want ErrRoleNameTaken", err)
	}
	if _, err := svc.Create(ctx, owner, CreateRoleInput{Name: "Admin"}); !errors.Is(err, ErrRoleNameTaken) {
		t.Errorf("seed name create error = %v, want ErrRoleNameTaken", err)
	}
	other, err := svc.Create(ctx, owner, CreateRoleInput{Name: "Dev"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, owner, other.ID, UpdateRoleInput{Name: ptr("QA")}); !errors.Is(err, ErrRoleNameTaken) {
		t.Errorf("rename onto taken name error = %v, want ErrRoleNameTaken", err)
	}
	if _, err := svc.Update(ctx, owner, r.ID, UpdateRoleInput{Name: ptr("QA")}); err != nil {
		t.Errorf("rename to own name error = %v", err)
	}

	if err := svc.Delete(ctx, owner, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, owner, CreateRoleInput{Name: "QA"}); err != nil {
		t.Errorf("create with a deleted role's name error = %v", err)
	}
}

func TestRoleUpdate(t *testing.T) { eachBackend(t, testRoleUpdate) }

func testRoleUpdate(t *testing.T, rp testRepos) {
	e, svc, owner := newRoleEnv(t, rp)
	ctx := context.Background()
	r, err := svc.Create(ctx, owner, CreateRoleInput{Name: "QA", Permissions: []string{model.PermTaskEdit}})
	if err != nil {
		t.Fatal(err)
	}

	got, err := svc.Update(ctx, owner, r.ID, UpdateRoleInput{Permissions: []string{model.PermTaskCreate, model.PermCommentCreate}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "QA" || !slices.Equal(got.Permissions, []string{model.PermCommentCreate, model.PermTaskCreate}) {
		t.Errorf("Update() = %+v, want name kept and sorted permissions", got)
	}
	if got, _ = svc.Update(ctx, owner, r.ID, UpdateRoleInput{Permissions: []string{}}); len(got.Permissions) != 0 {
		t.Errorf("empty permissions = %v, want none", got.Permissions)
	}
	if _, err := svc.Update(ctx, owner, r.ID, UpdateRoleInput{Permissions: []string{"nope"}}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("unknown permission error = %v", err)
	}
	if _, err := svc.Update(ctx, owner, model.NewID(), UpdateRoleInput{Name: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown role error = %v, want ErrNotFound", err)
	}

	// Seed roles other than owner are editable, renameable and deletable.
	admin, err := svc.Update(ctx, owner, e.roles[model.RoleAdmin], UpdateRoleInput{Name: ptr("Lead"), Permissions: []string{model.PermTaskEdit}})
	if err != nil || admin.Name != "Lead" || admin.SystemKey != model.RoleAdmin {
		t.Errorf("update admin = %+v, %v", admin, err)
	}
	if err := svc.Delete(ctx, owner, e.roles[model.RoleViewer]); err != nil {
		t.Errorf("delete unused viewer role error = %v", err)
	}

	// An updated role is what sessions see next.
	m := e.member(t, r.ID)
	if m.RoleKey != "" || len(m.Permissions) != 0 {
		t.Errorf("session after update = %+v", m)
	}
}

func TestRoleOwnerIsImmutable(t *testing.T) { eachBackend(t, testRoleOwnerIsImmutable) }

func testRoleOwnerIsImmutable(t *testing.T, rp testRepos) {
	e, svc, owner := newRoleEnv(t, rp)
	ctx := context.Background()
	ownerRole := e.roles[model.RoleOwner]

	if _, err := svc.Update(ctx, owner, ownerRole, UpdateRoleInput{Name: ptr("Boss")}); !errors.Is(err, ErrForbidden) {
		t.Errorf("update owner error = %v, want ErrForbidden", err)
	}
	if _, err := svc.Update(ctx, owner, ownerRole, UpdateRoleInput{Permissions: []string{}}); !errors.Is(err, ErrForbidden) {
		t.Errorf("update owner permissions error = %v, want ErrForbidden", err)
	}
	if err := svc.Delete(ctx, owner, ownerRole); !errors.Is(err, ErrForbidden) {
		t.Errorf("delete owner error = %v, want ErrForbidden", err)
	}
}

func TestRoleDeleteInUse(t *testing.T) { eachBackend(t, testRoleDeleteInUse) }

func testRoleDeleteInUse(t *testing.T, rp testRepos) {
	e, svc, owner := newRoleEnv(t, rp)
	ctx := context.Background()
	r, err := svc.Create(ctx, owner, CreateRoleInput{Name: "QA"})
	if err != nil {
		t.Fatal(err)
	}
	m := e.member(t, r.ID)

	if err := svc.Delete(ctx, owner, r.ID); !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("delete in use error = %v, want ErrRoleInUse", err)
	}
	if _, err := e.db.Exec(e.repos.rebind(`UPDATE memberships SET left_at = ? WHERE id = ?`), nowUTC(), m.MembershipID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, owner, r.ID); err != nil {
		t.Fatalf("delete after the member left error = %v", err)
	}
	if err := svc.Delete(ctx, owner, r.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete error = %v, want ErrNotFound", err)
	}
	roles, err := svc.List(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range roles {
		if x.ID == r.ID {
			t.Error("deleted role still listed")
		}
	}
	if len(roles) != 4 {
		t.Errorf("roles = %d, want the 4 seeded ones", len(roles))
	}
}

func TestRoleListIsOpenToEveryMember(t *testing.T) { eachBackend(t, testRoleListIsOpenToEveryMember) }

func testRoleListIsOpenToEveryMember(t *testing.T, rp testRepos) {
	e, svc, _ := newRoleEnv(t, rp)
	viewer := e.member(t, e.roles[model.RoleViewer])
	roles, err := svc.List(context.Background(), viewer)
	if err != nil || len(roles) != 4 {
		t.Errorf("List() = %d roles, %v; want 4, nil", len(roles), err)
	}
}

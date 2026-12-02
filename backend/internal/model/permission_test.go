package model

import (
	"slices"
	"testing"
)

func TestPermissionList(t *testing.T) {
	if len(AllPermissions) != 15 || !slices.IsSorted(AllPermissions) {
		t.Errorf("AllPermissions = %v, want 15 sorted entries", AllPermissions)
	}
	if !ValidPermission(PermAccessBypass) || ValidPermission("task.fly") {
		t.Error("ValidPermission gives a wrong answer")
	}
}

func TestSeedRoles(t *testing.T) {
	got := map[string][]string{}
	for _, r := range SeedRoles {
		if !slices.IsSorted(r.Permissions) {
			t.Errorf("%s permissions are not sorted", r.Key)
		}
		got[r.Key] = r.Permissions
	}
	if !slices.Equal(got[RoleOwner], AllPermissions) {
		t.Error("owner must hold every permission")
	}
	wantAdmin := slices.DeleteFunc(slices.Clone(AllPermissions), func(p string) bool { return p == PermWorkspaceManage })
	if !slices.Equal(got[RoleAdmin], wantAdmin) {
		t.Errorf("admin = %v, want everything but workspace.manage", got[RoleAdmin])
	}
	wantMember := []string{"comment.create", "label.manage", "plan.manage", "project.manage", "task.create", "task.delete", "task.edit"}
	if !slices.Equal(got[RoleMember], wantMember) {
		t.Errorf("member = %v, want %v", got[RoleMember], wantMember)
	}
	if v, ok := got[RoleViewer]; !ok || len(v) != 0 {
		t.Errorf("viewer = %v, want none", v)
	}
}

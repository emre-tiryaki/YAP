package model

import "slices"

const (
	PermProjectManage   = "project.manage"
	PermProjectDelete   = "project.delete"
	PermPlanManage      = "plan.manage"
	PermPlanDelete      = "plan.delete"
	PermTaskCreate      = "task.create"
	PermTaskEdit        = "task.edit"
	PermTaskDelete      = "task.delete"
	PermCommentCreate   = "comment.create"
	PermLabelManage     = "label.manage"
	PermTeamManage      = "team.manage"
	PermMemberInvite    = "member.invite"
	PermMemberManage    = "member.manage"
	PermRoleManage      = "role.manage"
	PermWorkspaceManage = "workspace.manage"
	PermAccessBypass    = "access.bypass"
)

// AllPermissions is the fixed permission list, sorted.
var AllPermissions = []string{
	PermAccessBypass, PermCommentCreate, PermLabelManage, PermMemberInvite, PermMemberManage,
	PermPlanDelete, PermPlanManage, PermProjectDelete, PermProjectManage, PermRoleManage,
	PermTaskCreate, PermTaskDelete, PermTaskEdit, PermTeamManage, PermWorkspaceManage,
}

func ValidPermission(p string) bool { return slices.Contains(AllPermissions, p) }

const (
	RoleAdmin  = "admin"
	RoleMember = "member"
	RoleViewer = "viewer"
)

// Role is a named permission set of a workspace. SystemKey is "" for custom roles.
type Role struct {
	ID          string
	WorkspaceID string
	Name        string
	SystemKey   string
	Permissions []string
	CreatedAt   string
	UpdatedAt   string
}

// SeedRoles are the four system roles every workspace starts with.
var SeedRoles = []struct {
	Key, Name   string
	Permissions []string
}{
	{RoleOwner, "Owner", AllPermissions},
	{RoleAdmin, "Admin", slices.DeleteFunc(slices.Clone(AllPermissions), func(p string) bool { return p == PermWorkspaceManage })},
	{RoleMember, "Member", []string{PermCommentCreate, PermLabelManage, PermPlanManage, PermProjectManage, PermTaskCreate, PermTaskDelete, PermTaskEdit}},
	{RoleViewer, "Viewer", []string{}},
}

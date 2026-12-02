// Permission names; they match the backend's model package.
export const PERM = {
  projectManage: "project.manage",
  projectDelete: "project.delete",
  planManage: "plan.manage",
  planDelete: "plan.delete",
  taskCreate: "task.create",
  taskEdit: "task.edit",
  taskDelete: "task.delete",
  commentCreate: "comment.create",
  labelManage: "label.manage",
  teamManage: "team.manage",
  memberInvite: "member.invite",
  memberManage: "member.manage",
  roleManage: "role.manage",
  workspaceManage: "workspace.manage",
  accessBypass: "access.bypass",
} as const;

export type Permission = (typeof PERM)[keyof typeof PERM];

// The permission list grouped by area, for the role editor.
export const PERMISSION_GROUPS: { area: string; permissions: Permission[] }[] =
  [
    { area: "projects", permissions: [PERM.projectManage, PERM.projectDelete] },
    { area: "plans", permissions: [PERM.planManage, PERM.planDelete] },
    {
      area: "tasks",
      permissions: [PERM.taskCreate, PERM.taskEdit, PERM.taskDelete],
    },
    { area: "comments", permissions: [PERM.commentCreate] },
    { area: "labels", permissions: [PERM.labelManage] },
    {
      area: "members",
      permissions: [
        PERM.memberInvite,
        PERM.memberManage,
        PERM.roleManage,
        PERM.teamManage,
      ],
    },
    {
      area: "workspace",
      permissions: [PERM.workspaceManage, PERM.accessBypass],
    },
  ];

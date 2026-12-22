export type Workspace = {
  id: string;
  name: string;
  username: string;
};

// Fields left undefined are kept.
export type UpdateWorkspaceInput = {
  name?: string;
  username?: string;
};

// One entry of the user's workspace list.
export type WorkspaceSummary = {
  id: string;
  name: string;
  kind: "personal" | "team";
  membershipId: string;
  roleId: string;
  // System key of the role ("owner", ...); "" for a custom role.
  roleKey: string;
  roleName: string;
  permissions: string[];
};

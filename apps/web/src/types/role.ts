export type Role = {
  id: string;
  name: string;
  // "owner", "admin", "member" or "viewer" for system roles, null for custom ones.
  systemKey: string | null;
  permissions: string[];
};

// Fields left undefined are kept.
export type UpdateRoleInput = { name?: string; permissions?: string[] };

import type { Resource } from "../../src/types/resource";
import type { Status } from "../../src/types/status";
import type { PlanTask } from "../../src/types/task";

export function makeTask(overrides: Partial<PlanTask> = {}): PlanTask {
  return {
    id: "t1",
    title: "Task",
    description: "",
    statusId: "s1",
    statusCategory: "todo",
    position: "a0",
    dueDate: null,
    startDate: null,
    priority: "none",
    number: 1,
    labelIds: [],
    completedAt: null,
    subtaskCount: 0,
    doneSubtaskCount: 0,
    commentCount: 0,
    blocked: false,
    createdAt: new Date("2026-01-01T00:00:00Z"),
    updatedAt: new Date("2026-01-01T00:00:00Z"),
    ...overrides,
  };
}

export function makeStatus(overrides: Partial<Status> = {}): Status {
  return {
    id: "s1",
    title: "Todo",
    description: "",
    color: "#9ca3af",
    category: "todo",
    position: "a0",
    ...overrides,
  };
}

export function makeResource(overrides: Partial<Resource> = {}): Resource {
  return {
    id: "r1",
    parentId: null,
    kind: "file",
    name: "file.txt",
    mimeType: "text/plain",
    size: 10,
    isText: true,
    revision: 1,
    createdAt: new Date("2026-01-01T00:00:00Z"),
    updatedAt: new Date("2026-01-01T00:00:00Z"),
    trashedAt: null,
    trashedRootId: null,
    isRepository: false,
    ...overrides,
  };
}

// Raw API bodies (snake_case) of the workspace administration endpoints.
export const ROLE_DTOS = [
  {
    id: "r-owner",
    name: "Owner",
    system_key: "owner",
    permissions: ["project.manage", "role.manage"],
  },
  {
    id: "r-member",
    name: "Member",
    system_key: "member",
    permissions: ["project.manage"],
  },
  { id: "r-viewer", name: "Viewer", system_key: "viewer", permissions: [] },
];

export const MEMBER_DTOS = [
  {
    id: "m-me",
    user_id: "u1",
    display_name: "Me",
    role_id: "r-owner",
    role_name: "Owner",
    team_ids: ["t1"],
  },
  {
    id: "m-bob",
    user_id: "u2",
    display_name: "Bob",
    role_id: "r-member",
    role_name: "Member",
    team_ids: [],
  },
];

export function workspaceDto(
  roleKey: string,
  permissions: string[],
  overrides: Record<string, unknown> = {},
) {
  return {
    id: "ws1",
    name: "Team",
    kind: "team",
    membership_id: "m-me",
    role_id: `r-${roleKey}`,
    role_key: roleKey,
    role_name: roleKey,
    permissions,
    ...overrides,
  };
}

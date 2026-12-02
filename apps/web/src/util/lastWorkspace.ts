import type { WorkspaceSummary } from "../types/workspace";

export const LAST_WORKSPACE_KEY = "yap.lastWorkspace";

export function readLastWorkspace(): string | null {
  return localStorage.getItem(LAST_WORKSPACE_KEY);
}

export function writeLastWorkspace(id: string) {
  localStorage.setItem(LAST_WORKSPACE_KEY, id);
}

// The last used workspace if it is still in the list, else the personal one.
export function pickWorkspace(
  workspaces: WorkspaceSummary[],
  last: string | null,
): WorkspaceSummary | undefined {
  return (
    workspaces.find((w) => w.id === last) ??
    workspaces.find((w) => w.kind === "personal") ??
    workspaces[0]
  );
}

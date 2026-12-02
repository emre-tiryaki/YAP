import { useQuery } from "@tanstack/react-query";
import { listWorkspaces } from "../api/client";
import { useWorkspaceId } from "./useWorkspaceId";

// The current workspace with the user's role in it. While the list is not
// loaded (or failed) `can` allows everything: this only decides what the UI
// shows, the backend enforces the permissions.
export function useCurrentWorkspace() {
  const ws = useWorkspaceId();
  const query = useQuery({ queryKey: ["workspaces"], queryFn: listWorkspaces });
  const current = Array.isArray(query.data)
    ? query.data.find((w) => w.id === ws)
    : undefined;
  const isOwner = current?.roleKey === "owner";
  return {
    current,
    kind: current?.kind,
    isTeam: current?.kind === "team",
    isOwner,
    isLoading: query.isLoading,
    can: (permission: string): boolean =>
      !current || isOwner || current.permissions.includes(permission),
  };
}

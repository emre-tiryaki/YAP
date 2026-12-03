import { useQuery } from "@tanstack/react-query";
import { listWorkspaces } from "../api/client";
import { useSyncStatus } from "./useSyncStatus";
import { useWorkspaceId } from "./useWorkspaceId";

// The current workspace with the user's role in it. While the list is not
// loaded (or failed) `can` allows everything: this only decides what the UI
// shows, the backend enforces the permissions.
export function useCurrentWorkspace() {
  const ws = useWorkspaceId();
  const query = useQuery({ queryKey: ["workspaces"], queryFn: listWorkspaces });
  const sync = useSyncStatus().data?.state;
  const current = Array.isArray(query.data)
    ? query.data.find((w) => w.id === ws)
    : undefined;
  const isOwner = current?.roleKey === "owner";
  const isTeam = current?.kind === "team";
  // A team workspace is read only without a connection (the backend decides).
  const isOffline = isTeam && (sync === "offline" || sync === "logged_out");
  return {
    current,
    kind: current?.kind,
    isTeam,
    isOffline,
    isOwner,
    isLoading: query.isLoading,
    can: (permission: string): boolean =>
      !isOffline &&
      (!current || isOwner || current.permissions.includes(permission)),
  };
}

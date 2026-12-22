import { useParams } from "react-router";

// The workspace of the current /w/:workspaceId route.
export function useWorkspaceId(): string {
  const { workspaceId } = useParams();
  if (!workspaceId)
    throw new Error("useWorkspaceId used outside a workspace route");
  return workspaceId;
}

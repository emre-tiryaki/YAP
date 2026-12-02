import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getAccess, putAccess } from "../api/client";
import type { AccessList } from "../types/access";
import { useWorkspaceId } from "./useWorkspaceId";

// The access list of a project, or of one of its plans when planId is set.
export function useAccess(projectId: string, planId?: string, enabled = true) {
  const ws = useWorkspaceId();
  return useQuery({
    queryKey: ["w", ws, "access", projectId, planId ?? null],
    queryFn: () => getAccess(ws, projectId, planId),
    enabled,
  });
}

export function useSetAccess(projectId: string, planId?: string) {
  const ws = useWorkspaceId();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (access: AccessList) =>
      putAccess(ws, projectId, access, planId),
    // The lists of projects and plans carry the `restricted` flag.
    onSuccess: () =>
      Promise.all([
        queryClient.invalidateQueries({
          queryKey: ["w", ws, "access", projectId],
        }),
        queryClient.invalidateQueries({ queryKey: ["w", ws, "projects"] }),
      ]),
  });
}

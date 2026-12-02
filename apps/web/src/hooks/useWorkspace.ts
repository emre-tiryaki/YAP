import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getWorkspace, updateWorkspace } from "../api/client";
import { useWorkspaceId } from "./useWorkspaceId";

export function useWorkspace() {
    const ws = useWorkspaceId();
    return useQuery({queryKey: ["w", ws, "workspace"], queryFn: () => getWorkspace(ws) })
}

export function useUpdateWorkspace() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (arg: Parameters<typeof updateWorkspace>[1]) => updateWorkspace(ws, arg),
        onSuccess: (workspace) => {
            queryClient.setQueryData(["w", ws, "workspace"], workspace);
            // Comments show the author's current name.
            return queryClient.invalidateQueries({
                predicate: (query) => query.queryKey[4] === "comments",
            });
        },
    });
}

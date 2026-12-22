import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
    createLabel,
    deleteLabel,
    listLabels,
    updateLabel,
} from "../api/client";
import type { CreateLabelInput, UpdateLabelInput } from "../types/label";
import { useWorkspaceId } from "./useWorkspaceId";

function labelsKey(ws: string, projectId: string) {
    return ["w", ws, "projects", projectId, "labels"];
}

export function useLabels(projectId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: labelsKey(ws, projectId),
        queryFn: () => listLabels(ws, projectId),
        enabled: projectId !== "",
    });
}

export function useCreateLabel(projectId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (input: CreateLabelInput) => createLabel(ws, projectId, input),
        onSuccess: () =>
            queryClient.invalidateQueries({ queryKey: labelsKey(ws, projectId) }),
    });
}

// Renaming or recolouring changes how tasks look, deleting also changes which
// labels they carry; the plan task lists live under the project key too.
export function useUpdateLabel(projectId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: ({ labelId, input }: { labelId: string; input: UpdateLabelInput }) =>
            updateLabel(ws, labelId, input),
        onSuccess: () =>
            queryClient.invalidateQueries({ queryKey: labelsKey(ws, projectId) }),
    });
}

export function useDeleteLabel(projectId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (arg: Parameters<typeof deleteLabel>[1]) => deleteLabel(ws, arg),
        onSuccess: () =>
            Promise.all([
                queryClient.invalidateQueries({ queryKey: ["w", ws, "projects", projectId] }),
                queryClient.invalidateQueries({ queryKey: ["w", ws, "tasks"] }),
            ]),
    });
}

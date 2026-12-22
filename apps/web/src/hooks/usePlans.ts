import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
    createStatus,
    deleteStatus,
    getPlan,
    listStatuses,
    moveStatus,
    updateStatus,
} from "../api/client";
import type {
    CreateStatusInput,
    Status,
    UpdateStatusInput,
} from "../types/status";
import { useWorkspaceId } from "./useWorkspaceId";

export function planKey(ws: string, projectId: string, planId: string) {
    return ["w", ws, "projects", projectId, "plans", planId];
}

function statusesKey(ws: string, projectId: string, planId: string) {
    return [...planKey(ws, projectId, planId), "statuses"];
}

export function usePlan(projectId: string, planId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: planKey(ws, projectId, planId),
        queryFn: () => getPlan(ws, projectId, planId),
        enabled: projectId !== "" && planId !== "",
    });
}

export function usePlanStatuses(projectId: string, planId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: statusesKey(ws, projectId, planId),
        queryFn: () => listStatuses(ws, projectId, planId),
        enabled: projectId !== "" && planId !== "",
    });
}

export function useCreateStatus(projectId: string, planId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (input: CreateStatusInput) =>
            createStatus(ws, projectId, planId, input),
        onSuccess: () =>
            queryClient.invalidateQueries({
                queryKey: statusesKey(ws, projectId, planId),
            }),
    });
}

export function useUpdateStatus(projectId: string, planId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: ({
            statusId,
            input,
        }: {
            statusId: string;
            input: UpdateStatusInput;
        }) => updateStatus(ws, projectId, planId, statusId, input),
        onSuccess: () =>
            queryClient.invalidateQueries({
                queryKey: statusesKey(ws, projectId, planId),
            }),
    });
}

// Deleting a status also deletes its tasks, so every view that shows tasks or
// task counts is refreshed, not only the plan's statuses.
export function useDeleteStatus(projectId: string, planId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (statusId: string) =>
            deleteStatus(ws, projectId, planId, statusId),
        onSuccess: () =>
            Promise.all([
                queryClient.invalidateQueries({ queryKey: ["w", ws, "projects"] }),
                queryClient.invalidateQueries({ queryKey: ["w", ws, "tasks"] }),
            ]),
    });
}

export type MoveStatusVariables = {
    statusId: string;
    index: number;
};

// Places the status at `index` among the other statuses. Applying it twice
// gives the same result.
function applyStatusMove(statuses: Status[], move: MoveStatusVariables) {
    const status = statuses.find((s) => s.id === move.statusId);
    if (!status) return statuses;
    const rest = statuses.filter((s) => s.id !== move.statusId);
    return [...rest.slice(0, move.index), status, ...rest.slice(move.index)];
}

export function useMoveStatus(projectId: string, planId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();
    const key = statusesKey(ws, projectId, planId);

    return useMutation({
        mutationFn: ({ statusId, index }: MoveStatusVariables) =>
            moveStatus(ws, projectId, planId, statusId, index),
        onMutate: async (move) => {
            queryClient.setQueryData<Status[]>(
                key,
                (old) => old && applyStatusMove(old, move),
            );
            // An in-flight refetch would overwrite the optimistic order, so
            // cancel it and re-apply the (idempotent) move afterwards.
            await queryClient.cancelQueries({ queryKey: key });
            queryClient.setQueryData<Status[]>(
                key,
                (old) => old && applyStatusMove(old, move),
            );
        },
        // On failure the refetch restores the server's order.
        onSettled: () => queryClient.invalidateQueries({ queryKey: key }),
    });
}

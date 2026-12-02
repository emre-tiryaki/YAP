import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
    addTaskRelation,
    listTaskActivity,
    listTaskRelations,
    removeTaskRelation,
} from "../api/client";
import type { RelationKind, RelationView } from "../types/taskActivity";
import { useWorkspaceId } from "./useWorkspaceId";

function activityKey(ws: string, taskId: string) {
    return ["w", ws, "tasks", taskId, "activity"];
}

function relationsKey(ws: string, taskId: string) {
    return ["w", ws, "tasks", taskId, "relations"];
}

export function useTaskActivity(taskId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: activityKey(ws, taskId),
        queryFn: () => listTaskActivity(ws, taskId),
        enabled: taskId !== "",
    });
}

export function useTaskRelations(taskId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: relationsKey(ws, taskId),
        queryFn: () => listTaskRelations(ws, taskId),
        enabled: taskId !== "",
    });
}

// How a relation read from this task is stored: which task is the first
// one, and the kind.
function stored(
    taskId: string,
    relatedId: string,
    view: RelationView,
): { first: string; second: string; kind: RelationKind } {
    switch (view) {
        case "blocked_by":
            return { first: relatedId, second: taskId, kind: "blocks" };
        case "duplicated_by":
            return { first: relatedId, second: taskId, kind: "duplicates" };
        case "duplicate_of":
            return { first: taskId, second: relatedId, kind: "duplicates" };
        case "relates":
            return { first: taskId, second: relatedId, kind: "relates" };
        default:
            return { first: taskId, second: relatedId, kind: "blocks" };
    }
}

// Both tasks show the relation (and the blocked marker on the boards), and
// both log it, so every task query is refreshed.
function useInvalidateTasks() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();
    return () =>
        Promise.all([
            queryClient.invalidateQueries({ queryKey: ["w", ws, "tasks"] }),
            queryClient.invalidateQueries({ queryKey: ["w", ws, "projects"] }),
        ]);
}

export function useAddRelation(taskId: string) {
    const ws = useWorkspaceId();
    const invalidate = useInvalidateTasks();

    return useMutation({
        mutationFn: ({
            relatedId,
            view,
        }: {
            relatedId: string;
            view: RelationView;
        }) => {
            const { first, second, kind } = stored(taskId, relatedId, view);
            return addTaskRelation(ws, first, second, kind);
        },
        onSettled: invalidate,
    });
}

export function useRemoveRelation(taskId: string) {
    const ws = useWorkspaceId();
    const invalidate = useInvalidateTasks();

    return useMutation({
        mutationFn: (relatedId: string) => removeTaskRelation(ws, taskId, relatedId),
        onSettled: invalidate,
    });
}

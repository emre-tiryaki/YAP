import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type {
    CreateTaskInput,
    MoveTaskInput,
    PlanTask,
    StatusCategory,
    Subtask,
    UpdateTaskInput,
} from "../types/task";
import {
    createSubtask,
    createTask,
    deleteTask,
    listPlanTasks,
    listUpcomingTasks,
    listSubtasks,
    moveTask,
    setTaskDone,
    updateTask,
} from "../api/client";
import { planKey } from "./usePlans";
import { relabelPin, unpinWhere } from "./usePins";
import { useWorkspaceId } from "./useWorkspaceId";

type CreateTaskVariables = {
    projectId: string;
    input: CreateTaskInput;
    // Category of the target status, used for the temporary row only.
    statusCategory?: StatusCategory;
};

export type MoveTaskVariables = MoveTaskInput & {
    taskId: string;
    statusCategory: StatusCategory;
};

// refetchIntervalMs keeps the list fresh while the caller is mounted (the
// due-date notifications use it).
export function useUpcomingTasks(refetchIntervalMs?: number) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: ["w", ws, "tasks", "upcoming"],
        queryFn: () => listUpcomingTasks(ws),
        refetchInterval: refetchIntervalMs,
    });
}

// Task counts show up on the workspace, project and plan pages, so every
// task write refreshes all project queries plus the upcoming list.
function invalidateTaskViews(ws: string, queryClient: ReturnType<typeof useQueryClient>) {
    return Promise.all([
        queryClient.invalidateQueries({ queryKey: ["w", ws, "tasks"] }),
        queryClient.invalidateQueries({ queryKey: ["w", ws, "projects"] }),
    ]);
}

export function useCreateTask() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: ({ projectId, input }: CreateTaskVariables) =>
            createTask(ws, projectId, input),
        // A task created into a plan shows in that plan's lists at once as a
        // temporary row ("temp-" id); the refetch replaces it with the real one.
        onMutate: async ({ projectId, input, statusCategory }) => {
            if (!input.planId || !input.statusId) return undefined;
            const key = planTasksKey(ws, projectId, input.planId);
            await queryClient.cancelQueries({ queryKey: key });
            const previous = queryClient.getQueryData<PlanTask[]>(key);
            const temp: PlanTask = {
                id: `temp-${crypto.randomUUID()}`,
                title: input.title,
                description: input.description ?? "",
                statusId: input.statusId,
                statusCategory: statusCategory ?? "todo",
                position: "",
                dueDate: input.dueDate,
                startDate: input.startDate ?? null,
                priority: input.priority ?? "none",
                number: 0,
                labelIds: [],
                completedAt: null,
                subtaskCount: 0,
                doneSubtaskCount: 0,
                commentCount: 0,
                blocked: false,
                createdAt: new Date(),
                updatedAt: new Date(),
            };
            queryClient.setQueryData<PlanTask[]>(key, (old) =>
                old ? [...old, temp] : old,
            );
            return { key, previous };
        },
        onError: (_error, _variables, context) => {
            if (context?.previous)
                queryClient.setQueryData(context.key, context.previous);
        },
        onSettled: () => invalidateTaskViews(ws, queryClient),
    });
}

// The plan task lists live at [...planKey, "tasks"]; the upcoming list at
// ["w", ws, "tasks", "upcoming"] has a different shape.
function isPlanTasksQuery(query: { queryKey: readonly unknown[] }): boolean {
    const key = query.queryKey;
    return key[key.length - 1] === "tasks" && key[2] !== "tasks";
}

function planTasksKey(ws: string, projectId: string, planId: string) {
    return [...planKey(ws, projectId, planId), "tasks"];
}

export function usePlanTasks(projectId: string, planId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: planTasksKey(ws, projectId, planId),
        queryFn: () => listPlanTasks(ws, projectId, planId),
        enabled: projectId !== "" && planId !== "",
    });
}

// Places the task at `index` among the other tasks of the target status. The
// list keeps the server's order, so grouping by status needs no re-sorting.
// Applying it twice gives the same result.
function applyMove(tasks: PlanTask[], move: MoveTaskVariables): PlanTask[] {
    const task = tasks.find((t) => t.id === move.taskId);
    if (!task) return tasks;

    const rest = tasks.filter((t) => t.id !== move.taskId);
    const siblings = rest.filter((t) => t.statusId === move.statusId);
    const moved: PlanTask = {
        ...task,
        statusId: move.statusId,
        statusCategory: move.statusCategory,
    };
    const anchor = siblings[move.index];
    if (!anchor) return [...rest, moved];
    const at = rest.indexOf(anchor);
    return [...rest.slice(0, at), moved, ...rest.slice(at)];
}

export function useMoveTask(projectId: string, planId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();
    const key = planTasksKey(ws, projectId, planId);

    return useMutation({
        mutationFn: ({ taskId, statusId, index }: MoveTaskVariables) =>
            moveTask(ws, taskId, { statusId, index }),
        onMutate: async (move) => {
            queryClient.setQueryData<PlanTask[]>(
                key,
                (old) => old && applyMove(old, move),
            );
            // An in-flight refetch would overwrite the optimistic order, so
            // cancel it and re-apply the (idempotent) move afterwards.
            await queryClient.cancelQueries({ queryKey: key });
            queryClient.setQueryData<PlanTask[]>(
                key,
                (old) => old && applyMove(old, move),
            );
        },
        // On failure the refetch restores the server's order; the upcoming
        // list shows the task's status too.
        onSettled: () =>
            Promise.all([
                queryClient.invalidateQueries({
                    queryKey: planKey(ws, projectId, planId),
                }),
                queryClient.invalidateQueries({
                    queryKey: ["w", ws, "tasks", "upcoming"],
                }),
            ]),
    });
}

export function useDeleteTask() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (arg: Parameters<typeof deleteTask>[1]) => deleteTask(ws, arg),
        onSuccess: (_data, taskId) => {
            unpinWhere((pin) => pin.kind === "task" && pin.id === taskId);
            return invalidateTaskViews(ws, queryClient);
        },
    });
}

type UpdateTaskVariables = {
    taskId: string;
    input: UpdateTaskInput;
};

export function useUpdateTask() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: ({ taskId, input }: UpdateTaskVariables) =>
            updateTask(ws, taskId, input),
        // Dragging between groups or days should not wait for the server:
        // the plan lists show the new values at once, and the refetch after
        // the write brings the real ones.
        onMutate: ({ taskId, input }) => {
            queryClient.setQueriesData<PlanTask[]>(
                { predicate: isPlanTasksQuery },
                (old) =>
                    old?.map((task) =>
                        task.id === taskId
                            ? {
                                  ...task,
                                  ...(input.dueDate !== undefined && {
                                      dueDate: input.dueDate,
                                  }),
                                  ...(input.startDate !== undefined && {
                                      startDate: input.startDate,
                                  }),
                                  ...(input.priority !== undefined && {
                                      priority: input.priority,
                                  }),
                                  ...(input.labelIds !== undefined && {
                                      labelIds: input.labelIds,
                                  }),
                              }
                            : task,
                    ),
            );
        },
        onSuccess: (task) => {
            relabelPin("task", task.id, task.title);
        },
        onSettled: () => invalidateTaskViews(ws, queryClient),
    });
}

function subtasksKey(ws: string, taskId: string) {
    return ["w", ws, "tasks", taskId, "subtasks"];
}

export function useSubtasks(taskId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: subtasksKey(ws, taskId),
        queryFn: () => listSubtasks(ws, taskId),
        enabled: taskId !== "",
    });
}

export function useCreateSubtask(parentId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (title: string) => createSubtask(ws, parentId, title),
        onSuccess: () => invalidateTaskViews(ws, queryClient),
    });
}

type SetDoneVariables = {
    taskId: string;
    done: boolean;
};

// Checks a subtask off (or back on). The checkbox flips at once; the refetch
// afterwards brings the real completion time and the parent's counts.
export function useSetSubtaskDone(parentId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();
    const key = subtasksKey(ws, parentId);

    return useMutation({
        mutationFn: ({ taskId, done }: SetDoneVariables) =>
            setTaskDone(ws, taskId, done),
        onMutate: async ({ taskId, done }) => {
            await queryClient.cancelQueries({ queryKey: key });
            queryClient.setQueryData<Subtask[]>(key, (old) =>
                old?.map((sub) =>
                    sub.id === taskId
                        ? { ...sub, completedAt: done ? new Date() : null }
                        : sub,
                ),
            );
        },
        onSettled: () => invalidateTaskViews(ws, queryClient),
    });
}

// Marks a plan task finished (or reopens it) without moving it on the board.
// The check flips at once; the refetch brings the plan counts.
export function useSetTaskDone(projectId: string, planId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();
    const key = planTasksKey(ws, projectId, planId);

    return useMutation({
        mutationFn: ({ taskId, done }: SetDoneVariables) =>
            setTaskDone(ws, taskId, done),
        onMutate: async ({ taskId, done }) => {
            await queryClient.cancelQueries({ queryKey: key });
            queryClient.setQueryData<PlanTask[]>(key, (old) =>
                old?.map((task) =>
                    task.id === taskId
                        ? { ...task, completedAt: done ? new Date() : null }
                        : task,
                ),
            );
        },
        onSettled: () => invalidateTaskViews(ws, queryClient),
    });
}

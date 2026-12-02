import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
    createPlan,
    createProject,
    deletePlan,
    deleteProject,
    getProject,
    listPlans,
    listProjects,
    updatePlan,
    updateProject,
} from "../api/client";
import type { CreatePlanInput, UpdatePlanInput } from "../types/plan";
import { planKey } from "./usePlans";
import { relabelPin, unpinWhere } from "./usePins";
import type { UpdateProjectInput } from "../types/project";
import { useWorkspaceId } from "./useWorkspaceId";

export function useProjects() {
    const ws = useWorkspaceId();
    return useQuery({ queryKey: ["w", ws, "projects"], queryFn: () => listProjects(ws) });
}

// The identifier of a project ("ABC"), or "" until the projects are loaded.
export function useProjectIdentifier(projectId: string): string {
    const projects = useProjects();
    return projects.data?.find((p) => p.id === projectId)?.identifier ?? "";
}

export function useCreateProjects() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (arg: Parameters<typeof createProject>[1]) => createProject(ws, arg),
        onSuccess: () =>
            queryClient.invalidateQueries({ queryKey: ["w", ws, "projects"] }),
    });
}

export function useProject(projectId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: ["w", ws, "projects", projectId],
        queryFn: () => getProject(ws, projectId),
        enabled: projectId !== "",
    });
}

export function useProjectPlans(projectId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: ["w", ws, "projects", projectId, "plans"],
        queryFn: () => listPlans(ws, projectId),
        enabled: projectId !== "",
    });
}

export function useCreatePlan(projectId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (input: CreatePlanInput) => createPlan(ws, projectId, input),
        onSuccess: () =>
            queryClient.invalidateQueries({
                queryKey: ["w", ws, "projects", projectId, "plans"],
            }),
    });
}

// Renaming or deleting a project or plan changes names and task counts on
// every page, and deleting drops tasks from the upcoming list, so all project
// and task queries are refreshed. Queries under deletedKey (the deleted
// project or plan) are only marked stale: refetching them would 404 while the
// detail page that was showing them navigates away.
function invalidateProjectViews(
    ws: string,
    queryClient: ReturnType<typeof useQueryClient>,
    deletedKey?: readonly unknown[],
) {
    const isDeleted = (queryKey: readonly unknown[]) =>
        deletedKey !== undefined &&
        deletedKey.every((part, i) => queryKey[i] === part);

    return Promise.all([
        queryClient.invalidateQueries({
            queryKey: ["w", ws, "projects"],
            predicate: (query) => !isDeleted(query.queryKey),
        }),
        queryClient.invalidateQueries({ queryKey: ["w", ws, "tasks"] }),
        deletedKey &&
            queryClient.invalidateQueries({
                queryKey: deletedKey,
                refetchType: "none",
            }),
    ]);
}

type UpdateProjectVariables = {
    projectId: string;
    input: UpdateProjectInput;
};

export function useUpdateProject() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: ({ projectId, input }: UpdateProjectVariables) =>
            updateProject(ws, projectId, input),
        onSuccess: (project) => {
            relabelPin("project", project.id, project.name);
            return invalidateProjectViews(ws, queryClient);
        },
    });
}

export function useDeleteProject() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (arg: Parameters<typeof deleteProject>[1]) => deleteProject(ws, arg),
        onSuccess: (_data, projectId) => {
            // The project's tasks go with it.
            unpinWhere(
                (pin) => pin.id === projectId || pin.projectId === projectId,
            );
            return invalidateProjectViews(ws, queryClient, [
                "projects",
                projectId,
            ]);
        },
    });
}

type UpdatePlanVariables = {
    planId: string;
    input: UpdatePlanInput;
};

export function useUpdatePlan(projectId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: ({ planId, input }: UpdatePlanVariables) =>
            updatePlan(ws, projectId, planId, input),
        onSuccess: () => invalidateProjectViews(ws, queryClient),
    });
}

export function useDeletePlan(projectId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn: (planId: string) => deletePlan(ws, projectId, planId),
        onSuccess: (_data, planId) =>
            invalidateProjectViews(ws, queryClient, planKey(ws, projectId, planId)),
    });
}

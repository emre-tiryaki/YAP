import {
    useInfiniteQuery,
    useMutation,
    useQuery,
    useQueryClient,
} from "@tanstack/react-query";
import {
    copyResource,
    createFile,
    createFolder,
    emptyTrash,
    getResource,
    linkResource,
    listResourceEvents,
    listResourceTasks,
    listResources,
    listTaskResources,
    listTrash,
    moveResource,
    purgeResource,
    readResourceText,
    renameResource,
    restoreResource,
    saveResourceText,
    trashResource,
    unlinkResource,
    uploadFile,
} from "../api/client";
import type {
    OnConflict,
    Resource,
    ResourceEventScope,
} from "../types/resource";
import { useWorkspaceId } from "./useWorkspaceId";

// Everything resource-related lives under one key, so any change refreshes
// the tree, the trash, task links and the activity logs together.
const resourcesKey = (ws: string) => ["w", ws, "resources"] as const;
const EVENT_PAGE = 30;

export function useResources() {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: [...resourcesKey(ws), "list"],
        queryFn: () => listResources(ws),
    });
}

// One resource, trashed ones included; for items not in the live tree.
export function useResource(id: string, enabled: boolean) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: [...resourcesKey(ws), "item", id],
        queryFn: () => getResource(ws, id),
        enabled: enabled && id !== "",
        retry: false,
    });
}

export function useTrash() {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: [...resourcesKey(ws), "trash"],
        queryFn: () => listTrash(ws),
    });
}

export function useResourceText(resource: Resource | undefined) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: [
            ...resourcesKey(ws),
            "text",
            resource?.id ?? "",
            resource?.revision ?? 0,
        ],
        queryFn: () => readResourceText(ws, resource!),
        enabled: resource !== undefined,
        // The editor owns the text once loaded; refetching would clobber it.
        staleTime: Infinity,
        gcTime: 0,
    });
}

export function useResourceEvents(scope: ResourceEventScope) {
    const ws = useWorkspaceId();
    const id = scope.kind === "workspace" ? "" : scope.id;
    return useInfiniteQuery({
        queryKey: [...resourcesKey(ws), "events", scope.kind, id],
        queryFn: ({ pageParam }) =>
            listResourceEvents(ws, scope, pageParam, EVENT_PAGE),
        initialPageParam: null as string | null,
        getNextPageParam: (lastPage) =>
            lastPage.length < EVENT_PAGE ? undefined : lastPage.at(-1)!.id,
    });
}

export function useResourceTasks(id: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: [...resourcesKey(ws), "tasks", id],
        queryFn: () => listResourceTasks(ws, id),
        enabled: id !== "",
    });
}

export function useTaskResources(taskId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: [...resourcesKey(ws), "task", taskId],
        queryFn: () => listTaskResources(ws, taskId),
        enabled: taskId !== "",
    });
}

function useInvalidateResources() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();
    return () =>
        queryClient.invalidateQueries({
            queryKey: resourcesKey(ws),
            // The open editor's text query is keyed by revision; a new
            // revision is a new key, so the old one need not refetch.
            predicate: (query) => query.queryKey[1] !== "text",
        });
}

function useResourceMutation<TVariables, TResult>(
    mutationFn: (variables: TVariables) => Promise<TResult>,
) {
    const invalidate = useInvalidateResources();
    return useMutation({ mutationFn, onSettled: invalidate });
}

type CreateVariables = { parentId: string | null; name: string };

export function useCreateFolder() {
    const ws = useWorkspaceId();
    return useResourceMutation(({ parentId, name }: CreateVariables) =>
        createFolder(ws, parentId, name),
    );
}

export function useCreateFile() {
    const ws = useWorkspaceId();
    return useResourceMutation(({ parentId, name }: CreateVariables) =>
        createFile(ws, parentId, name),
    );
}

type UploadVariables = {
    parentId: string | null;
    file: File;
    onConflict: OnConflict;
};

export function useUploadFile() {
    const ws = useWorkspaceId();
    return useResourceMutation(({ parentId, file, onConflict }: UploadVariables) =>
        uploadFile(ws, parentId, file, onConflict),
    );
}

export function useRenameResource() {
    const ws = useWorkspaceId();
    return useResourceMutation(({ id, name }: { id: string; name: string }) =>
        renameResource(ws, id, name),
    );
}

type TransferVariables = {
    id: string;
    parentId: string | null;
    onConflict: OnConflict;
};

export function useMoveResource() {
    const ws = useWorkspaceId();
    return useResourceMutation(({ id, parentId, onConflict }: TransferVariables) =>
        moveResource(ws, id, parentId, onConflict),
    );
}

export function useCopyResource() {
    const ws = useWorkspaceId();
    return useResourceMutation(({ id, parentId, onConflict }: TransferVariables) =>
        copyResource(ws, id, parentId, onConflict),
    );
}

export function useTrashResource() {
    const ws = useWorkspaceId();
    return useResourceMutation((id: string) => trashResource(ws, id));
}

export function useRestoreResource() {
    const ws = useWorkspaceId();
    return useResourceMutation((id: string) => restoreResource(ws, id));
}

export function usePurgeResource() {
    const ws = useWorkspaceId();
    return useResourceMutation((id: string) => purgeResource(ws, id));
}

export function useEmptyTrash() {
    const ws = useWorkspaceId();
    return useResourceMutation(() => emptyTrash(ws));
}

type SaveVariables = { id: string; revision: number; text: string };

// Saving does not refetch the tree right away: the editor updates its
// revision from the response, and the list refreshes in the background.
export function useSaveResourceText() {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();
    return useMutation({
        mutationFn: ({ id, revision, text }: SaveVariables) =>
            saveResourceText(ws, id, revision, text),
        onSuccess: (saved) => {
            queryClient.setQueryData<Resource[]>(
                [...resourcesKey(ws), "list"],
                (list) => list?.map((r) => (r.id === saved.id ? saved : r)),
            );
            void queryClient.invalidateQueries({
                queryKey: [...resourcesKey(ws), "events"],
            });
        },
    });
}

type LinkVariables = { taskId: string; resourceId: string };

export function useLinkResource() {
    const ws = useWorkspaceId();
    return useResourceMutation(({ taskId, resourceId }: LinkVariables) =>
        linkResource(ws, taskId, resourceId),
    );
}

export function useUnlinkResource() {
    const ws = useWorkspaceId();
    return useResourceMutation(({ taskId, resourceId }: LinkVariables) =>
        unlinkResource(ws, taskId, resourceId),
    );
}

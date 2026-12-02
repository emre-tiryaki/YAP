import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
    createComment,
    deleteComment,
    listComments,
    listRecentComments,
    updateComment,
} from "../api/client";
import { readCommentsSince, writeCommentsSince } from "../util/notifications";
import { useWorkspaceId } from "./useWorkspaceId";

function commentsKey(ws: string, taskId: string) {
    return ["w", ws, "tasks", taskId, "comments"];
}

export function useComments(taskId: string) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: commentsKey(ws, taskId),
        queryFn: () => listComments(ws, taskId),
        enabled: taskId !== "",
    });
}

// Comments other members wrote since the comment notifications were turned
// on (or since the last one seen), polled while `enabled`.
export function useRecentComments(enabled: boolean, refetchIntervalMs: number) {
    const ws = useWorkspaceId();
    return useQuery({
        queryKey: ["w", ws, "comments", "recent"],
        queryFn: () => {
            let since = readCommentsSince();
            if (!since) {
                since = new Date();
                writeCommentsSince(since);
            }
            return listRecentComments(ws, since);
        },
        enabled,
        refetchInterval: refetchIntervalMs,
    });
}

// The board cards show a comment count, so plan task lists (nested under
// "projects") are refreshed along with the task's comments.
function useInvalidateComments(taskId: string) {
    const ws = useWorkspaceId();
    const queryClient = useQueryClient();
    return () =>
        Promise.all([
            queryClient.invalidateQueries({ queryKey: commentsKey(ws, taskId) }),
            queryClient.invalidateQueries({ queryKey: ["w", ws, "projects"] }),
        ]);
}

export function useCreateComment(taskId: string) {
    const ws = useWorkspaceId();
    const invalidate = useInvalidateComments(taskId);
    return useMutation({
        mutationFn: (body: string) => createComment(ws, taskId, body),
        onSuccess: invalidate,
    });
}

type UpdateCommentVariables = {
    commentId: string;
    body: string;
};

export function useUpdateComment(taskId: string) {
    const ws = useWorkspaceId();
    const invalidate = useInvalidateComments(taskId);
    return useMutation({
        mutationFn: ({ commentId, body }: UpdateCommentVariables) =>
            updateComment(ws, commentId, body),
        onSuccess: invalidate,
    });
}

export function useDeleteComment(taskId: string) {
    const ws = useWorkspaceId();
    const invalidate = useInvalidateComments(taskId);
    return useMutation({
        mutationFn: (arg: Parameters<typeof deleteComment>[1]) => deleteComment(ws, arg),
        onSuccess: invalidate,
    });
}

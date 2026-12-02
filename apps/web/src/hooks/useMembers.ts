import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  leaveWorkspace,
  listMembers,
  removeMember,
  updateMemberRole,
} from "../api/client";
import { useWorkspaceId } from "./useWorkspaceId";

export function useMembers() {
  const ws = useWorkspaceId();
  return useQuery({
    queryKey: ["w", ws, "members"],
    queryFn: () => listMembers(ws),
  });
}

function useInvalidateMembers() {
  const ws = useWorkspaceId();
  const queryClient = useQueryClient();
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: ["w", ws, "members"] }),
      queryClient.invalidateQueries({ queryKey: ["w", ws, "teams"] }),
      queryClient.invalidateQueries({ queryKey: ["workspaces"] }),
    ]);
}

export function useUpdateMemberRole() {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateMembers();
  return useMutation({
    mutationFn: (arg: { id: string; roleId: string }) =>
      updateMemberRole(ws, arg.id, arg.roleId),
    onSuccess: invalidate,
  });
}

export function useRemoveMember() {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateMembers();
  return useMutation({
    mutationFn: (id: string) => removeMember(ws, id),
    onSuccess: invalidate,
  });
}

export function useLeaveWorkspace() {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateMembers();
  return useMutation({
    mutationFn: () => leaveWorkspace(ws),
    onSuccess: invalidate,
  });
}

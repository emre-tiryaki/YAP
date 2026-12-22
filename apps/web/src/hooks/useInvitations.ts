import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createInvitation,
  listInvitations,
  revokeInvitation,
} from "../api/client";
import { useWorkspaceId } from "./useWorkspaceId";

export function useInvitations(enabled = true) {
  const ws = useWorkspaceId();
  return useQuery({
    queryKey: ["w", ws, "invitations"],
    queryFn: () => listInvitations(ws),
    enabled,
  });
}

export function useCreateInvitation() {
  const ws = useWorkspaceId();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: { email: string; roleId: string }) =>
      createInvitation(ws, input),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["w", ws, "invitations"] }),
  });
}

export function useRevokeInvitation() {
  const ws = useWorkspaceId();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => revokeInvitation(ws, id),
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["w", ws, "invitations"] }),
  });
}

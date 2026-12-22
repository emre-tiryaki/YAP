import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { createRole, deleteRole, listRoles, updateRole } from "../api/client";
import type { UpdateRoleInput } from "../types/role";
import { useWorkspaceId } from "./useWorkspaceId";

export function useRoles() {
  const ws = useWorkspaceId();
  return useQuery({
    queryKey: ["w", ws, "roles"],
    queryFn: () => listRoles(ws),
  });
}

// Role changes can change the user's own permissions and the members' role names.
function useInvalidateRoles() {
  const ws = useWorkspaceId();
  const queryClient = useQueryClient();
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: ["w", ws, "roles"] }),
      queryClient.invalidateQueries({ queryKey: ["w", ws, "members"] }),
      queryClient.invalidateQueries({ queryKey: ["workspaces"] }),
    ]);
}

export function useCreateRole() {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateRoles();
  return useMutation({
    mutationFn: (input: { name: string; permissions: string[] }) =>
      createRole(ws, input),
    onSuccess: invalidate,
  });
}

export function useUpdateRole() {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateRoles();
  return useMutation({
    mutationFn: (arg: { id: string; input: UpdateRoleInput }) =>
      updateRole(ws, arg.id, arg.input),
    onSuccess: invalidate,
  });
}

export function useDeleteRole() {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateRoles();
  return useMutation({
    mutationFn: (id: string) => deleteRole(ws, id),
    onSuccess: invalidate,
  });
}

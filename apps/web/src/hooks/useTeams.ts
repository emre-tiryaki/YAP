import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createTeam,
  deleteTeam,
  listTeamMembers,
  listTeams,
  removeTeamMember,
  renameTeam,
  setTeamMember,
} from "../api/client";
import type { TeamRole } from "../types/team";
import { useWorkspaceId } from "./useWorkspaceId";

export function useTeams() {
  const ws = useWorkspaceId();
  return useQuery({
    queryKey: ["w", ws, "teams"],
    queryFn: () => listTeams(ws),
  });
}

export function useTeamMembers(teamId: string) {
  const ws = useWorkspaceId();
  return useQuery({
    queryKey: ["w", ws, "teams", teamId, "members"],
    queryFn: () => listTeamMembers(ws, teamId),
  });
}

// Team changes also change the members' team_ids and access lists.
function useInvalidateTeams() {
  const ws = useWorkspaceId();
  const queryClient = useQueryClient();
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: ["w", ws, "teams"] }),
      queryClient.invalidateQueries({ queryKey: ["w", ws, "members"] }),
      queryClient.invalidateQueries({ queryKey: ["w", ws, "access"] }),
    ]);
}

export function useCreateTeam() {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateTeams();
  return useMutation({
    mutationFn: (name: string) => createTeam(ws, name),
    onSuccess: invalidate,
  });
}

export function useRenameTeam() {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateTeams();
  return useMutation({
    mutationFn: (arg: { id: string; name: string }) =>
      renameTeam(ws, arg.id, arg.name),
    onSuccess: invalidate,
  });
}

export function useDeleteTeam() {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateTeams();
  return useMutation({
    mutationFn: (id: string) => deleteTeam(ws, id),
    onSuccess: invalidate,
  });
}

export function useSetTeamMember(teamId: string) {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateTeams();
  return useMutation({
    mutationFn: (arg: { membershipId: string; role: TeamRole }) =>
      setTeamMember(ws, teamId, arg.membershipId, arg.role),
    onSuccess: invalidate,
  });
}

export function useRemoveTeamMember(teamId: string) {
  const ws = useWorkspaceId();
  const invalidate = useInvalidateTeams();
  return useMutation({
    mutationFn: (membershipId: string) =>
      removeTeamMember(ws, teamId, membershipId),
    onSuccess: invalidate,
  });
}

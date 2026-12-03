import { PERM } from "../util/permissions";
import type { AccessList } from "../types/access";
import { useCurrentWorkspace } from "./useCurrentWorkspace";
import { useMembers } from "./useMembers";

// True when saving the list would hide the item from the user: restricted,
// and neither the user's role nor one of their teams is on it. Owners and
// holders of access.bypass can always see everything.
export function useAccessBlocked(access: AccessList): boolean {
  const { current, isTeam, can } = useCurrentWorkspace();
  const members = useMembers();
  if (!isTeam || !access.restricted || can(PERM.accessBypass)) return false;
  const myTeams =
    members.data?.find((m) => m.id === current?.membershipId)?.teamIds ?? [];
  return !(
    (current && access.roleIds.includes(current.roleId)) ||
    myTeams.some((id) => access.teamIds.includes(id))
  );
}

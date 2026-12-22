export type Team = { id: string; name: string };

export type TeamRole = "lead" | "member";

export type TeamMember = {
  membershipId: string;
  userId: string;
  displayName: string;
  role: TeamRole;
};

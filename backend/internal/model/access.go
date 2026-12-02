package model

// AccessKind says which table an access list belongs to.
type AccessKind string

const (
	AccessProject AccessKind = "project"
	AccessPlan    AccessKind = "plan"
)

// AccessList is the restriction of a project or plan: when Restricted, only
// the listed roles and teams (and members who bypass access) see it.
type AccessList struct {
	Restricted bool
	RoleIDs    []string
	TeamIDs    []string
}

const (
	TeamRoleLead   = "lead"
	TeamRoleMember = "member"
)

type Team struct {
	ID          string
	WorkspaceID string
	Name        string
	CreatedAt   string
	UpdatedAt   string
}

// TeamMember is a live member of a team.
type TeamMember struct {
	MembershipID string
	UserID       string
	DisplayName  string
	Role         string
	AddedAt      string
}

// Member is a live membership of a workspace.
type Member struct {
	ID          string
	UserID      string
	DisplayName string
	RoleID      string
	RoleName    string
	RoleKey     string
	JoinedAt    string
	TeamIDs     []string
}

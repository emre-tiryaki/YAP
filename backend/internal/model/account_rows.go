package model

// AccountRow is a registered account as the login flow needs it.
type AccountRow struct {
	UserID       string
	DisplayName  string
	PasswordHash string
}

type DeviceTokenRow struct {
	ID, UserID, DeviceName, CreatedAt string
	// LastUsedAt is "" until the token is first used.
	LastUsedAt string
}

type ResetRow struct {
	UserID    string
	ExpiresAt string
	Used      bool
}

// InvitationRow is an invitation with the names the invitation page shows.
type InvitationRow struct {
	ID, WorkspaceID, WorkspaceName, InvitedByName string
	Email, RoleID, RoleName                       string
	ExpiresAt, CreatedAt                          string
	Closed                                        bool // accepted or revoked
}

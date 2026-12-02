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

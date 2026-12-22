package model

// SyncRow is one row of a synchronized table; Row holds every column except
// server_seq, with TEXT as string, INTEGER and BIGINT as numbers and NULL as nil.
type SyncRow struct {
	Table string
	Row   map[string]any
}

// SyncUser is a workspace member's public profile.
type SyncUser struct {
	ID          string
	DisplayName string
	UpdatedAt   string
}

// PullPage is one page of changes the viewer may see.
type PullPage struct {
	Rows        []SyncRow
	Users       []SyncUser
	NextCursor  int64
	More        bool
	AccessEpoch int64
}

// PushReject is a pushed row the server did not store.
type PushReject struct {
	Table  string
	PK     map[string]any
	Reason string
}

// PushResult is the outcome of one push. Cursor is the server_seq of the
// push's transaction, 0 when nothing was stored.
type PushResult struct {
	Accepted int
	Rejected []PushReject
	Cursor   int64
}

// LocalAccount is the server account a device is logged in as.
type LocalAccount struct {
	UserID    string
	Email     string
	ServerURL string
}

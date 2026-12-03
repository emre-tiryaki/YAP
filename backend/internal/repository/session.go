package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type SessionRepository struct{}

func NewSessionRepository() *SessionRepository {
	return &SessionRepository{}
}

// FirstUser returns the device's user: the account the device is logged in
// as (local_account), else the oldest user.
func (*SessionRepository) FirstUser(ctx context.Context, q database.DBTX) (model.User, error) {
	var u model.User
	err := q.QueryRowContext(ctx,
		`SELECT id, display_name FROM users
		 ORDER BY id IN (SELECT user_id FROM local_account) DESC, created_at LIMIT 1`,
	).Scan(&u.ID, &u.DisplayName)
	if err != nil {
		return model.User{}, fmt.Errorf("first user: %w", err)
	}
	return u, nil
}

func (*SessionRepository) InserUser(ctx context.Context, q database.DBTX, u model.User, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO users (id, display_name, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		u.ID, u.DisplayName, now, now,
	)
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

func (*SessionRepository) InsertWorkspace(ctx context.Context, q database.DBTX, id, kind, name, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO workspaces (id, kind, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		id, kind, name, now, now,
	)
	if err != nil {
		return fmt.Errorf("insert workspace: %w", err)
	}
	return nil
}

func (*SessionRepository) InsertMembership(ctx context.Context, q database.DBTX, id, workspaceID, userID, roleID, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO memberships (id, workspace_id, user_id, role_id, joined_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, workspaceID, userID, roleID, now, now,
	)
	if err != nil {
		return fmt.Errorf("insert membership: %w", err)
	}
	return nil
}

func (*SessionRepository) PersonalSession(ctx context.Context, q database.DBTX, u model.User) (model.Session, error) {
	s := model.Session{UserID: u.ID, DisplayName: u.DisplayName}
	var perms string
	err := q.QueryRowContext(ctx,
		`SELECT w.id, w.name, w.kind, m.id, r.id, COALESCE(r.system_key, ''), r.permissions
		 FROM workspaces w
		 JOIN memberships m ON m.workspace_id = w.id AND m.user_id = ? AND m.left_at IS NULL
		 JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id
		 WHERE w.kind = ? AND w.deleted_at IS NULL
		 LIMIT 1`,
		u.ID, model.KindPersonal,
	).Scan(&s.WorkspaceID, &s.WorkspaceName, &s.WorkspaceKind, &s.MembershipID, &s.RoleID, &s.RoleKey, &perms)
	if err != nil {
		return model.Session{}, fmt.Errorf("personal session: %w", err)
	}
	if s, err = withPermissions(s, perms); err != nil {
		return model.Session{}, err
	}
	return withTeams(ctx, q, s)
}

// SessionForWorkspace returns the user's session in a live workspace; sql.ErrNoRows
// when the workspace is unknown or deleted, or the user has no live membership.
func (*SessionRepository) SessionForWorkspace(ctx context.Context, q database.DBTX, userID, workspaceID string) (model.Session, error) {
	s := model.Session{UserID: userID}
	var perms string
	err := q.QueryRowContext(ctx,
		`SELECT u.display_name, w.id, w.name, w.kind, m.id, r.id, COALESCE(r.system_key, ''), r.permissions
		 FROM workspaces w
		 JOIN memberships m ON m.workspace_id = w.id AND m.user_id = ? AND m.left_at IS NULL
		 JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id
		 JOIN users u ON u.id = m.user_id
		 WHERE w.id = ? AND w.deleted_at IS NULL`,
		userID, workspaceID,
	).Scan(&s.DisplayName, &s.WorkspaceID, &s.WorkspaceName, &s.WorkspaceKind, &s.MembershipID, &s.RoleID, &s.RoleKey, &perms)
	if err != nil {
		return model.Session{}, fmt.Errorf("session for workspace: %w", err)
	}
	if s, err = withPermissions(s, perms); err != nil {
		return model.Session{}, err
	}
	return withTeams(ctx, q, s)
}

// withTeams loads the live teams of the session's membership.
func withTeams(ctx context.Context, q database.DBTX, s model.Session) (model.Session, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT tm.team_id FROM team_members tm
		 JOIN teams t ON t.id = tm.team_id AND t.workspace_id = tm.workspace_id AND t.deleted_at IS NULL
		 WHERE tm.membership_id = ? AND tm.workspace_id = ? AND tm.removed_at IS NULL
		 ORDER BY tm.team_id`,
		s.MembershipID, s.WorkspaceID)
	if err != nil {
		return model.Session{}, fmt.Errorf("session teams: %w", err)
	}
	defer rows.Close()
	s.TeamIDs = []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return model.Session{}, fmt.Errorf("scan team: %w", err)
		}
		s.TeamIDs = append(s.TeamIDs, id)
	}
	return s, rows.Err()
}

func withPermissions(s model.Session, perms string) (model.Session, error) {
	if err := json.Unmarshal([]byte(perms), &s.Permissions); err != nil {
		return model.Session{}, fmt.Errorf("decode permissions: %w", err)
	}
	s.Bypass = s.RoleKey == model.RoleOwner || slices.Contains(s.Permissions, model.PermAccessBypass)
	return s, nil
}

func (*SessionRepository) UserWorkspaces(ctx context.Context, q database.DBTX, userID string) ([]model.WorkspaceInfo, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT w.id, w.name, w.kind, m.id, r.id, COALESCE(r.system_key, ''), r.name, r.permissions
		 FROM workspaces w
		 JOIN memberships m ON m.workspace_id = w.id AND m.user_id = ? AND m.left_at IS NULL
		 JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id
		 WHERE w.deleted_at IS NULL
		 ORDER BY w.created_at, w.id`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("user workspaces: %w", err)
	}
	defer rows.Close()
	out := []model.WorkspaceInfo{}
	for rows.Next() {
		var w model.WorkspaceInfo
		var perms string
		if err := rows.Scan(&w.ID, &w.Name, &w.Kind, &w.MembershipID, &w.RoleID, &w.RoleKey, &w.RoleName, &perms); err != nil {
			return nil, fmt.Errorf("scan workspace: %w", err)
		}
		if err := json.Unmarshal([]byte(perms), &w.Permissions); err != nil {
			return nil, fmt.Errorf("decode permissions: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

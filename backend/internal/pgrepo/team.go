package pgrepo

import (
	"context"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type TeamRepository struct{}

func NewTeamRepository() *TeamRepository {
	return &TeamRepository{}
}

const teamColumns = `id, workspace_id, name, created_at, updated_at`

func scanTeam(r rowScanner) (model.Team, error) {
	var t model.Team
	err := r.Scan(&t.ID, &t.WorkspaceID, &t.Name, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func (*TeamRepository) List(ctx context.Context, q database.DBTX, workspaceID string) ([]model.Team, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+teamColumns+` FROM teams WHERE workspace_id = $1 AND deleted_at IS NULL ORDER BY created_at, id`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list teams: %w", err)
	}
	defer rows.Close()
	out := []model.Team{}
	for rows.Next() {
		t, err := scanTeam(rows)
		if err != nil {
			return nil, fmt.Errorf("scan team: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Get returns a live team; sql.ErrNoRows when it is unknown or deleted.
func (*TeamRepository) Get(ctx context.Context, q database.DBTX, workspaceID, id string) (model.Team, error) {
	t, err := scanTeam(q.QueryRowContext(ctx,
		`SELECT `+teamColumns+` FROM teams WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL`, workspaceID, id))
	if err != nil {
		return model.Team{}, fmt.Errorf("get team: %w", err)
	}
	return t, nil
}

func (*TeamRepository) Insert(ctx context.Context, q database.DBTX, t model.Team) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO teams (id, workspace_id, name, created_at, updated_at) VALUES ($1, $2, $3, $4, $5)`,
		t.ID, t.WorkspaceID, t.Name, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert team: %w", err)
	}
	return nil
}

func (*TeamRepository) Rename(ctx context.Context, q database.DBTX, workspaceID, id, name, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE teams SET name = $1, updated_at = $2 WHERE workspace_id = $3 AND id = $4 AND deleted_at IS NULL`,
		name, now, workspaceID, id)
	if err != nil {
		return fmt.Errorf("rename team: %w", err)
	}
	return nil
}

func (*TeamRepository) NameTaken(ctx context.Context, q database.DBTX, workspaceID, name, exceptID string) (bool, error) {
	var taken bool
	err := q.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM teams WHERE workspace_id = $1 AND name = $2 AND id <> $3 AND deleted_at IS NULL)`,
		workspaceID, name, exceptID).Scan(&taken)
	if err != nil {
		return false, fmt.Errorf("team name taken: %w", err)
	}
	return taken, nil
}

// SoftDelete deletes the team and closes its memberships and access entries.
func (*TeamRepository) SoftDelete(ctx context.Context, q database.DBTX, workspaceID, id, now string) error {
	steps := []struct{ name, query string }{
		{"team members", `UPDATE team_members SET removed_at = $1, updated_at = $1 WHERE workspace_id = $2 AND team_id = $3 AND removed_at IS NULL`},
		{"project access", `UPDATE project_access SET removed_at = $1, updated_at = $1 WHERE workspace_id = $2 AND team_id = $3 AND removed_at IS NULL`},
		{"plan access", `UPDATE plan_access SET removed_at = $1, updated_at = $1 WHERE workspace_id = $2 AND team_id = $3 AND removed_at IS NULL`},
		{"team", `UPDATE teams SET deleted_at = $1, updated_at = $1 WHERE workspace_id = $2 AND id = $3 AND deleted_at IS NULL`},
	}
	for _, s := range steps {
		if _, err := q.ExecContext(ctx, s.query, now, workspaceID, id); err != nil {
			return fmt.Errorf("delete %s: %w", s.name, err)
		}
	}
	return nil
}

// Members returns the live members of a team whose membership is live too.
func (*TeamRepository) Members(ctx context.Context, q database.DBTX, workspaceID, teamID string) ([]model.TeamMember, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT tm.membership_id, m.user_id, u.display_name, tm.role, tm.added_at
		 FROM team_members tm
		 JOIN memberships m ON m.id = tm.membership_id AND m.workspace_id = tm.workspace_id
		 JOIN users u ON u.id = m.user_id
		 WHERE tm.workspace_id = $1 AND tm.team_id = $2 AND tm.removed_at IS NULL AND m.left_at IS NULL
		 ORDER BY tm.added_at, tm.membership_id`, workspaceID, teamID)
	if err != nil {
		return nil, fmt.Errorf("list team members: %w", err)
	}
	defer rows.Close()
	out := []model.TeamMember{}
	for rows.Next() {
		var m model.TeamMember
		if err := rows.Scan(&m.MembershipID, &m.UserID, &m.DisplayName, &m.Role, &m.AddedAt); err != nil {
			return nil, fmt.Errorf("scan team member: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MembershipLive reports whether the membership belongs to the workspace and has not left.
func (*TeamRepository) MembershipLive(ctx context.Context, q database.DBTX, workspaceID, membershipID string) (bool, error) {
	var live bool
	err := q.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM memberships WHERE workspace_id = $1 AND id = $2 AND left_at IS NULL)`,
		workspaceID, membershipID).Scan(&live)
	if err != nil {
		return false, fmt.Errorf("membership live: %w", err)
	}
	return live, nil
}

// UpsertMember adds the membership to the team or changes its role there.
func (*TeamRepository) UpsertMember(ctx context.Context, q database.DBTX, workspaceID, teamID, membershipID, role, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO team_members (workspace_id, membership_id, team_id, role, added_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $5)
		 ON CONFLICT (membership_id, team_id) DO UPDATE SET
		     role = excluded.role, updated_at = excluded.updated_at,
		     added_at = CASE WHEN team_members.removed_at IS NULL THEN team_members.added_at ELSE excluded.added_at END,
		     removed_at = NULL`,
		workspaceID, membershipID, teamID, role, now)
	if err != nil {
		return fmt.Errorf("upsert team member: %w", err)
	}
	return nil
}

// RemoveMember closes the membership's row in the team and reports whether one was live.
func (*TeamRepository) RemoveMember(ctx context.Context, q database.DBTX, workspaceID, teamID, membershipID, now string) (bool, error) {
	res, err := q.ExecContext(ctx,
		`UPDATE team_members SET removed_at = $1, updated_at = $1
		 WHERE workspace_id = $2 AND team_id = $3 AND membership_id = $4 AND removed_at IS NULL`,
		now, workspaceID, teamID, membershipID)
	if err != nil {
		return false, fmt.Errorf("remove team member: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

package pgrepo

import (
	"context"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type MemberRepository struct{}

func NewMemberRepository() *MemberRepository {
	return &MemberRepository{}
}

const memberSelect = `SELECT m.id, m.user_id, u.display_name, m.role_id, r.name, COALESCE(r.system_key, ''), m.joined_at
	 FROM memberships m
	 JOIN users u ON u.id = m.user_id
	 JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id`

func scanMember(r rowScanner) (model.Member, error) {
	m := model.Member{TeamIDs: []string{}}
	err := r.Scan(&m.ID, &m.UserID, &m.DisplayName, &m.RoleID, &m.RoleName, &m.RoleKey, &m.JoinedAt)
	return m, err
}

// List returns the live members with the live teams they belong to.
func (*MemberRepository) List(ctx context.Context, q database.DBTX, workspaceID string) ([]model.Member, error) {
	rows, err := q.QueryContext(ctx,
		memberSelect+` WHERE m.workspace_id = $1 AND m.left_at IS NULL ORDER BY m.joined_at, m.id`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	defer rows.Close()
	out := []model.Member{}
	byID := map[string]int{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, fmt.Errorf("scan member: %w", err)
		}
		byID[m.ID] = len(out)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // a pooled connection cannot run two open queries inside one tx
	trows, err := q.QueryContext(ctx,
		`SELECT tm.membership_id, tm.team_id FROM team_members tm
		 JOIN teams t ON t.id = tm.team_id AND t.workspace_id = tm.workspace_id AND t.deleted_at IS NULL
		 WHERE tm.workspace_id = $1 AND tm.removed_at IS NULL ORDER BY t.created_at, t.id`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list member teams: %w", err)
	}
	defer trows.Close()
	for trows.Next() {
		var membershipID, teamID string
		if err := trows.Scan(&membershipID, &teamID); err != nil {
			return nil, fmt.Errorf("scan member team: %w", err)
		}
		if i, ok := byID[membershipID]; ok {
			out[i].TeamIDs = append(out[i].TeamIDs, teamID)
		}
	}
	return out, trows.Err()
}

// Get returns a live member; sql.ErrNoRows when unknown or left.
func (*MemberRepository) Get(ctx context.Context, q database.DBTX, workspaceID, id string) (model.Member, error) {
	m, err := scanMember(q.QueryRowContext(ctx,
		memberSelect+` WHERE m.workspace_id = $1 AND m.id = $2 AND m.left_at IS NULL`, workspaceID, id))
	if err != nil {
		return model.Member{}, fmt.Errorf("get member: %w", err)
	}
	return m, nil
}

// CountOwners returns the number of live owners. It locks their membership
// rows, so two transactions that each demote a different owner cannot both
// see "another owner is left": the second waits, then counts again.
func (*MemberRepository) CountOwners(ctx context.Context, q database.DBTX, workspaceID string) (int, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT m.id FROM memberships m
		 JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id
		 WHERE m.workspace_id = $1 AND m.left_at IS NULL AND r.system_key = 'owner'
		 FOR UPDATE OF m`, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("count owners: %w", err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("count owners: %w", err)
	}
	return n, nil
}

func (*MemberRepository) SetRole(ctx context.Context, q database.DBTX, workspaceID, id, roleID, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE memberships SET role_id = $1, updated_at = $2 WHERE workspace_id = $3 AND id = $4 AND left_at IS NULL`,
		roleID, now, workspaceID, id)
	if err != nil {
		return fmt.Errorf("set member role: %w", err)
	}
	return nil
}

// Leave ends the membership and closes its team and task assignments.
func (*MemberRepository) Leave(ctx context.Context, q database.DBTX, workspaceID, id, now string) error {
	steps := []struct{ name, query string }{
		{"team members", `UPDATE team_members SET removed_at = $1, updated_at = $1 WHERE workspace_id = $2 AND membership_id = $3 AND removed_at IS NULL`},
		{"task assignees", `UPDATE task_assignees SET removed_at = $1, updated_at = $1 WHERE workspace_id = $2 AND membership_id = $3 AND removed_at IS NULL`},
		{"membership", `UPDATE memberships SET left_at = $1, updated_at = $1 WHERE workspace_id = $2 AND id = $3 AND left_at IS NULL`},
	}
	for _, s := range steps {
		if _, err := q.ExecContext(ctx, s.query, now, workspaceID, id); err != nil {
			return fmt.Errorf("leave %s: %w", s.name, err)
		}
	}
	return nil
}

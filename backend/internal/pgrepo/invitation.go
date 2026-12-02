package pgrepo

import (
	"context"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type InvitationRepository struct{}

func NewInvitationRepository() *InvitationRepository { return &InvitationRepository{} }

var _ service.InvitationRepository = (*InvitationRepository)(nil)

func (*InvitationRepository) EmailIsMember(ctx context.Context, q database.DBTX, workspaceID, email string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM memberships m JOIN accounts a ON a.user_id = m.user_id
		 WHERE m.workspace_id = $1 AND a.email = $2 AND m.left_at IS NULL`, workspaceID, email).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("email is member: %w", err)
	}
	return n > 0, nil
}

func (*InvitationRepository) RevokeOpen(ctx context.Context, q database.DBTX, workspaceID, email, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE invitations SET revoked_at = $1 WHERE workspace_id = $2 AND email = $3
		 AND accepted_at IS NULL AND revoked_at IS NULL`, now, workspaceID, email)
	if err != nil {
		return fmt.Errorf("revoke open invitations: %w", err)
	}
	return nil
}

func (*InvitationRepository) Insert(ctx context.Context, q database.DBTX, id, workspaceID, invitedBy, email, roleID, tokenHash, expiresAt, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO invitations (id, workspace_id, invited_by, email, role_id, token_hash, expires_at, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		id, workspaceID, invitedBy, email, roleID, tokenHash, expiresAt, now)
	if err != nil {
		return fmt.Errorf("insert invitation: %w", err)
	}
	return nil
}

const invitationSelect = `SELECT i.id, i.workspace_id, w.name, u.display_name, i.email, i.role_id, r.name,
	i.expires_at, i.created_at, (i.accepted_at IS NOT NULL OR i.revoked_at IS NOT NULL)
	FROM invitations i
	JOIN workspaces w ON w.id = i.workspace_id
	JOIN memberships m ON m.id = i.invited_by AND m.workspace_id = i.workspace_id
	JOIN users u ON u.id = m.user_id
	JOIN roles r ON r.id = i.role_id AND r.workspace_id = i.workspace_id`

func scanInvitation(r rowScanner) (service.InvitationRow, error) {
	var v service.InvitationRow
	err := r.Scan(&v.ID, &v.WorkspaceID, &v.WorkspaceName, &v.InvitedByName, &v.Email, &v.RoleID, &v.RoleName,
		&v.ExpiresAt, &v.CreatedAt, &v.Closed)
	return v, err
}

func (*InvitationRepository) ListOpen(ctx context.Context, q database.DBTX, workspaceID, now string) ([]service.InvitationRow, error) {
	rows, err := q.QueryContext(ctx,
		invitationSelect+` WHERE i.workspace_id = $1 AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > $2
		 ORDER BY i.created_at, i.id`, workspaceID, now)
	if err != nil {
		return nil, fmt.Errorf("list invitations: %w", err)
	}
	defer rows.Close()
	out := []service.InvitationRow{}
	for rows.Next() {
		v, err := scanInvitation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan invitation: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (*InvitationRepository) Revoke(ctx context.Context, q database.DBTX, workspaceID, id, now string) (bool, error) {
	res, err := q.ExecContext(ctx,
		`UPDATE invitations SET revoked_at = $1 WHERE workspace_id = $2 AND id = $3
		 AND accepted_at IS NULL AND revoked_at IS NULL`, now, workspaceID, id)
	if err != nil {
		return false, fmt.Errorf("revoke invitation: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (*InvitationRepository) ByHash(ctx context.Context, q database.DBTX, tokenHash string, lock bool) (service.InvitationRow, error) {
	query := invitationSelect + ` WHERE i.token_hash = $1`
	if lock {
		query += ` FOR UPDATE OF i`
	}
	v, err := scanInvitation(q.QueryRowContext(ctx, query, tokenHash))
	if err != nil {
		return service.InvitationRow{}, fmt.Errorf("invitation by hash: %w", err)
	}
	return v, nil
}

func (*InvitationRepository) MarkAccepted(ctx context.Context, q database.DBTX, id, now string) error {
	_, err := q.ExecContext(ctx, `UPDATE invitations SET accepted_at = $1 WHERE id = $2`, now, id)
	if err != nil {
		return fmt.Errorf("mark invitation accepted: %w", err)
	}
	return nil
}

func (*InvitationRepository) AccountEmail(ctx context.Context, q database.DBTX, userID string) (string, error) {
	var email string
	if err := q.QueryRowContext(ctx, `SELECT email FROM accounts WHERE user_id = $1`, userID).Scan(&email); err != nil {
		return "", fmt.Errorf("account email: %w", err)
	}
	return email, nil
}

func (*InvitationRepository) MembershipOf(ctx context.Context, q database.DBTX, workspaceID, userID string) (string, bool, error) {
	var id string
	var left bool
	err := q.QueryRowContext(ctx,
		`SELECT id, left_at IS NOT NULL FROM memberships WHERE workspace_id = $1 AND user_id = $2`,
		workspaceID, userID).Scan(&id, &left)
	if err != nil {
		return "", false, fmt.Errorf("membership of: %w", err)
	}
	return id, left, nil
}

func (*InvitationRepository) Reactivate(ctx context.Context, q database.DBTX, id, roleID, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE memberships SET left_at = NULL, role_id = $1, updated_at = $2 WHERE id = $3`, roleID, now, id)
	if err != nil {
		return fmt.Errorf("reactivate membership: %w", err)
	}
	return nil
}

package pgrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type rowScanner interface{ Scan(dest ...any) error }

type RoleRepository struct{}

func NewRoleRepository() *RoleRepository {
	return &RoleRepository{}
}

const roleColumns = `id, workspace_id, name, COALESCE(system_key, ''), permissions, created_at, updated_at`

func scanRole(r rowScanner) (model.Role, error) {
	var role model.Role
	var perms string
	if err := r.Scan(&role.ID, &role.WorkspaceID, &role.Name, &role.SystemKey, &perms, &role.CreatedAt, &role.UpdatedAt); err != nil {
		return model.Role{}, err
	}
	if err := json.Unmarshal([]byte(perms), &role.Permissions); err != nil {
		return model.Role{}, fmt.Errorf("decode permissions: %w", err)
	}
	return role, nil
}

func (*RoleRepository) List(ctx context.Context, q database.DBTX, workspaceID string) ([]model.Role, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+roleColumns+` FROM roles WHERE workspace_id = $1 AND deleted_at IS NULL ORDER BY created_at, name`,
		workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()
	out := []model.Role{}
	for rows.Next() {
		r, err := scanRole(rows)
		if err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Get returns a live role; sql.ErrNoRows when it is unknown or deleted.
func (*RoleRepository) Get(ctx context.Context, q database.DBTX, workspaceID, id string) (model.Role, error) {
	r, err := scanRole(q.QueryRowContext(ctx,
		`SELECT `+roleColumns+` FROM roles WHERE workspace_id = $1 AND id = $2 AND deleted_at IS NULL`,
		workspaceID, id))
	if err != nil {
		return model.Role{}, fmt.Errorf("get role: %w", err)
	}
	return r, nil
}

func (*RoleRepository) Insert(ctx context.Context, q database.DBTX, r model.Role) error {
	perms, err := json.Marshal(r.Permissions)
	if err != nil {
		return err
	}
	var key any
	if r.SystemKey != "" {
		key = r.SystemKey
	}
	_, err = q.ExecContext(ctx,
		`INSERT INTO roles (id, workspace_id, name, system_key, permissions, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		r.ID, r.WorkspaceID, r.Name, key, string(perms), r.CreatedAt, r.UpdatedAt)
	if err != nil {
		return fmt.Errorf("insert role: %w", err)
	}
	return nil
}

func (*RoleRepository) Update(ctx context.Context, q database.DBTX, r model.Role) error {
	perms, err := json.Marshal(r.Permissions)
	if err != nil {
		return err
	}
	_, err = q.ExecContext(ctx,
		`UPDATE roles SET name = $1, permissions = $2, updated_at = $3 WHERE workspace_id = $4 AND id = $5`,
		r.Name, string(perms), r.UpdatedAt, r.WorkspaceID, r.ID)
	if err != nil {
		return fmt.Errorf("update role: %w", err)
	}
	return nil
}

func (*RoleRepository) SoftDelete(ctx context.Context, q database.DBTX, workspaceID, id, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE roles SET deleted_at = $1, updated_at = $2 WHERE workspace_id = $3 AND id = $4`,
		now, now, workspaceID, id)
	if err != nil {
		return fmt.Errorf("delete role: %w", err)
	}
	return nil
}

// NameTaken reports whether a live role other than exceptID has the name.
func (*RoleRepository) NameTaken(ctx context.Context, q database.DBTX, workspaceID, name, exceptID string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM roles WHERE workspace_id = $1 AND name = $2 AND id <> $3 AND deleted_at IS NULL`,
		workspaceID, name, exceptID).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("role name taken: %w", err)
	}
	return n > 0, nil
}

// MemberCount counts the live memberships that use the role. It locks the
// role row first: memberships that take the role hold a share lock on it, so
// a delete cannot pass the check while an assignment is still uncommitted.
func (*RoleRepository) MemberCount(ctx context.Context, q database.DBTX, workspaceID, id string) (int, error) {
	var locked string
	err := q.QueryRowContext(ctx,
		`SELECT id FROM roles WHERE workspace_id = $1 AND id = $2 FOR UPDATE`, workspaceID, id).Scan(&locked)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("lock role: %w", err)
	}
	var n int
	err = q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM memberships WHERE workspace_id = $1 AND role_id = $2 AND left_at IS NULL`,
		workspaceID, id).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("role member count: %w", err)
	}
	return n, nil
}

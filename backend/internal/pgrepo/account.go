// Package pgrepo holds the PostgreSQL repositories of the server. They
// implement the same service-side interfaces as package repository.
package pgrepo

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type AccountRepository struct{}

func NewAccountRepository() *AccountRepository { return &AccountRepository{} }

var _ service.AuthRepository = (*AccountRepository)(nil)

func (*AccountRepository) InsertAccount(ctx context.Context, q database.DBTX, userID, email, hash, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO accounts (user_id, email, password_hash, created_at) VALUES ($1, $2, $3, $4)`,
		userID, email, hash, now)
	if err != nil {
		return fmt.Errorf("insert account: %w", err)
	}
	return nil
}

func (*AccountRepository) InsertWorkspaceSync(ctx context.Context, q database.DBTX, workspaceID string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO workspace_sync (workspace_id) VALUES ($1)`, workspaceID)
	if err != nil {
		return fmt.Errorf("insert workspace_sync: %w", err)
	}
	return nil
}

// AccountByEmail returns sql.ErrNoRows when no account has the email.
func (*AccountRepository) AccountByEmail(ctx context.Context, q database.DBTX, email string) (service.AccountRow, error) {
	var a service.AccountRow
	err := q.QueryRowContext(ctx,
		`SELECT a.user_id, u.display_name, a.password_hash FROM accounts a JOIN users u ON u.id = a.user_id WHERE a.email = $1`,
		email).Scan(&a.UserID, &a.DisplayName, &a.PasswordHash)
	if err != nil {
		return service.AccountRow{}, fmt.Errorf("account by email: %w", err)
	}
	return a, nil
}

func (*AccountRepository) SetPasswordHash(ctx context.Context, q database.DBTX, userID, hash string) error {
	_, err := q.ExecContext(ctx, `UPDATE accounts SET password_hash = $1 WHERE user_id = $2`, hash, userID)
	if err != nil {
		return fmt.Errorf("set password hash: %w", err)
	}
	return nil
}

func (*AccountRepository) InsertDeviceToken(ctx context.Context, q database.DBTX, id, userID, tokenHash, name, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO device_tokens (id, user_id, token_hash, device_name, created_at) VALUES ($1, $2, $3, $4, $5)`,
		id, userID, tokenHash, name, now)
	if err != nil {
		return fmt.Errorf("insert device token: %w", err)
	}
	return nil
}

// DeviceTokenByHash returns an unrevoked token; sql.ErrNoRows otherwise.
func (*AccountRepository) DeviceTokenByHash(ctx context.Context, q database.DBTX, tokenHash string) (service.DeviceTokenRow, error) {
	var d service.DeviceTokenRow
	var last sql.NullString
	err := q.QueryRowContext(ctx,
		`SELECT id, user_id, device_name, created_at, last_used_at FROM device_tokens WHERE token_hash = $1 AND revoked_at IS NULL`,
		tokenHash).Scan(&d.ID, &d.UserID, &d.DeviceName, &d.CreatedAt, &last)
	if err != nil {
		return service.DeviceTokenRow{}, fmt.Errorf("device token by hash: %w", err)
	}
	d.LastUsedAt = last.String
	return d, nil
}

func (*AccountRepository) TouchDeviceToken(ctx context.Context, q database.DBTX, id, now string) error {
	_, err := q.ExecContext(ctx, `UPDATE device_tokens SET last_used_at = $1 WHERE id = $2`, now, id)
	if err != nil {
		return fmt.Errorf("touch device token: %w", err)
	}
	return nil
}

// RevokeDeviceToken revokes one of the user's live tokens and reports whether it existed.
func (*AccountRepository) RevokeDeviceToken(ctx context.Context, q database.DBTX, userID, id, now string) (bool, error) {
	res, err := q.ExecContext(ctx,
		`UPDATE device_tokens SET revoked_at = $1 WHERE id = $2 AND user_id = $3 AND revoked_at IS NULL`,
		now, id, userID)
	if err != nil {
		return false, fmt.Errorf("revoke device token: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (*AccountRepository) RevokeAllDeviceTokens(ctx context.Context, q database.DBTX, userID, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE device_tokens SET revoked_at = $1 WHERE user_id = $2 AND revoked_at IS NULL`, now, userID)
	if err != nil {
		return fmt.Errorf("revoke all device tokens: %w", err)
	}
	return nil
}

func (*AccountRepository) ListDeviceTokens(ctx context.Context, q database.DBTX, userID string) ([]service.DeviceTokenRow, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, user_id, device_name, created_at, last_used_at FROM device_tokens
		 WHERE user_id = $1 AND revoked_at IS NULL ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list device tokens: %w", err)
	}
	defer rows.Close()
	out := []service.DeviceTokenRow{}
	for rows.Next() {
		var d service.DeviceTokenRow
		var last sql.NullString
		if err := rows.Scan(&d.ID, &d.UserID, &d.DeviceName, &d.CreatedAt, &last); err != nil {
			return nil, fmt.Errorf("scan device token: %w", err)
		}
		d.LastUsedAt = last.String
		out = append(out, d)
	}
	return out, rows.Err()
}

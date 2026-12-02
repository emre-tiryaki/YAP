package pgrepo

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

func (*AccountRepository) InsertPasswordReset(ctx context.Context, q database.DBTX, tokenHash, userID, expiresAt string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO password_resets (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		tokenHash, userID, expiresAt)
	if err != nil {
		return fmt.Errorf("insert password reset: %w", err)
	}
	return nil
}

// PasswordResetByHash locks the row; sql.ErrNoRows when the token is unknown.
func (*AccountRepository) PasswordResetByHash(ctx context.Context, q database.DBTX, tokenHash string) (service.ResetRow, error) {
	var r service.ResetRow
	var used sql.NullString
	err := q.QueryRowContext(ctx,
		`SELECT user_id, expires_at, used_at FROM password_resets WHERE token_hash = $1 FOR UPDATE`,
		tokenHash).Scan(&r.UserID, &r.ExpiresAt, &used)
	if err != nil {
		return service.ResetRow{}, fmt.Errorf("password reset by hash: %w", err)
	}
	r.Used = used.Valid
	return r, nil
}

func (*AccountRepository) MarkResetUsed(ctx context.Context, q database.DBTX, tokenHash, now string) error {
	_, err := q.ExecContext(ctx, `UPDATE password_resets SET used_at = $1 WHERE token_hash = $2`, now, tokenHash)
	if err != nil {
		return fmt.Errorf("mark reset used: %w", err)
	}
	return nil
}

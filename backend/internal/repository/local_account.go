package repository

import (
	"context"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// LocalAccountRepository stores which server account the device belongs to.
type LocalAccountRepository struct{}

func NewLocalAccountRepository() *LocalAccountRepository {
	return &LocalAccountRepository{}
}

// Get returns sql.ErrNoRows (wrapped) while the device has no account.
func (*LocalAccountRepository) Get(ctx context.Context, q database.DBTX) (model.LocalAccount, error) {
	var a model.LocalAccount
	err := q.QueryRowContext(ctx, `SELECT user_id, email, server_url FROM local_account`).Scan(&a.UserID, &a.Email, &a.ServerURL)
	if err != nil {
		return model.LocalAccount{}, fmt.Errorf("local account: %w", err)
	}
	return a, nil
}

// Adopt makes a the device's account: the old personal workspace is
// soft-deleted first (so its change is not queued for the new account) and
// the outbox and its rejections, which belong to the old workspace, are cleared.
func (*LocalAccountRepository) Adopt(ctx context.Context, q database.DBTX, oldWorkspaceID string, a model.LocalAccount, now string) error {
	for _, st := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE workspaces SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, []any{now, now, oldWorkspaceID}},
		{`INSERT INTO local_account (id, user_id, email, server_url) VALUES (1, ?, ?, ?)
		  ON CONFLICT (id) DO UPDATE SET user_id = excluded.user_id, email = excluded.email, server_url = excluded.server_url`,
			[]any{a.UserID, a.Email, a.ServerURL}},
		{`DELETE FROM sync_outbox`, nil},
		{`DELETE FROM sync_rejected`, nil},
	} {
		if _, err := q.ExecContext(ctx, st.sql, st.args...); err != nil {
			return fmt.Errorf("adopt account: %w", err)
		}
	}
	return nil
}

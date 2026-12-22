package service

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
)

type purgeRepository interface {
	PurgeOld(ctx context.Context, tx database.DBTX, cutoff string) error
}

// LocalPurgeService deletes old soft-deleted rows from the local database.
type LocalPurgeService struct {
	db   *sql.DB
	repo purgeRepository
}

func NewLocalPurgeService(db *sql.DB, repo purgeRepository) *LocalPurgeService {
	return &LocalPurgeService{db: db, repo: repo}
}

// Purge deletes what was deleted more than 30 days before now, in every
// workspace. sync_apply stays on so the deletes can never reach the outbox.
func (s *LocalPurgeService) Purge(ctx context.Context, now time.Time) error {
	cutoff := now.Add(-purgeAfter).UTC().Format(time.RFC3339)
	return database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE sync_apply SET active = 1`); err != nil {
			return err
		}
		if err := s.repo.PurgeOld(ctx, tx, cutoff); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE sync_apply SET active = 0`)
		return err
	})
}

// Run purges at start and then every 24 hours until ctx ends.
func (s *LocalPurgeService) Run(ctx context.Context) {
	tick := time.NewTicker(24 * time.Hour)
	defer tick.Stop()
	for {
		if err := s.Purge(ctx, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("local purge", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

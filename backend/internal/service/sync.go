package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

const (
	maxPullLimit = 1000
	maxPushRows  = 1000
	purgeAfter   = 30 * 24 * time.Hour
)

type SyncRepository interface {
	Pull(ctx context.Context, q database.DBTX, workspaceID string, v model.Viewer, since int64, limit int) (model.PullPage, error)
	PurgedBefore(ctx context.Context, q database.DBTX, workspaceID string) (int64, error)
	Push(ctx context.Context, tx *sql.Tx, s model.Session, rows []model.SyncRow) (model.PushResult, error)
	PurgeWorkspaces(ctx context.Context, q database.DBTX) ([]string, error)
	PurgeWorkspace(ctx context.Context, tx *sql.Tx, workspaceID, cutoff string) error
}

// SyncService serves the server side of synchronization.
type SyncService struct {
	db   *sql.DB
	repo SyncRepository
}

func NewSyncService(db *sql.DB, repo SyncRepository) *SyncService {
	return &SyncService{db: db, repo: repo}
}

// Pull returns the visible changes after the cursor since. A limit outside
// 1..1000 means 1000.
func (s *SyncService) Pull(ctx context.Context, sess model.Session, since int64, limit int) (model.PullPage, error) {
	if since < 0 {
		return model.PullPage{}, fmt.Errorf("%w: since", ErrInvalidInput)
	}
	if limit < 1 || limit > maxPullLimit {
		limit = maxPullLimit
	}
	// One snapshot, so the rows, the epoch and the watermark agree.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return model.PullPage{}, fmt.Errorf("begin pull: %w", err)
	}
	defer tx.Rollback()
	purged, err := s.repo.PurgedBefore(ctx, tx, sess.WorkspaceID)
	if err != nil {
		return model.PullPage{}, err
	}
	if since > 0 && since < purged {
		return model.PullPage{}, ErrResyncRequired
	}
	return s.repo.Pull(ctx, tx, sess.WorkspaceID, sess.Viewer(), since, limit)
}

// Push stores rows of a personal workspace; only its owner may push.
func (s *SyncService) Push(ctx context.Context, sess model.Session, rows []model.SyncRow) (model.PushResult, error) {
	if sess.WorkspaceKind != model.KindPersonal || sess.RoleKey != model.RoleOwner {
		return model.PushResult{}, ErrForbidden
	}
	if len(rows) > maxPushRows {
		return model.PushResult{}, fmt.Errorf("%w: too many rows", ErrInvalidInput)
	}
	var res model.PushResult
	err := database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		res, err = s.repo.Push(ctx, tx, sess, rows)
		return err
	})
	return res, err
}

// Purge physically deletes tasks, comments and link rows that were deleted
// more than 30 days before now, and moves each workspace's watermark.
// shortcut: v1 purges tasks, comments and link rows only; parents stay soft-deleted
func (s *SyncService) Purge(ctx context.Context, now time.Time) error {
	cutoff := now.Add(-purgeAfter).UTC().Format(time.RFC3339)
	ids, err := s.repo.PurgeWorkspaces(ctx, s.db)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		err := database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
			return s.repo.PurgeWorkspace(ctx, tx, id, cutoff)
		})
		if err != nil {
			slog.Error("purge workspace", "workspace", id, "error", err)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

package repository

import (
	"context"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
)

type PurgeRepository struct{}

func NewPurgeRepository() *PurgeRepository { return &PurgeRepository{} }

// PurgeOld physically deletes rows soft-deleted before cutoff, with the scope
// of the server purge (tasks, comments, link rows) plus the local-only rows
// that hang on a purged task. Parents other than tasks stay soft-deleted.
func (*PurgeRepository) PurgeOld(ctx context.Context, tx database.DBTX, cutoff string) error {
	exec := func(q string, args ...any) error {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("purge: %w", err)
		}
		return nil
	}
	for _, t := range []string{"task_labels", "task_relations", "project_access", "plan_access", "task_resources"} {
		if err := exec(`DELETE FROM `+t+` WHERE removed_at < ?`, cutoff); err != nil {
			return err
		}
	}
	if err := exec(`DELETE FROM task_comments WHERE deleted_at < ?`, cutoff); err != nil {
		return err
	}
	// A task with a child that stays cannot go (the child's foreign key).
	if err := exec(`CREATE TEMP TABLE IF NOT EXISTS purge_tasks (id TEXT PRIMARY KEY)`); err != nil {
		return err
	}
	if err := exec(`DELETE FROM purge_tasks`); err != nil {
		return err
	}
	err := exec(`WITH RECURSIVE blocked(id) AS (
			SELECT parent_id FROM tasks WHERE parent_id IS NOT NULL AND (deleted_at IS NULL OR deleted_at >= ?1)
			UNION
			SELECT t.parent_id FROM tasks t JOIN blocked b ON t.id = b.id WHERE t.parent_id IS NOT NULL
		)
		INSERT INTO purge_tasks SELECT id FROM tasks WHERE deleted_at < ?1 AND id NOT IN (SELECT id FROM blocked)`, cutoff)
	if err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM task_assignees WHERE task_id IN purge_tasks`,
		`DELETE FROM task_labels WHERE task_id IN purge_tasks`,
		`DELETE FROM task_comments WHERE task_id IN purge_tasks`,
		`DELETE FROM task_events WHERE task_id IN purge_tasks`,
		`DELETE FROM task_resources WHERE task_id IN purge_tasks`,
		`DELETE FROM task_relations WHERE task_id IN purge_tasks OR related_task_id IN purge_tasks`,
		`UPDATE resource_events SET task_id = NULL WHERE task_id IN purge_tasks`,
		`DELETE FROM tasks WHERE id IN purge_tasks`,
		`DELETE FROM purge_tasks`,
	} {
		if err := exec(q); err != nil {
			return err
		}
	}
	return nil
}

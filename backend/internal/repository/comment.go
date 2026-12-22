package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type CommentRepository struct{}

func NewCommentRepository() *CommentRepository {
	return &CommentRepository{}
}

func (*CommentRepository) Insert(ctx context.Context, q database.DBTX, c model.Comment, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO task_comments (id, workspace_id, task_id, author_id, body, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.WorkspaceID, c.TaskID, c.AuthorID, c.Body, now, now,
	)
	if err != nil {
		return fmt.Errorf("insert comment: %w", err)
	}
	return nil
}

const selectComment = `SELECT c.id, c.task_id, c.author_id, u.display_name, c.body, c.created_at, c.updated_at
	 FROM task_comments c
	 JOIN memberships m ON m.id = c.author_id AND m.workspace_id = c.workspace_id
	 JOIN users u ON u.id = m.user_id`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanComment(row rowScanner, workspaceID string) (model.Comment, error) {
	c := model.Comment{WorkspaceID: workspaceID}
	var createdAt, updatedAt string
	if err := row.Scan(&c.ID, &c.TaskID, &c.AuthorID, &c.AuthorName, &c.Body, &createdAt, &updatedAt); err != nil {
		return model.Comment{}, err
	}
	var err error
	if c.CreatedAt, err = time.Parse(time.RFC3339, createdAt); err != nil {
		return model.Comment{}, fmt.Errorf("parse created_at: %w", err)
	}
	if c.UpdatedAt, err = time.Parse(time.RFC3339, updatedAt); err != nil {
		return model.Comment{}, fmt.Errorf("parse updated_at: %w", err)
	}
	return c, nil
}

// ListByTask returns the non-deleted comments of a task, oldest first.
func (*CommentRepository) ListByTask(ctx context.Context, q database.DBTX, workspaceID, taskID string, v model.Viewer) ([]model.Comment, error) {
	rows, err := q.QueryContext(ctx,
		selectComment+`
		 JOIN tasks t ON t.id = c.task_id AND t.workspace_id = c.workspace_id
		 JOIN plans pl ON pl.id = t.plan_id AND pl.workspace_id = t.workspace_id
		 JOIN projects p ON p.id = pl.project_id AND p.workspace_id = pl.workspace_id
		 WHERE c.workspace_id = ? AND c.task_id = ? AND c.deleted_at IS NULL
		   AND `+visiblePlan("pl", "p")+`
		 ORDER BY c.created_at, c.id`,
		append([]any{workspaceID, taskID}, planArgs(v)...)...,
	)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	defer rows.Close()

	comments := []model.Comment{}
	for rows.Next() {
		c, err := scanComment(rows, workspaceID)
		if err != nil {
			return nil, fmt.Errorf("scan comment: %w", err)
		}
		comments = append(comments, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	return comments, nil
}

// Get returns a non-deleted comment whose task is not deleted either.
func (*CommentRepository) Get(ctx context.Context, q database.DBTX, workspaceID, commentID string, v model.Viewer) (model.Comment, error) {
	row := q.QueryRowContext(ctx,
		selectComment+`
		 JOIN tasks t ON t.id = c.task_id AND t.workspace_id = c.workspace_id
		 JOIN plans pl ON pl.id = t.plan_id AND pl.workspace_id = t.workspace_id
		 JOIN projects p ON p.id = pl.project_id AND p.workspace_id = pl.workspace_id
		 WHERE c.id = ? AND c.workspace_id = ? AND c.deleted_at IS NULL AND t.deleted_at IS NULL
		   AND `+visiblePlan("pl", "p"),
		append([]any{commentID, workspaceID}, planArgs(v)...)...,
	)
	c, err := scanComment(row, workspaceID)
	if err != nil {
		return model.Comment{}, fmt.Errorf("get comment: %w", err)
	}
	return c, nil
}

func (*CommentRepository) UpdateBody(ctx context.Context, q database.DBTX, workspaceID, commentID, body, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE task_comments SET body = ?, updated_at = ?
		 WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL`,
		body, now, commentID, workspaceID,
	)
	if err != nil {
		return fmt.Errorf("update comment: %w", err)
	}
	return nil
}

func (*CommentRepository) SoftDelete(ctx context.Context, q database.DBTX, workspaceID, commentID, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE task_comments SET deleted_at = ?, updated_at = ?
		 WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL`,
		now, now, commentID, workspaceID,
	)
	if err != nil {
		return fmt.Errorf("delete comment: %w", err)
	}
	return nil
}

// ListRecentByOthers returns the live comments of live tasks in the workspace
// that were written by someone other than the member at or after since,
// oldest first.
func (*CommentRepository) ListRecentByOthers(ctx context.Context, q database.DBTX, workspaceID, membershipID, since string, limit int, v model.Viewer) ([]model.RecentComment, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT c.id, c.task_id, c.author_id, u.display_name, c.body, c.created_at, c.updated_at,
			t.title, t.project_id, t.plan_id, COALESCE(t.parent_id, '')
		 FROM task_comments c
		 JOIN memberships m ON m.id = c.author_id AND m.workspace_id = c.workspace_id
		 JOIN users u ON u.id = m.user_id
		 JOIN tasks t ON t.id = c.task_id AND t.workspace_id = c.workspace_id
		 JOIN projects p ON p.id = t.project_id AND p.workspace_id = t.workspace_id
		 JOIN plans pl ON pl.id = t.plan_id AND pl.workspace_id = t.workspace_id
		 WHERE c.workspace_id = ? AND c.author_id <> ? AND c.created_at >= ?
		   AND c.deleted_at IS NULL AND t.deleted_at IS NULL
		   AND p.deleted_at IS NULL AND pl.deleted_at IS NULL
		   AND `+visiblePlan("pl", "p")+`
		 ORDER BY c.created_at, c.id
		 LIMIT ?`,
		append(append([]any{workspaceID, membershipID, since}, planArgs(v)...), limit)...,
	)
	if err != nil {
		return nil, fmt.Errorf("list recent comments: %w", err)
	}
	defer rows.Close()

	comments := []model.RecentComment{}
	for rows.Next() {
		rc := model.RecentComment{Comment: model.Comment{WorkspaceID: workspaceID}}
		var createdAt, updatedAt string
		if err := rows.Scan(&rc.ID, &rc.TaskID, &rc.AuthorID, &rc.AuthorName, &rc.Body, &createdAt, &updatedAt,
			&rc.TaskTitle, &rc.ProjectID, &rc.PlanID, &rc.ParentID); err != nil {
			return nil, fmt.Errorf("scan recent comment: %w", err)
		}
		if rc.CreatedAt, err = time.Parse(time.RFC3339, createdAt); err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		if rc.UpdatedAt, err = time.Parse(time.RFC3339, updatedAt); err != nil {
			return nil, fmt.Errorf("parse updated_at: %w", err)
		}
		comments = append(comments, rc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list recent comments: %w", err)
	}
	return comments, nil
}

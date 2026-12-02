package pgrepo

import (
	"context"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type LabelRepository struct{}

func NewLabelRepository() *LabelRepository {
	return &LabelRepository{}
}

// List returns the live labels of a project in display order.
func (*LabelRepository) List(ctx context.Context, q database.DBTX, workspaceID, projectID string, v model.Viewer) ([]model.Label, error) {
	var a args
	rows, err := a.query(ctx, q,
		`SELECT l.id, l.name, l.color, l.position FROM labels l
		 JOIN projects p ON p.id = l.project_id AND p.workspace_id = l.workspace_id
		 WHERE l.workspace_id = `+a.add(workspaceID)+` AND l.project_id = `+a.add(projectID)+` AND l.deleted_at IS NULL AND `+a.visibleProject("p", v)+`
		 ORDER BY l.position, l.id`,
	)
	if err != nil {
		return nil, fmt.Errorf("list labels: %w", err)
	}
	defer rows.Close()

	labels := []model.Label{}
	for rows.Next() {
		l := model.Label{WorkspaceID: workspaceID, ProjectID: projectID}
		if err := rows.Scan(&l.ID, &l.Name, &l.Color, &l.Position); err != nil {
			return nil, fmt.Errorf("scan label: %w", err)
		}
		labels = append(labels, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list labels: %w", err)
	}
	return labels, nil
}

func (*LabelRepository) Insert(ctx context.Context, q database.DBTX, l model.Label, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO labels (id, workspace_id, project_id, name, color, position, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		l.ID, l.WorkspaceID, l.ProjectID, l.Name, l.Color, l.Position, now, now,
	)
	if err != nil {
		return fmt.Errorf("insert label: %w", err)
	}
	return nil
}

// Get returns a live label.
func (*LabelRepository) Get(ctx context.Context, q database.DBTX, workspaceID, labelID string, v model.Viewer) (model.Label, error) {
	l := model.Label{ID: labelID, WorkspaceID: workspaceID}
	var a args
	err := a.queryRow(ctx, q,
		`SELECT l.project_id, l.name, l.color, l.position FROM labels l
		 JOIN projects p ON p.id = l.project_id AND p.workspace_id = l.workspace_id
		 WHERE l.id = `+a.add(labelID)+` AND l.workspace_id = `+a.add(workspaceID)+` AND l.deleted_at IS NULL AND `+a.visibleProject("p", v),
	).Scan(&l.ProjectID, &l.Name, &l.Color, &l.Position)
	if err != nil {
		return model.Label{}, fmt.Errorf("get label: %w", err)
	}
	return l, nil
}

// LastPosition returns the highest label position of the project, or "".
func (*LabelRepository) LastPosition(ctx context.Context, q database.DBTX, workspaceID, projectID string) (string, error) {
	var pos string
	err := q.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position), '') FROM labels
		 WHERE workspace_id = $1 AND project_id = $2 AND deleted_at IS NULL`,
		workspaceID, projectID,
	).Scan(&pos)
	if err != nil {
		return "", fmt.Errorf("last label position: %w", err)
	}
	return pos, nil
}

// NameTaken reports whether another live label of the project has the name.
func (*LabelRepository) NameTaken(ctx context.Context, q database.DBTX, workspaceID, projectID, name, excludeLabelID string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM labels
		 WHERE workspace_id = $1 AND project_id = $2 AND name = $3 AND id <> $4 AND deleted_at IS NULL`,
		workspaceID, projectID, name, excludeLabelID,
	).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("label name taken: %w", err)
	}
	return n > 0, nil
}

func (*LabelRepository) Update(ctx context.Context, q database.DBTX, workspaceID, labelID, name, color, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE labels SET name = $1, color = $2, updated_at = $3
		 WHERE id = $4 AND workspace_id = $5 AND deleted_at IS NULL`,
		name, color, now, labelID, workspaceID,
	)
	if err != nil {
		return fmt.Errorf("update label: %w", err)
	}
	return nil
}

// SoftDelete marks the label deleted and removes it from every task, so each
// affected row carries its own deletion record.
func (*LabelRepository) SoftDelete(ctx context.Context, q database.DBTX, workspaceID, labelID, now string) error {
	if _, err := q.ExecContext(ctx,
		`UPDATE task_labels SET removed_at = $1, updated_at = $1
		 WHERE workspace_id = $2 AND label_id = $3 AND removed_at IS NULL`,
		now, workspaceID, labelID,
	); err != nil {
		return fmt.Errorf("remove label from tasks: %w", err)
	}
	if _, err := q.ExecContext(ctx,
		`UPDATE labels SET deleted_at = $1, updated_at = $1
		 WHERE id = $2 AND workspace_id = $3 AND deleted_at IS NULL`,
		now, labelID, workspaceID,
	); err != nil {
		return fmt.Errorf("delete label: %w", err)
	}
	return nil
}

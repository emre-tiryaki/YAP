package pgrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// Matching is case-insensitive through lower(); needle must already be
// folded with database.Fold. strpos is used instead of LIKE so the needle
// needs no escaping. Name matches that start with the needle come first, then
// shorter names.
// shortcut: lower() does not fold accents; use unaccent if users need it
const fold = "lower"

type SearchRepository struct{}

func NewSearchRepository() *SearchRepository {
	return &SearchRepository{}
}

func (*SearchRepository) SearchProjects(ctx context.Context, q database.DBTX, workspaceID, needle string, limit int, v model.Viewer) ([]model.SearchProject, error) {
	var a args
	rows, err := a.query(ctx, q,
		`SELECT p.id, p.name, COALESCE(p.icon, '')
		 FROM projects p
		 WHERE p.workspace_id = `+a.add(workspaceID)+` AND p.deleted_at IS NULL
		   AND strpos(`+fold+`(p.name), `+a.add(needle)+`) > 0
		   AND `+a.visibleProject("p", v)+`
		 ORDER BY strpos(`+fold+`(p.name), `+a.add(needle)+`) <> 1, length(p.name), p.name, p.id
		 LIMIT `+a.add(limit),
	)
	if err != nil {
		return nil, fmt.Errorf("search projects: %w", err)
	}
	return scanAll(rows, "search projects", func(r *sql.Rows) (model.SearchProject, error) {
		var p model.SearchProject
		err := r.Scan(&p.ID, &p.Name, &p.Icon)
		return p, err
	})
}

func (*SearchRepository) SearchPlans(ctx context.Context, q database.DBTX, workspaceID, needle string, limit int, v model.Viewer) ([]model.SearchPlan, error) {
	var a args
	rows, err := a.query(ctx, q,
		`SELECT pl.id, pl.project_id, p.name, pl.name, COALESCE(pl.icon, '')
		 FROM plans pl
		 JOIN projects p ON p.id = pl.project_id AND p.workspace_id = pl.workspace_id
		 WHERE pl.workspace_id = `+a.add(workspaceID)+` AND pl.deleted_at IS NULL AND p.deleted_at IS NULL
		   AND strpos(`+fold+`(pl.name), `+a.add(needle)+`) > 0
		   AND `+a.visiblePlan("pl", "p", v)+`
		 ORDER BY strpos(`+fold+`(pl.name), `+a.add(needle)+`) <> 1, length(pl.name), pl.name, pl.id
		 LIMIT `+a.add(limit),
	)
	if err != nil {
		return nil, fmt.Errorf("search plans: %w", err)
	}
	return scanAll(rows, "search plans", func(r *sql.Rows) (model.SearchPlan, error) {
		var p model.SearchPlan
		err := r.Scan(&p.ID, &p.ProjectID, &p.ProjectName, &p.Name, &p.Icon)
		return p, err
	})
}

// SearchTasks matches task titles and descriptions; title matches rank first.
func (*SearchRepository) SearchTasks(ctx context.Context, q database.DBTX, workspaceID, needle string, limit int, v model.Viewer) ([]model.SearchTask, error) {
	var a args
	rows, err := a.query(ctx, q,
		`SELECT t.id, t.project_id, p.name, t.plan_id, pl.name,
		        COALESCE(t.parent_id, ''), t.title, t.completed_at IS NOT NULL
		 FROM tasks t
		 JOIN projects p ON p.id = t.project_id AND p.workspace_id = t.workspace_id
		 JOIN plans pl ON pl.id = t.plan_id AND pl.project_id = t.project_id
		 LEFT JOIN tasks parent ON parent.id = t.parent_id
		 WHERE t.workspace_id = `+a.add(workspaceID)+` AND t.deleted_at IS NULL
		   AND p.deleted_at IS NULL AND pl.deleted_at IS NULL
		   AND (t.parent_id IS NULL OR parent.deleted_at IS NULL)
		   AND (strpos(`+fold+`(t.title), `+a.add(needle)+`) > 0
		        OR strpos(`+fold+`(COALESCE(t.description, '')), `+a.add(needle)+`) > 0)
		   AND `+a.visiblePlan("pl", "p", v)+`
		 ORDER BY strpos(`+fold+`(t.title), `+a.add(needle)+`) = 0, strpos(`+fold+`(t.title), `+a.add(needle)+`) <> 1,
		          t.completed_at IS NOT NULL, length(t.title), t.title, t.id
		 LIMIT `+a.add(limit),
	)
	if err != nil {
		return nil, fmt.Errorf("search tasks: %w", err)
	}
	return scanAll(rows, "search tasks", func(r *sql.Rows) (model.SearchTask, error) {
		var t model.SearchTask
		err := r.Scan(&t.ID, &t.ProjectID, &t.ProjectName, &t.PlanID, &t.PlanName,
			&t.ParentID, &t.Title, &t.Done)
		return t, err
	})
}

// TaskByKey finds the live task with the given project identifier and number.
func (*SearchRepository) TaskByKey(ctx context.Context, q database.DBTX, workspaceID, identifier string, number int, v model.Viewer) (model.SearchTask, bool, error) {
	var t model.SearchTask
	var a args
	err := a.queryRow(ctx, q,
		`SELECT t.id, t.project_id, p.name, t.plan_id, pl.name,
		        COALESCE(t.parent_id, ''), t.title, t.completed_at IS NOT NULL
		 FROM tasks t
		 JOIN projects p ON p.id = t.project_id AND p.workspace_id = t.workspace_id
		 JOIN plans pl ON pl.id = t.plan_id AND pl.project_id = t.project_id
		 LEFT JOIN tasks parent ON parent.id = t.parent_id
		 WHERE t.workspace_id = `+a.add(workspaceID)+` AND p.identifier = `+a.add(identifier)+` AND t.number = `+a.add(number)+`
		   AND t.deleted_at IS NULL AND p.deleted_at IS NULL AND pl.deleted_at IS NULL
		   AND (t.parent_id IS NULL OR parent.deleted_at IS NULL)
		   AND `+a.visiblePlan("pl", "p", v),
	).Scan(&t.ID, &t.ProjectID, &t.ProjectName, &t.PlanID, &t.PlanName, &t.ParentID, &t.Title, &t.Done)
	if errors.Is(err, sql.ErrNoRows) {
		return model.SearchTask{}, false, nil
	}
	if err != nil {
		return model.SearchTask{}, false, fmt.Errorf("task by key: %w", err)
	}
	return t, true, nil
}

// SearchResources finds nothing: the server has no resources table (resources stay on the local app).
func (*SearchRepository) SearchResources(ctx context.Context, q database.DBTX, workspaceID, needle string, limit int) ([]model.SearchResource, error) {
	return []model.SearchResource{}, nil
}

func scanAll[T any](rows *sql.Rows, op string, scan func(*sql.Rows) (T, error)) ([]T, error) {
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("%s: scan: %w", op, err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	return out, nil
}

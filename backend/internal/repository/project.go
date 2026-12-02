package repository

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type ProjectRepository struct{}

func NewProjectRepository() *ProjectRepository {
	return &ProjectRepository{}
}

func (*ProjectRepository) List(ctx context.Context, q database.DBTX, workspaceID string, v model.Viewer) ([]model.Project, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT p.id, p.name, p.description, p.icon, COALESCE(p.identifier, ''), p.restricted,
			(SELECT COUNT(*) FROM tasks t
				WHERE t.project_id = p.id
				AND t.workspace_id = p.workspace_id
				AND t.deleted_at IS NULL),
			(SELECT COUNT(*) FROM tasks t
				WHERE t.project_id = p.id
				AND t.workspace_id = p.workspace_id
				AND t.deleted_at IS NULL
				AND t.completed_at IS NOT NULL)
		 FROM projects p
		 WHERE p.workspace_id = ? AND p.deleted_at IS NULL AND p.archived_at IS NULL
		   AND `+visibleProject("p")+`
		 ORDER BY p.created_at DESC, p.id DESC`,
		append([]any{workspaceID}, viewerArgs(v)...)...,
	)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	defer rows.Close()

	projects := []model.Project{}
	for rows.Next() {
		p := model.Project{WorkspaceID: workspaceID}
		var description, icon sql.NullString
		if err := rows.Scan(&p.ID, &p.Name, &description, &icon, &p.Identifier, &p.Restricted, &p.TaskCount, &p.DoneCount); err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		p.Description = description.String
		p.Icon = icon.String
		projects = append(projects, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}

func (*ProjectRepository) Insert(ctx context.Context, q database.DBTX, p model.Project, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO projects (id, workspace_id, name, description, icon, identifier, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.WorkspaceID, p.Name, nullIfEmpty(p.Description), nullIfEmpty(p.Icon), nullIfEmpty(p.Identifier), now, now,
	)
	if err != nil {
		return fmt.Errorf("insert project: %w", err)
	}
	return nil
}

// Identifiers returns the identifiers of the workspace's live projects.
func (*ProjectRepository) Identifiers(ctx context.Context, q database.DBTX, workspaceID string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT identifier FROM projects
		 WHERE workspace_id = ? AND deleted_at IS NULL AND identifier IS NOT NULL`,
		workspaceID,
	)
	if err != nil {
		return nil, fmt.Errorf("list identifiers: %w", err)
	}
	defer rows.Close()

	taken := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan identifier: %w", err)
		}
		taken[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list identifiers: %w", err)
	}
	return taken, nil
}

// IdentifierTaken reports whether another live project of the workspace
// already uses the identifier.
func (*ProjectRepository) IdentifierTaken(ctx context.Context, q database.DBTX, workspaceID, identifier, excludeProjectID string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM projects
		 WHERE workspace_id = ? AND identifier = ? AND id <> ? AND deleted_at IS NULL`,
		workspaceID, identifier, excludeProjectID,
	).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("identifier taken: %w", err)
	}
	return n > 0, nil
}

func (*ProjectRepository) InsertPlan(ctx context.Context, q database.DBTX, p model.Plan, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO plans (id, workspace_id, project_id, team_id, name, description, icon, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.WorkspaceID, p.ProjectID, nullIfEmpty(p.TeamID), p.Name, nullIfEmpty(p.Description), nullIfEmpty(p.Icon), now, now,
	)
	if err != nil {
		return fmt.Errorf("insert plan: %w", err)
	}
	return nil
}

func (*ProjectRepository) InsertStatus(ctx context.Context, q database.DBTX, s model.Status, now string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO statuses (id, workspace_id, plan_id, title, description, color, category, position, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, s.WorkspaceID, s.PlanID, s.Title, nullIfEmpty(s.Description), s.Color, string(s.Category), s.Position, now,
	)
	if err != nil {
		return fmt.Errorf("insert status: %w", err)
	}
	return nil
}

func (*ProjectRepository) Name(ctx context.Context, q database.DBTX, workspaceID, projectID string, v model.Viewer) (string, error) {
	var name string
	err := q.QueryRowContext(ctx,
		`SELECT p.name FROM projects p
		 WHERE p.id = ? AND p.workspace_id = ? AND p.deleted_at IS NULL AND `+visibleProject("p"),
		append([]any{projectID, workspaceID}, viewerArgs(v)...)...,
	).Scan(&name)
	if err != nil {
		return "", fmt.Errorf("project name: %w", err)
	}
	return name, nil
}

func (*ProjectRepository) DefaultPlanID(ctx context.Context, q database.DBTX, workspaceID, projectID string, v model.Viewer) (string, error) {
	var id string
	err := q.QueryRowContext(ctx,
		`SELECT pl.id FROM plans pl
		 JOIN projects p ON p.id = pl.project_id AND p.workspace_id = pl.workspace_id
		 WHERE pl.workspace_id = ? AND pl.project_id = ? AND pl.team_id IS NULL
		   AND pl.deleted_at IS NULL AND pl.archived_at IS NULL
		   AND `+visiblePlan("pl", "p")+`
		 ORDER BY pl.created_at, pl.id
		 LIMIT 1`,
		append([]any{workspaceID, projectID}, planArgs(v)...)...,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("default plan: %w", err)
	}
	return id, nil
}

func (*ProjectRepository) PlanID(ctx context.Context, q database.DBTX, workspaceID, projectID, planID string, v model.Viewer) (string, error) {
	var id string
	err := q.QueryRowContext(ctx,
		`SELECT pl.id FROM plans pl
		 JOIN projects p ON p.id = pl.project_id AND p.workspace_id = pl.workspace_id
		 WHERE pl.id = ? AND pl.workspace_id = ? AND pl.project_id = ?
		   AND pl.deleted_at IS NULL AND pl.archived_at IS NULL
		   AND `+visiblePlan("pl", "p"),
		append([]any{planID, workspaceID, projectID}, planArgs(v)...)...,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("plan: %w", err)
	}
	return id, nil
}

func (*ProjectRepository) Get(ctx context.Context, q database.DBTX, workspaceID, projectID string, v model.Viewer) (model.Project, error) {
	p := model.Project{ID: projectID, WorkspaceID: workspaceID}
	var description, icon sql.NullString
	err := q.QueryRowContext(ctx,
		`SELECT p.name, p.description, p.icon, COALESCE(p.identifier, ''), p.restricted,
			(SELECT COUNT(*) FROM tasks t
				WHERE t.project_id = p.id
				AND t.workspace_id = p.workspace_id
				AND t.deleted_at IS NULL),
			(SELECT COUNT(*) FROM tasks t
				WHERE t.project_id = p.id
				AND t.workspace_id = p.workspace_id
				AND t.deleted_at IS NULL
				AND t.completed_at IS NOT NULL)
		 FROM projects p
		 WHERE p.id = ? AND p.workspace_id = ? AND p.deleted_at IS NULL AND `+visibleProject("p"),
		append([]any{projectID, workspaceID}, viewerArgs(v)...)...,
	).Scan(&p.Name, &description, &icon, &p.Identifier, &p.Restricted, &p.TaskCount, &p.DoneCount)
	if err != nil {
		return model.Project{}, fmt.Errorf("get project: %w", err)
	}
	p.Description = description.String
	p.Icon = icon.String
	return p, nil
}

func (*ProjectRepository) ListPlans(ctx context.Context, q database.DBTX, workspace_id, project_id string, v model.Viewer) ([]model.Plan, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT pl.id, pl.team_id, tm.name, pl.name, pl.description, pl.icon, pl.restricted,
			(SELECT COUNT(*) FROM tasks t
				WHERE t.plan_id = pl.id
				AND t.workspace_id = pl.workspace_id
				AND t.deleted_at IS NULL),
			(SELECT COUNT(*) FROM tasks t
				WHERE t.plan_id = pl.id
				AND t.workspace_id = pl.workspace_id
				AND t.deleted_at IS NULL
				AND t.completed_at IS NOT NULL)
			 FROM plans pl
			 JOIN projects p ON p.id = pl.project_id AND p.workspace_id = pl.workspace_id
			 LEFT JOIN teams tm ON tm.id = pl.team_id AND tm.workspace_id = pl.workspace_id
			 WHERE pl.workspace_id = ? AND pl.project_id = ?
				AND pl.deleted_at IS NULL AND pl.archived_at IS NULL
				AND `+visiblePlan("pl", "p")+`
			 ORDER BY pl.created_at, pl.id`,
		append([]any{workspace_id, project_id}, planArgs(v)...)...,
	)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	defer rows.Close()

	plans := []model.Plan{}
	for rows.Next() {
		pl := model.Plan{WorkspaceID: workspace_id, ProjectID: project_id}
		var teamID, teamName, description, icon sql.NullString
		if err := rows.Scan(&pl.ID, &teamID, &teamName, &pl.Name, &description, &icon, &pl.Restricted, &pl.TaskCount, &pl.DoneCount); err != nil {
			return nil, fmt.Errorf("scan plan: %w", err)
		}
		pl.TeamID = teamID.String
		pl.TeamName = teamName.String
		pl.Description = description.String
		pl.Icon = icon.String
		plans = append(plans, pl)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	return plans, nil
}

// PlanNameExists reports whether a non-deleted whole-project plan with the
// given name exists. It mirrors idx_plans_project_id_team_id_name, so archived
// plans still count.
func (*ProjectRepository) PlanNameExists(ctx context.Context, q database.DBTX, workspaceID, projectID, name string) (bool, error) {
	var exists bool
	err := q.QueryRowContext(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM plans
			 WHERE workspace_id = ? AND project_id = ? AND team_id IS NULL
			   AND name = ? AND deleted_at IS NULL)`,
		workspaceID, projectID, name,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("plan name exists: %w", err)
	}
	return exists, nil
}

// GetPlan returns a non-deleted, non-archived plan of the project together
// with its task and done-task counts.
func (*ProjectRepository) GetPlan(ctx context.Context, q database.DBTX, workspaceID, projectID, planID string, v model.Viewer) (model.Plan, error) {
	pl := model.Plan{ID: planID, WorkspaceID: workspaceID, ProjectID: projectID}
	var teamID, teamName, description, icon sql.NullString
	err := q.QueryRowContext(ctx,
		`SELECT pl.team_id, tm.name, pl.name, pl.description, pl.icon, pl.restricted,
			(SELECT COUNT(*) FROM tasks t
				WHERE t.plan_id = pl.id
				AND t.workspace_id = pl.workspace_id
				AND t.deleted_at IS NULL),
			(SELECT COUNT(*) FROM tasks t
				WHERE t.plan_id = pl.id
				AND t.workspace_id = pl.workspace_id
				AND t.deleted_at IS NULL
				AND t.completed_at IS NOT NULL)
		 FROM plans pl
		 JOIN projects p ON p.id = pl.project_id AND p.workspace_id = pl.workspace_id
		 LEFT JOIN teams tm ON tm.id = pl.team_id AND tm.workspace_id = pl.workspace_id
		 WHERE pl.id = ? AND pl.workspace_id = ? AND pl.project_id = ?
		   AND pl.deleted_at IS NULL AND pl.archived_at IS NULL
		   AND `+visiblePlan("pl", "p"),
		append([]any{planID, workspaceID, projectID}, planArgs(v)...)...,
	).Scan(&teamID, &teamName, &pl.Name, &description, &icon, &pl.Restricted, &pl.TaskCount, &pl.DoneCount)
	if err != nil {
		return model.Plan{}, fmt.Errorf("get plan: %w", err)
	}
	pl.TeamID = teamID.String
	pl.TeamName = teamName.String
	pl.Description = description.String
	pl.Icon = icon.String
	return pl, nil
}

func (*ProjectRepository) ListStatuses(ctx context.Context, q database.DBTX, workspaceID, planID string, v model.Viewer) ([]model.Status, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT s.id, s.title, s.description, s.color, s.category, s.position FROM statuses s
		 JOIN plans pl ON pl.id = s.plan_id AND pl.workspace_id = s.workspace_id
		 JOIN projects p ON p.id = pl.project_id AND p.workspace_id = pl.workspace_id
		 WHERE s.workspace_id = ? AND s.plan_id = ? AND s.deleted_at IS NULL
		   AND `+visiblePlan("pl", "p")+`
		 ORDER BY s.position, s.id`,
		append([]any{workspaceID, planID}, planArgs(v)...)...,
	)
	if err != nil {
		return nil, fmt.Errorf("list statuses: %w", err)
	}
	defer rows.Close()

	statuses := []model.Status{}
	for rows.Next() {
		s := model.Status{WorkspaceID: workspaceID, PlanID: planID}
		var category string
		var description sql.NullString
		if err := rows.Scan(&s.ID, &s.Title, &description, &s.Color, &category, &s.Position); err != nil {
			return nil, fmt.Errorf("scan status: %w", err)
		}
		s.Description = description.String
		s.Category = model.StatusCategory(category)
		statuses = append(statuses, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list statuses: %w", err)
	}
	return statuses, nil
}

// LastStatusPosition includes deleted statuses so a new position never
// collides with a soft-deleted row.
func (*ProjectRepository) LastStatusPosition(ctx context.Context, q database.DBTX, workspaceID, planID string) (string, error) {
	var pos string
	err := q.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position), '') FROM statuses WHERE workspace_id = ? AND plan_id = ?`,
		workspaceID, planID,
	).Scan(&pos)
	if err != nil {
		return "", fmt.Errorf("last status position: %w", err)
	}
	return pos, nil
}

// UpdateStatusPosition moves a non-deleted status to pos.
func (*ProjectRepository) UpdateStatusPosition(ctx context.Context, q database.DBTX, workspaceID, statusID, pos, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE statuses SET position = ?, updated_at = ?
		 WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL`,
		pos, now, statusID, workspaceID,
	)
	if err != nil {
		return fmt.Errorf("update status position: %w", err)
	}
	return nil
}

// UpdateStatus overwrites the title, description and color of a non-deleted status.
func (*ProjectRepository) UpdateStatus(ctx context.Context, q database.DBTX, workspaceID, statusID, title, description, color, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE statuses SET title = ?, description = ?, color = ?, updated_at = ?
		 WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL`,
		title, nullIfEmpty(description), color, now, statusID, workspaceID,
	)
	if err != nil {
		return fmt.Errorf("update status: %w", err)
	}
	return nil
}

// Update overwrites the name, description and icon of a non-deleted project.
func (*ProjectRepository) Update(ctx context.Context, q database.DBTX, p model.Project, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE projects SET name = ?, description = ?, icon = ?, identifier = ?, updated_at = ?
		 WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL`,
		p.Name, nullIfEmpty(p.Description), nullIfEmpty(p.Icon), nullIfEmpty(p.Identifier), now, p.ID, p.WorkspaceID,
	)
	if err != nil {
		return fmt.Errorf("update project: %w", err)
	}
	return nil
}

// SoftDelete marks the project and its plans, statuses and tasks as deleted
// and closes its team links, so every row carries its own deletion record.
func (*ProjectRepository) SoftDelete(ctx context.Context, q database.DBTX, workspaceID, projectID, now string) error {
	steps := []struct{ name, query string }{
		{"task labels", `UPDATE task_labels SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL AND project_id = ?`},
		{"labels", `UPDATE labels SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND deleted_at IS NULL AND project_id = ?`},
		{"task resource links", `UPDATE task_resources SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL
			   AND task_id IN (SELECT id FROM tasks WHERE workspace_id = task_resources.workspace_id AND project_id = ?)`},
		{"task comments", `UPDATE task_comments SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND deleted_at IS NULL
			   AND task_id IN (SELECT id FROM tasks WHERE workspace_id = task_comments.workspace_id AND project_id = ?)`},
		{"task events", `UPDATE task_events SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND deleted_at IS NULL
			   AND task_id IN (SELECT id FROM tasks WHERE workspace_id = task_events.workspace_id AND project_id = ?)`},
		{"task relations", `UPDATE task_relations SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL
			   AND EXISTS (SELECT 1 FROM tasks x WHERE x.workspace_id = task_relations.workspace_id
			                 AND x.project_id = ? AND x.id IN (task_relations.task_id, task_relations.related_task_id))`},
		{"tasks", `UPDATE tasks SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND project_id = ? AND deleted_at IS NULL`},
		{"statuses", `UPDATE statuses SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND deleted_at IS NULL
			   AND plan_id IN (SELECT id FROM plans WHERE workspace_id = statuses.workspace_id AND project_id = ?)`},
		{"plans", `UPDATE plans SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND project_id = ? AND deleted_at IS NULL`},
		{"project teams", `UPDATE project_teams SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND project_id = ? AND removed_at IS NULL`},
		{"project", `UPDATE projects SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND id = ? AND deleted_at IS NULL`},
	}
	for _, step := range steps {
		if _, err := q.ExecContext(ctx, step.query, now, now, workspaceID, projectID); err != nil {
			return fmt.Errorf("delete %s: %w", step.name, err)
		}
	}
	return nil
}

// UpdatePlan overwrites the name, description and icon of a non-deleted plan.
func (*ProjectRepository) UpdatePlan(ctx context.Context, q database.DBTX, p model.Plan, now string) error {
	_, err := q.ExecContext(ctx,
		`UPDATE plans SET name = ?, description = ?, icon = ?, updated_at = ?
		 WHERE id = ? AND workspace_id = ? AND deleted_at IS NULL`,
		p.Name, nullIfEmpty(p.Description), nullIfEmpty(p.Icon), now, p.ID, p.WorkspaceID,
	)
	if err != nil {
		return fmt.Errorf("update plan: %w", err)
	}
	return nil
}

// SoftDeletePlan marks the plan and its statuses and tasks as deleted.
func (*ProjectRepository) SoftDeletePlan(ctx context.Context, q database.DBTX, workspaceID, planID, now string) error {
	steps := []struct{ name, query string }{
		{"task labels", `UPDATE task_labels SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL
			   AND task_id IN (SELECT id FROM tasks WHERE workspace_id = task_labels.workspace_id AND plan_id = ? AND deleted_at IS NULL)`},
		{"task resource links", `UPDATE task_resources SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL
			   AND task_id IN (SELECT id FROM tasks WHERE workspace_id = task_resources.workspace_id AND plan_id = ? AND deleted_at IS NULL)`},
		{"task comments", `UPDATE task_comments SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND deleted_at IS NULL
			   AND task_id IN (SELECT id FROM tasks WHERE workspace_id = task_comments.workspace_id AND plan_id = ? AND deleted_at IS NULL)`},
		{"task events", `UPDATE task_events SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND deleted_at IS NULL
			   AND task_id IN (SELECT id FROM tasks WHERE workspace_id = task_events.workspace_id AND plan_id = ? AND deleted_at IS NULL)`},
		{"task relations", `UPDATE task_relations SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL
			   AND EXISTS (SELECT 1 FROM tasks x WHERE x.workspace_id = task_relations.workspace_id
			                 AND x.plan_id = ? AND x.deleted_at IS NULL
			                 AND x.id IN (task_relations.task_id, task_relations.related_task_id))`},
		{"tasks", `UPDATE tasks SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND plan_id = ? AND deleted_at IS NULL`},
		{"statuses", `UPDATE statuses SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND plan_id = ? AND deleted_at IS NULL`},
		{"plan", `UPDATE plans SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND id = ? AND deleted_at IS NULL`},
	}
	for _, step := range steps {
		if _, err := q.ExecContext(ctx, step.query, now, now, workspaceID, planID); err != nil {
			return fmt.Errorf("delete plan %s: %w", step.name, err)
		}
	}
	return nil
}

// SoftDeleteStatus marks the status as deleted together with the tasks in it,
// all of their descendants (which may sit in other statuses) and their open
// assignments, matching what deleting each task one by one would do.
func (*ProjectRepository) SoftDeleteStatus(ctx context.Context, q database.DBTX, workspaceID, statusID, now string) error {
	const tree = `WITH RECURSIVE tree(id) AS (
			SELECT id FROM tasks WHERE status_id = ? AND workspace_id = ? AND deleted_at IS NULL
			UNION
			SELECT t.id FROM tasks t JOIN tree ON t.parent_id = tree.id
			 WHERE t.workspace_id = ? AND t.deleted_at IS NULL
		)`
	steps := []struct{ name, query string }{
		{"task assignees", tree + ` UPDATE task_assignees SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL AND task_id IN (SELECT id FROM tree)`},
		{"task labels", tree + ` UPDATE task_labels SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL AND task_id IN (SELECT id FROM tree)`},
		{"task resource links", tree + ` UPDATE task_resources SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL AND task_id IN (SELECT id FROM tree)`},
		{"task comments", tree + ` UPDATE task_comments SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND deleted_at IS NULL AND task_id IN (SELECT id FROM tree)`},
		{"task events", tree + ` UPDATE task_events SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND deleted_at IS NULL AND task_id IN (SELECT id FROM tree)`},
		{"task relations", tree + ` UPDATE task_relations SET removed_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND removed_at IS NULL
			   AND (task_id IN (SELECT id FROM tree) OR related_task_id IN (SELECT id FROM tree))`},
		{"tasks", tree + ` UPDATE tasks SET deleted_at = ?, updated_at = ?
			 WHERE workspace_id = ? AND id IN (SELECT id FROM tree)`},
	}
	for _, step := range steps {
		if _, err := q.ExecContext(ctx, step.query, statusID, workspaceID, workspaceID, now, now, workspaceID); err != nil {
			return fmt.Errorf("delete status %s: %w", step.name, err)
		}
	}
	_, err := q.ExecContext(ctx,
		`UPDATE statuses SET deleted_at = ?, updated_at = ?
		 WHERE workspace_id = ? AND id = ? AND deleted_at IS NULL`,
		now, now, workspaceID, statusID,
	)
	if err != nil {
		return fmt.Errorf("delete status: %w", err)
	}
	return nil
}

// PlanNameTaken reports whether another non-deleted plan of the project in the
// same team scope (empty teamID means whole-project) already uses name. It
// mirrors idx_plans_project_id_team_id_name, so archived plans still count.
func (*ProjectRepository) PlanNameTaken(ctx context.Context, q database.DBTX, workspaceID, projectID, teamID, name, excludePlanID string) (bool, error) {
	var taken bool
	err := q.QueryRowContext(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM plans
			 WHERE workspace_id = ? AND project_id = ? AND COALESCE(team_id, '') = ?
			   AND name = ? AND id <> ? AND deleted_at IS NULL)`,
		workspaceID, projectID, teamID, name, excludePlanID,
	).Scan(&taken)
	if err != nil {
		return false, fmt.Errorf("plan name taken: %w", err)
	}
	return taken, nil
}

// CountWholeProjectPlans counts the non-deleted, non-archived plans of the
// project that belong to no team, i.e. the candidates for the default plan.
func (*ProjectRepository) CountWholeProjectPlans(ctx context.Context, q database.DBTX, workspaceID, projectID string) (int, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM plans
		 WHERE workspace_id = ? AND project_id = ? AND team_id IS NULL
		   AND deleted_at IS NULL AND archived_at IS NULL`,
		workspaceID, projectID,
	).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count whole-project plans: %w", err)
	}
	return n, nil
}

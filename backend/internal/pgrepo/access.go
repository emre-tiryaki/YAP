package pgrepo

import (
	"context"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type AccessRepository struct{}

func NewAccessRepository() *AccessRepository {
	return &AccessRepository{}
}

// accessTables maps a kind to its tables; the values are constants, never input.
var accessTables = map[model.AccessKind]struct{ access, owner, col string }{
	model.AccessProject: {"project_access", "projects", "project_id"},
	model.AccessPlan:    {"plan_access", "plans", "plan_id"},
}

// Get returns the live access list of a project or plan.
func (*AccessRepository) Get(ctx context.Context, q database.DBTX, workspaceID string, kind model.AccessKind, id string) (model.AccessList, error) {
	t := accessTables[kind]
	l := model.AccessList{RoleIDs: []string{}, TeamIDs: []string{}}
	if err := q.QueryRowContext(ctx,
		`SELECT restricted FROM `+t.owner+` WHERE id = $1 AND workspace_id = $2`, id, workspaceID,
	).Scan(&l.Restricted); err != nil {
		return model.AccessList{}, fmt.Errorf("get %s restriction: %w", kind, err)
	}
	rows, err := q.QueryContext(ctx,
		`SELECT COALESCE(role_id, ''), COALESCE(team_id, '') FROM `+t.access+`
		 WHERE workspace_id = $1 AND `+t.col+` = $2 AND removed_at IS NULL ORDER BY created_at, id`,
		workspaceID, id)
	if err != nil {
		return model.AccessList{}, fmt.Errorf("list %s access: %w", kind, err)
	}
	defer rows.Close()
	for rows.Next() {
		var role, team string
		if err := rows.Scan(&role, &team); err != nil {
			return model.AccessList{}, fmt.Errorf("scan access: %w", err)
		}
		if role != "" {
			l.RoleIDs = append(l.RoleIDs, role)
		} else {
			l.TeamIDs = append(l.TeamIDs, team)
		}
	}
	return l, rows.Err()
}

// CountLive returns how many of the ids are live rows of table (roles or teams) of the workspace.
func (*AccessRepository) CountLive(ctx context.Context, q database.DBTX, workspaceID, table string, ids []string) (int, error) {
	if table != "roles" && table != "teams" {
		return 0, fmt.Errorf("count live: unknown table %q", table)
	}
	if ids == nil {
		ids = []string{}
	}
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM `+table+` WHERE workspace_id = $1 AND deleted_at IS NULL AND id = ANY($2::text[])`,
		workspaceID, ids).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count live %s: %w", table, err)
	}
	return n, nil
}

// Set stores the restriction flag and reconciles the rows with the list:
// rows not listed get removed_at, listed ones are inserted or reopened.
func (*AccessRepository) Set(ctx context.Context, q database.DBTX, workspaceID string, kind model.AccessKind, id string, l model.AccessList, now string) error {
	t := accessTables[kind]
	restricted := 0
	if l.Restricted {
		restricted = 1
	}
	if _, err := q.ExecContext(ctx,
		`UPDATE `+t.owner+` SET restricted = $1, updated_at = $2 WHERE id = $3 AND workspace_id = $4`,
		restricted, now, id, workspaceID); err != nil {
		return fmt.Errorf("set %s restriction: %w", kind, err)
	}
	roles, teams := l.RoleIDs, l.TeamIDs
	if roles == nil {
		roles = []string{}
	}
	if teams == nil {
		teams = []string{}
	}
	if _, err := q.ExecContext(ctx,
		`UPDATE `+t.access+` SET removed_at = $1, updated_at = $1
		 WHERE workspace_id = $2 AND `+t.col+` = $3 AND removed_at IS NULL
		   AND NOT (COALESCE(role_id = ANY($4::text[]), FALSE)
		         OR COALESCE(team_id = ANY($5::text[]), FALSE))`,
		now, workspaceID, id, roles, teams); err != nil {
		return fmt.Errorf("remove %s access: %w", kind, err)
	}
	for _, side := range []struct {
		col string
		ids []string
	}{{"role_id", l.RoleIDs}, {"team_id", l.TeamIDs}} {
		for _, other := range side.ids {
			role, team := any(other), any(nil)
			if side.col == "team_id" {
				role, team = nil, other
			}
			// The partial unique index keeps one row per target and role/team,
			// so a re-added entry reopens the old row.
			if _, err := q.ExecContext(ctx,
				`INSERT INTO `+t.access+` (id, workspace_id, `+t.col+`, role_id, team_id, created_at, updated_at)
				 VALUES ($1, $2, $3, $4, $5, $6, $6)
				 ON CONFLICT (`+t.col+`, `+side.col+`) WHERE `+side.col+` IS NOT NULL
				 DO UPDATE SET removed_at = NULL, updated_at = excluded.updated_at
				 WHERE `+t.access+`.removed_at IS NOT NULL`,
				model.NewID(), workspaceID, id, role, team, now); err != nil {
				return fmt.Errorf("add %s access: %w", kind, err)
			}
		}
	}
	return nil
}

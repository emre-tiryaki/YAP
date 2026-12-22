package pgrepo

import (
	"context"
	"database/sql"
	"strconv"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// args collects the arguments of one query; add returns the placeholder of
// the value it just appended, so SQL and arguments cannot drift apart.
type args []any

func (a *args) add(v any) string {
	*a = append(*a, v)
	return "$" + strconv.Itoa(len(*a))
}

// visibleProject is a SQL condition that holds when the viewer may see the
// project aliased p. It adds the viewer's three values to a.
func (a *args) visibleProject(p string, v model.Viewer) string {
	return accessCheck(p, "project_access", "project_id", a.viewer(v))
}

// visiblePlan holds when the viewer sees both the plan aliased pl and its
// project aliased p. Both checks share one set of placeholders.
func (a *args) visiblePlan(pl, p string, v model.Viewer) string {
	ph := a.viewer(v)
	return accessCheck(p, "project_access", "project_id", ph) + " AND " + accessCheck(pl, "plan_access", "plan_id", ph)
}

// viewer returns the placeholders of bypass flag, role id and team ids.
func (a *args) viewer(v model.Viewer) [3]string {
	teams := v.TeamIDs
	if teams == nil {
		teams = []string{}
	}
	return [3]string{a.add(v.Bypass), a.add(v.RoleID), a.add(teams) + "::text[]"}
}

func accessCheck(alias, table, col string, ph [3]string) string {
	return `(` + alias + `.restricted = 0 OR ` + ph[0] + ` OR EXISTS (SELECT 1 FROM ` + table + ` a WHERE a.` + col + ` = ` + alias + `.id AND a.removed_at IS NULL AND (a.role_id = ` + ph[1] + ` OR a.team_id = ANY(` + ph[2] + `))))`
}

// query and queryRow run the statement with the collected arguments. They
// exist so the SQL text, which calls add, is fully built before the arguments
// are read; Go does not order a plain variable read against those calls.
func (a *args) query(ctx context.Context, q database.DBTX, sqlText string) (*sql.Rows, error) {
	return q.QueryContext(ctx, sqlText, *a...)
}

func (a *args) queryRow(ctx context.Context, q database.DBTX, sqlText string) *sql.Row {
	return q.QueryRowContext(ctx, sqlText, *a...)
}

package repository

import (
	"encoding/json"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// visibleProject is a SQL condition that holds when the viewer may see the
// project aliased p. Its three arguments come from viewerArgs.
func visibleProject(p string) string {
	return accessCheck(p, "project_access", "project_id")
}

// visiblePlan holds when the viewer sees both the plan aliased pl and its
// project aliased p. It takes the viewerArgs twice (see planArgs).
func visiblePlan(pl, p string) string {
	return visibleProject(p) + " AND " + accessCheck(pl, "plan_access", "plan_id")
}

func accessCheck(alias, table, col string) string {
	return `(` + alias + `.restricted = 0 OR ? = 1 OR EXISTS (SELECT 1 FROM ` + table + ` a WHERE a.` + col + ` = ` + alias + `.id AND a.removed_at IS NULL AND (a.role_id = ? OR a.team_id IN (SELECT value FROM json_each(?)))))`
}

// viewerArgs returns the arguments of one visibility condition, in order:
// bypass flag, role id, team ids as a JSON array.
func viewerArgs(v model.Viewer) []any {
	bypass := 0
	if v.Bypass {
		bypass = 1
	}
	ids := v.TeamIDs
	if ids == nil {
		ids = []string{}
	}
	teams, _ := json.Marshal(ids) // a string slice always marshals
	return []any{bypass, v.RoleID, string(teams)}
}

// planArgs returns the arguments of visiblePlan.
func planArgs(v model.Viewer) []any {
	return append(viewerArgs(v), viewerArgs(v)...)
}

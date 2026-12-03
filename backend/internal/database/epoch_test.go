package database_test

import (
	"database/sql"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

var idCounter atomic.Int64

func newID() string {
	return fmt.Sprintf("00000000-0000-7000-8000-%012d", idCounter.Add(1))
}

type epochWS struct {
	id, user, role, role2, member, team, project, plan, plan2, status, status2, task string
}

// epochFixture commits a workspace with one of everything the epoch triggers watch.
func epochFixture(t *testing.T, db *sql.DB) epochWS {
	t.Helper()
	f := epochWS{newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID()}
	ts := pgTS
	stmts := []struct {
		q    string
		args []any
	}{
		{`INSERT INTO workspace_sync (workspace_id) VALUES ($1)`, []any{f.id}},
		{`INSERT INTO workspaces (id, kind, name, created_at, updated_at) VALUES ($1, 'team', 'w', $2, $2)`, []any{f.id, ts}},
		{`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ($1, 'u', $2, $2)`, []any{f.user, ts}},
		{`INSERT INTO roles (id, workspace_id, name, permissions, created_at, updated_at) VALUES ($1, $2, 'r1', '[]', $3, $3)`, []any{f.role, f.id, ts}},
		{`INSERT INTO roles (id, workspace_id, name, permissions, created_at, updated_at) VALUES ($1, $2, 'r2', '[]', $3, $3)`, []any{f.role2, f.id, ts}},
		{`INSERT INTO memberships (id, workspace_id, user_id, role_id, joined_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`, []any{f.member, f.id, f.user, f.role, ts}},
		{`INSERT INTO teams (id, workspace_id, name, created_at, updated_at) VALUES ($1, $2, 't', $3, $3)`, []any{f.team, f.id, ts}},
		{`INSERT INTO projects (id, workspace_id, name, created_at, updated_at) VALUES ($1, $2, 'p', $3, $3)`, []any{f.project, f.id, ts}},
		{`INSERT INTO plans (id, workspace_id, project_id, name, created_at, updated_at) VALUES ($1, $2, $3, 'a', $4, $4)`, []any{f.plan, f.id, f.project, ts}},
		{`INSERT INTO plans (id, workspace_id, project_id, name, created_at, updated_at) VALUES ($1, $2, $3, 'b', $4, $4)`, []any{f.plan2, f.id, f.project, ts}},
		{`INSERT INTO statuses (id, workspace_id, plan_id, title, color, category, position, updated_at) VALUES ($1, $2, $3, 's', 'c', 'todo', 'a', $4)`, []any{f.status, f.id, f.plan, ts}},
		{`INSERT INTO statuses (id, workspace_id, plan_id, title, color, category, position, updated_at) VALUES ($1, $2, $3, 's', 'c', 'todo', 'a', $4)`, []any{f.status2, f.id, f.plan2, ts}},
		{`INSERT INTO tasks (id, workspace_id, project_id, plan_id, status_id, created_by, title, position, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6, 'k', 'a', $7, $7)`, []any{f.task, f.id, f.project, f.plan, f.status, f.member, ts}},
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, s := range stmts {
		if _, err := tx.Exec(s.q, s.args...); err != nil {
			t.Fatalf("%s: %v", s.q, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestPostgresAccessEpochTriggers(t *testing.T) {
	db := testdb.Postgres(t)
	cases := []struct {
		name string
		q    string
		args func(f epochWS) []any
		want bool
	}{
		{"project_access insert", `INSERT INTO project_access (id, workspace_id, project_id, role_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`,
			func(f epochWS) []any { return []any{newID(), f.id, f.project, f.role, pgTS} }, true},
		{"plan_access insert", `INSERT INTO plan_access (id, workspace_id, plan_id, team_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`,
			func(f epochWS) []any { return []any{newID(), f.id, f.plan, f.team, pgTS} }, true},
		{"team_members insert", `INSERT INTO team_members (workspace_id, membership_id, team_id, role, added_at, updated_at) VALUES ($1, $2, $3, 'member', $4, $4)`,
			func(f epochWS) []any { return []any{f.id, f.member, f.team, pgTS} }, true},
		{"roles permissions", `UPDATE roles SET permissions = '["x"]' WHERE id = $1`,
			func(f epochWS) []any { return []any{f.role} }, true},
		{"roles deleted_at", `UPDATE roles SET deleted_at = $2 WHERE id = $1`,
			func(f epochWS) []any { return []any{f.role2, pgTS} }, true},
		{"roles rename", `UPDATE roles SET name = 'renamed' WHERE id = $1`,
			func(f epochWS) []any { return []any{f.role} }, false},
		{"roles insert", `INSERT INTO roles (id, workspace_id, name, permissions, created_at, updated_at) VALUES ($1, $2, 'new', '[]', $3, $3)`,
			func(f epochWS) []any { return []any{newID(), f.id, pgTS} }, false},
		{"memberships role", `UPDATE memberships SET role_id = $2 WHERE id = $1`,
			func(f epochWS) []any { return []any{f.member, f.role2} }, true},
		{"memberships left_at", `UPDATE memberships SET left_at = $2 WHERE id = $1`,
			func(f epochWS) []any { return []any{f.member, pgTS} }, true},
		{"memberships touch", `UPDATE memberships SET updated_at = 'later' WHERE id = $1`,
			func(f epochWS) []any { return []any{f.member} }, false},
		{"projects restricted", `UPDATE projects SET restricted = 1 WHERE id = $1`,
			func(f epochWS) []any { return []any{f.project} }, true},
		{"projects rename", `UPDATE projects SET name = 'n' WHERE id = $1`,
			func(f epochWS) []any { return []any{f.project} }, false},
		{"plans restricted", `UPDATE plans SET restricted = 1 WHERE id = $1`,
			func(f epochWS) []any { return []any{f.plan} }, true},
		{"plans rename", `UPDATE plans SET name = 'n' WHERE id = $1`,
			func(f epochWS) []any { return []any{f.plan} }, false},
		{"tasks move plan", `UPDATE tasks SET plan_id = $2, status_id = $3 WHERE id = $1`,
			func(f epochWS) []any { return []any{f.task, f.plan2, f.status2} }, true},
		{"tasks retitle", `UPDATE tasks SET title = 'n' WHERE id = $1`,
			func(f epochWS) []any { return []any{f.task} }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := epochFixture(t, db)
			before := epochOf(t, db, f.id)
			if _, err := db.Exec(tc.q, tc.args(f)...); err != nil {
				t.Fatal(err)
			}
			got := epochOf(t, db, f.id) - before
			if tc.want && got != 1 || !tc.want && got != 0 {
				t.Errorf("epoch moved by %d, want bump = %v", got, tc.want)
			}
		})
	}
}

func epochOf(t *testing.T, db *sql.DB, ws string) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRow(`SELECT access_epoch FROM workspace_sync WHERE workspace_id = $1`, ws).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

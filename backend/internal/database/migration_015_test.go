package database

import (
	"context"
	"encoding/json"
	"testing"
)

func TestMigration015MapsMembershipsToRoles(t *testing.T) {
	ctx := context.Background()
	db := openAtVersion(t, 14)
	seedBase(t, db) // owner membership idM1 in idW1, task-capable plan idL1

	const idU2, idM2 = "00000000-0000-7000-8000-000000000701", "00000000-0000-7000-8000-000000000702"
	mustExec(t, db, `INSERT INTO users (id, display_name, created_at, updated_at) VALUES (?, 'v', ?, ?)`, idU2, ts, ts)
	seedMembership(t, db, idM2, idW1, idU2, "viewer")
	// Rows that reference memberships must survive the rebuild.
	mustExec(t, db, insertTask, "00000000-0000-7000-8000-000000000703", idW1, idP1, idL1, idS1, nil, idM1, ts, ts)
	mustExec(t, db, `INSERT INTO team_members (workspace_id, team_id, membership_id, role, added_at, updated_at) VALUES (?, ?, ?, 'member', ?, ?)`, idW1, idT1, idM2, ts, ts)

	if err := migrate(ctx, db); err != nil {
		t.Fatalf("migrate() error = %v", err)
	}

	for _, tt := range []struct{ membership, workspace, key string }{
		{idM1, idW1, "owner"},
		{idM2, idW1, "viewer"},
	} {
		var key string
		err := db.QueryRowContext(ctx,
			`SELECT r.system_key FROM memberships m JOIN roles r ON r.id = m.role_id AND r.workspace_id = m.workspace_id
			  WHERE m.id = ? AND m.workspace_id = ?`, tt.membership, tt.workspace).Scan(&key)
		if err != nil || key != tt.key {
			t.Errorf("membership %s role = %q, %v; want %q", tt.membership, key, err, tt.key)
		}
	}

	// Every workspace got the four roles; the owner role holds every permission.
	var perms string
	for _, ws := range []string{idW1, idW2} {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM roles WHERE workspace_id = ? AND length(id) = 36`, ws).Scan(&n); err != nil || n != 4 {
			t.Errorf("roles of %s = %d, %v; want 4", ws, n, err)
		}
	}
	if err := db.QueryRowContext(ctx, `SELECT permissions FROM roles WHERE workspace_id = ? AND system_key = 'owner'`, idW1).Scan(&perms); err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := json.Unmarshal([]byte(perms), &got); err != nil || len(got) != 15 {
		t.Errorf("owner permissions = %v, %v; want 15 entries", got, err)
	}

	var violations int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&violations); err != nil || violations != 0 {
		t.Errorf("foreign_key_check = %d violations, %v", violations, err)
	}
	// Referencing rows survived and the rebuilt table keeps its constraints.
	var tasks, members int
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE created_by = ?`, idM1).Scan(&tasks)
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM team_members WHERE membership_id = ?`, idM2).Scan(&members)
	if tasks != 1 || members != 1 {
		t.Errorf("tasks = %d, team_members = %d; want 1 and 1", tasks, members)
	}
	wantExecError(t, db, `DELETE FROM memberships WHERE id = ?`, idM1)
	var idx int
	db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name IN ('idx_memberships_user_id', 'idx_memberships_role_id')`).Scan(&idx)
	if idx != 2 {
		t.Errorf("membership indexes = %d, want 2", idx)
	}
}

package database_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

const (
	pgTS = "2026-01-01T00:00:00Z"
	pgW1 = "00000000-0000-7000-8000-0000000000a1"
	pgW2 = "00000000-0000-7000-8000-0000000000a2"
	pgU1 = "00000000-0000-7000-8000-0000000000b1"
	pgM1 = "00000000-0000-7000-8000-0000000000c1"
	pgR1 = "00000000-0000-7000-8000-0000000000c2"
	pgP1 = "00000000-0000-7000-8000-0000000000d1"
	pgL1 = "00000000-0000-7000-8000-0000000000d2"
	pgS1 = "00000000-0000-7000-8000-0000000000e1"
)

// Tables that carry workspace_id but are not synchronized.
var serverOnly = map[string]bool{"invitations": true, "workspace_sync": true}

func TestPostgresMigrationsApplyOnce(t *testing.T) {
	db := testdb.Postgres(t)
	files, err := os.ReadDir("migrations/postgres")
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM schema_migrations").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := count(); got != len(files) {
		t.Fatalf("schema_migrations has %d rows, want %d", got, len(files))
	}
}

func TestPostgresMigrateTwiceIsNoop(t *testing.T) {
	db := testdb.Postgres(t)
	dsn := reopenDSN(t, db)
	again, err := database.NewPostgres(context.Background(), dsn)
	if err != nil {
		t.Fatalf("second NewPostgres: %v", err)
	}
	defer again.Close()
	files, _ := os.ReadDir("migrations/postgres")
	var n int
	if err := again.QueryRow("SELECT count(*) FROM schema_migrations").Scan(&n); err != nil || n != len(files) {
		t.Fatalf("schema_migrations rows = %d, err %v; want %d", n, err, len(files))
	}
}

// reopenDSN rebuilds the DSN of db's schema from the test environment.
func reopenDSN(t *testing.T, db *sql.DB) string {
	t.Helper()
	var schema string
	if err := db.QueryRow("SELECT current_schema()").Scan(&schema); err != nil {
		t.Fatal(err)
	}
	return os.Getenv("YAP_TEST_PG_DSN") + "&search_path=" + schema
}

func TestPostgresDeferredForeignKeys(t *testing.T) {
	db := testdb.Postgres(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// Children first, parents last: only valid with deferred checks.
	stmts := []string{
		"INSERT INTO workspace_sync (workspace_id) VALUES ('" + pgW1 + "')",
		"INSERT INTO memberships (id, workspace_id, user_id, role_id, joined_at, updated_at) VALUES ('" + pgM1 + "', '" + pgW1 + "', '" + pgU1 + "', '" + pgR1 + "', '" + pgTS + "', '" + pgTS + "')",
		"INSERT INTO roles (id, workspace_id, name, permissions, created_at, updated_at) VALUES ('" + pgR1 + "', '" + pgW1 + "', 'owner', '[]', '" + pgTS + "', '" + pgTS + "')",
		"INSERT INTO workspaces (id, kind, name, created_at, updated_at) VALUES ('" + pgW1 + "', 'personal', 'w', '" + pgTS + "', '" + pgTS + "')",
		"INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('" + pgU1 + "', 'u', '" + pgTS + "', '" + pgTS + "')",
	}
	for _, s := range stmts {
		if _, err := tx.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
}

func TestPostgresCompositeForeignKeyChecksWorkspace(t *testing.T) {
	db := testdb.Postgres(t)
	exec := func(tx *sql.Tx, q string) {
		t.Helper()
		if _, err := tx.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	setup, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{pgW1, pgW2} {
		exec(setup, "INSERT INTO workspace_sync (workspace_id) VALUES ('"+w+"')")
		exec(setup, "INSERT INTO workspaces (id, kind, name, created_at, updated_at) VALUES ('"+w+"', 'team', 'w', '"+pgTS+"', '"+pgTS+"')")
	}
	exec(setup, "INSERT INTO projects (id, workspace_id, name, created_at, updated_at) VALUES ('"+pgP1+"', '"+pgW1+"', 'p', '"+pgTS+"', '"+pgTS+"')")
	exec(setup, "INSERT INTO plans (id, workspace_id, project_id, name, created_at, updated_at) VALUES ('"+pgL1+"', '"+pgW1+"', '"+pgP1+"', 'l', '"+pgTS+"', '"+pgTS+"')")
	if err := setup.Commit(); err != nil {
		t.Fatal(err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// The plan lives in W1, the status claims W2: the insert is deferred, the commit fails.
	exec(tx, "INSERT INTO statuses (id, workspace_id, plan_id, title, color, category, position, updated_at) VALUES ('"+pgS1+"', '"+pgW2+"', '"+pgL1+"', 's', 'gray', 'todo', 'a', '"+pgTS+"')")
	if err := tx.Commit(); err == nil {
		t.Fatal("commit succeeded for a status in another workspace than its plan")
	}
}

func TestPostgresSyncedTablesHaveServerSeq(t *testing.T) {
	db := testdb.Postgres(t)
	rows, err := db.Query(`SELECT table_name FROM information_schema.columns
		WHERE table_schema = current_schema() AND column_name = 'workspace_id'`)
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string]string{"workspaces": "id"}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		if !serverOnly[name] {
			tables[name] = "workspace_id"
		}
	}
	rows.Close()
	if len(tables) < 10 {
		t.Fatalf("found only %d tables, schema not applied?", len(tables))
	}
	for table, key := range tables {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = 'server_seq'`, table).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s: no server_seq column", table)
		}
		var found bool
		irows, err := db.Query("SELECT indexdef FROM pg_indexes WHERE schemaname = current_schema() AND tablename = $1", table)
		if err != nil {
			t.Fatal(err)
		}
		for irows.Next() {
			var def string
			if err := irows.Scan(&def); err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(def, "("+key+", server_seq)") {
				found = true
			}
		}
		irows.Close()
		if !found {
			t.Errorf("%s: no (%s, server_seq) index", table, key)
		}
	}
}

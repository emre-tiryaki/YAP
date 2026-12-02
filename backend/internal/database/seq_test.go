package database_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

const (
	seqW1 = "00000000-0000-7000-8000-0000000000f1"
	seqW2 = "00000000-0000-7000-8000-0000000000f2"
	seqT1 = "00000000-0000-7000-8000-0000000001a1"
	seqT2 = "00000000-0000-7000-8000-0000000001a2"
	seqT3 = "00000000-0000-7000-8000-0000000001a3"
)

type execer interface {
	Exec(string, ...any) (sql.Result, error)
}

// seqWorkspace creates a workspace with its sync row, committed.
func seqWorkspace(t *testing.T, db *sql.DB, id string) {
	t.Helper()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, q := range []string{
		"INSERT INTO workspace_sync (workspace_id) VALUES ('" + id + "')",
		"INSERT INTO workspaces (id, kind, name, created_at, updated_at) VALUES ('" + id + "', 'team', 'w', '" + pgTS + "', '" + pgTS + "')",
	} {
		if _, err := tx.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func seqOf(t *testing.T, db *sql.DB, table, id string) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRow("SELECT server_seq FROM "+table+" WHERE id = $1", id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func insertTeam(t *testing.T, q execer, id, ws string) {
	t.Helper()
	if _, err := q.Exec(`INSERT INTO teams (id, workspace_id, name, created_at, updated_at) VALUES ($1, $2, $1, $3, $3)`, id, ws, pgTS); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresServerSeqOneValuePerTransaction(t *testing.T) {
	db := testdb.Postgres(t)
	seqWorkspace(t, db, seqW1)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	insertTeam(t, tx, seqT1, seqW1)
	insertTeam(t, tx, seqT2, seqW1)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	a, b := seqOf(t, db, "teams", seqT1), seqOf(t, db, "teams", seqT2)
	if a != b || a <= seqOf(t, db, "workspaces", seqW1) {
		t.Errorf("one tx: seqs %d and %d, want equal and above the workspace seq", a, b)
	}
	insertTeam(t, db, seqT3, seqW1)
	if c := seqOf(t, db, "teams", seqT3); c <= a {
		t.Errorf("second tx seq = %d, want above %d", c, a)
	}
}

func TestPostgresServerSeqPerWorkspaceAndUpdate(t *testing.T) {
	db := testdb.Postgres(t)
	seqWorkspace(t, db, seqW1)
	seqWorkspace(t, db, seqW2)
	insertTeam(t, db, seqT1, seqW1)
	insertTeam(t, db, seqT2, seqW1)
	insertTeam(t, db, seqT3, seqW2)
	if got := seqOf(t, db, "teams", seqT3); got != 2 {
		t.Errorf("second workspace seq = %d, want 2 (independent of the first workspace)", got)
	}
	before := seqOf(t, db, "teams", seqT1)
	if _, err := db.Exec(`UPDATE teams SET name = 'renamed' WHERE id = $1`, seqT1); err != nil {
		t.Fatal(err)
	}
	if after := seqOf(t, db, "teams", seqT1); after <= before {
		t.Errorf("update seq = %d, want above %d", after, before)
	}
}

func TestPostgresServerSeqRequiresSyncRow(t *testing.T) {
	db := testdb.Postgres(t)
	_, err := db.Exec("INSERT INTO workspaces (id, kind, name, created_at, updated_at) VALUES ('" + seqW1 + "', 'team', 'w', '" + pgTS + "', '" + pgTS + "')")
	if err == nil {
		t.Fatal("workspace without a workspace_sync row was accepted")
	}
}

func TestPostgresServerSeqWriterBlocksUntilCommit(t *testing.T) {
	db := testdb.Postgres(t)
	seqWorkspace(t, db, seqW1)
	first, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer first.Rollback()
	insertTeam(t, first, seqT1, seqW1)

	done := make(chan error, 1)
	go func() {
		_, err := db.ExecContext(context.Background(),
			`INSERT INTO teams (id, workspace_id, name, created_at, updated_at) VALUES ($1, $2, $1, $3, $3)`, seqT2, seqW1, pgTS)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("second writer finished while the first tx was open: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := first.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second writer still blocked after the first committed")
	}
	if a, b := seqOf(t, db, "teams", seqT1), seqOf(t, db, "teams", seqT2); b <= a {
		t.Errorf("seqs = %d then %d, want increasing in commit order", a, b)
	}
}

package database

import (
	"database/sql"
	"testing"
)

const (
	idPersonal = "00000000-0000-7000-8000-0000000003a1"
	idTeam     = "00000000-0000-7000-8000-0000000003a2"
	idPA       = "00000000-0000-7000-8000-0000000003b1"
	idPB       = "00000000-0000-7000-8000-0000000003b2"
	idPC       = "00000000-0000-7000-8000-0000000003b3"
)

func outbox(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT table_name || ' ' || row_pk FROM sync_outbox ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func TestSyncOutboxTriggers(t *testing.T) {
	db := newSchemaDB(t)
	mustExec(t, db, `INSERT INTO workspaces (id, kind, name, created_at, updated_at) VALUES (?, 'personal', 'p', ?, ?)`, idPersonal, ts, ts)
	mustExec(t, db, `INSERT INTO workspaces (id, kind, name, created_at, updated_at) VALUES (?, 'team', 't', ?, ?)`, idTeam, ts, ts)
	insertProject := `INSERT INTO projects (id, workspace_id, name, created_at, updated_at) VALUES (?, ?, 'p', ?, ?)`

	// Not logged in: nothing is queued.
	mustExec(t, db, insertProject, idPA, idPersonal, ts, ts)
	if got := outbox(t, db); len(got) != 0 {
		t.Fatalf("outbox without local_account = %v", got)
	}

	mustExec(t, db, `INSERT INTO local_account (id, user_id, email, server_url) VALUES (1, 'u', 'a@b.c', 'http://x')`)
	mustExec(t, db, insertProject, idPB, idPersonal, ts, ts)
	if got := outbox(t, db); len(got) != 1 || got[0] != `projects {"id":"`+idPB+`"}` {
		t.Fatalf("outbox after insert = %v", got)
	}

	// An update of the same row keeps one entry but gives it a newer id.
	var before int
	db.QueryRow(`SELECT id FROM sync_outbox`).Scan(&before)
	mustExec(t, db, `UPDATE projects SET name = 'n' WHERE id = ?`, idPB)
	var after, n int
	db.QueryRow(`SELECT id, (SELECT count(*) FROM sync_outbox) FROM sync_outbox`).Scan(&after, &n)
	if n != 1 || after <= before {
		t.Errorf("after update: %d entries, id %d -> %d", n, before, after)
	}

	// A composite key lists its columns sorted.
	mustExec(t, db, `DELETE FROM sync_outbox`)
	mustExec(t, db, `INSERT INTO roles (id, workspace_id, name, permissions, created_at, updated_at) VALUES (?, ?, 'r', '[]', ?, ?)`, idPA, idPersonal, ts, ts)
	if got := outbox(t, db); len(got) != 1 || got[0] != `roles {"id":"`+idPA+`"}` {
		t.Errorf("roles entry = %v", got)
	}

	// Rows applied from a pull stay out.
	mustExec(t, db, `DELETE FROM sync_outbox`)
	mustExec(t, db, `UPDATE sync_apply SET active = 1`)
	mustExec(t, db, `UPDATE projects SET name = 'm' WHERE id = ?`, idPB)
	mustExec(t, db, `UPDATE sync_apply SET active = 0`)
	if got := outbox(t, db); len(got) != 0 {
		t.Errorf("outbox while applying = %v", got)
	}

	// Team workspace rows are never queued.
	mustExec(t, db, insertProject, idPC, idTeam, ts, ts)
	mustExec(t, db, `UPDATE workspaces SET name = 'x' WHERE id = ?`, idTeam)
	if got := outbox(t, db); len(got) != 0 {
		t.Errorf("outbox for a team workspace = %v", got)
	}
}

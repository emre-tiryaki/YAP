package syncclient

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
)

const pushLimit = 1000

// PushOnce sends the whole outbox of the personal workspace.
func (e *Engine) PushOnce(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pushAll(ctx)
}

func (e *Engine) pushAll(ctx context.Context) error {
	ws := e.identity().WorkspaceID
	for {
		more, err := e.pushBatch(ctx, ws)
		if err != nil {
			if !errors.Is(err, ErrOffline) && !errors.Is(err, ErrUnauthorized) && ctx.Err() == nil {
				e.setError(ctx, ws, err)
			}
			return err
		}
		if !more {
			return nil
		}
	}
}

type outboxEntry struct {
	id         int64
	table, key string
}

// pushBatch sends up to pushLimit outbox entries; it reports whether the
// outbox may hold more.
func (e *Engine) pushBatch(ctx context.Context, ws string) (bool, error) {
	rs, err := e.db.QueryContext(ctx, `SELECT id, table_name, row_pk FROM sync_outbox ORDER BY id LIMIT ?`, pushLimit)
	if err != nil {
		return false, err
	}
	var entries []outboxEntry
	for rs.Next() {
		var en outboxEntry
		if err := rs.Scan(&en.id, &en.table, &en.key); err != nil {
			rs.Close()
			return false, err
		}
		entries = append(entries, en)
	}
	rs.Close()
	if err := rs.Err(); err != nil || len(entries) == 0 {
		return false, err
	}

	var rows []Row
	var sent []outboxEntry // entries whose row went into the request
	for _, en := range entries {
		row, err := e.loadRow(ctx, en)
		if err != nil {
			return false, err
		}
		if row != nil { // a row that is gone has nothing to send
			rows = append(rows, Row{Table: en.table, Row: row})
			sent = append(sent, en)
		}
	}
	var res PushResult
	if len(rows) > 0 {
		if res, err = e.client.Push(ctx, ws, rows); err != nil {
			return false, err
		}
	}
	now := e.now().UTC().Format(time.RFC3339)
	err = database.WithTx(ctx, e.db, func(tx *sql.Tx) error {
		ids := make([]string, len(entries))
		for i, en := range entries {
			ids[i] = fmt.Sprint(en.id)
		}
		// A row queued again meanwhile has a newer id and stays.
		if _, err := tx.ExecContext(ctx, `DELETE FROM sync_outbox WHERE id IN (`+strings.Join(ids, ",")+`)`); err != nil {
			return err
		}
		for _, en := range sent {
			if _, err := tx.ExecContext(ctx, `DELETE FROM sync_rejected WHERE table_name = ? AND row_pk = ?`, en.table, en.key); err != nil {
				return err
			}
		}
		for _, rj := range res.Rejected {
			pk, _ := json.Marshal(rj.PK)
			if _, err := tx.ExecContext(ctx, `INSERT INTO sync_rejected (table_name, row_pk, reason, at) VALUES (?, ?, ?, ?)
				ON CONFLICT (table_name, row_pk) DO UPDATE SET reason = excluded.reason, at = excluded.at`,
				rj.Table, string(pk), rj.Reason, now); err != nil {
				return err
			}
		}
		return nil
	})
	return len(entries) == pushLimit, err
}

// loadRow reads the current state of an outbox row; nil when it is gone.
func (e *Engine) loadRow(ctx context.Context, en outboxEntry) (map[string]any, error) {
	ti, err := e.info(ctx, e.db, en.table)
	if err != nil {
		return nil, nil // not a synchronized table: drop the entry
	}
	var pk map[string]any
	if err := json.Unmarshal([]byte(en.key), &pk); err != nil {
		return nil, nil
	}
	conds := make([]string, len(ti.pk))
	args := make([]any, len(ti.pk))
	for i, c := range ti.pk {
		conds[i], args[i] = c+" = ?", pk[c]
	}
	rs, err := e.db.QueryContext(ctx, `SELECT * FROM `+en.table+` WHERE `+strings.Join(conds, " AND "), args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	if !rs.Next() {
		return nil, rs.Err()
	}
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rs.Scan(ptrs...); err != nil {
		return nil, err
	}
	row := make(map[string]any, len(cols))
	for i, c := range cols {
		if b, ok := vals[i].([]byte); ok {
			vals[i] = string(b)
		}
		row[c] = vals[i]
	}
	return row, nil
}

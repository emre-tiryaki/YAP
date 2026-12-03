package syncclient

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
)

const pageLimit = 1000

// syncTables are the synchronized tables, parents first. Only these names
// ever reach SQL.
var syncTables = []string{
	"workspaces", "roles", "memberships", "teams", "team_members", "projects", "project_teams",
	"project_access", "plans", "plan_access", "statuses", "labels", "tasks", "task_assignees",
	"task_labels", "task_relations", "task_comments", "task_events",
}

type tableInfo struct {
	cols  []string
	types map[string]string
	pk    []string // in key order
}

// info reads (and caches) a synchronized table's columns from the schema.
func (e *Engine) info(ctx context.Context, q database.DBTX, table string) (*tableInfo, error) {
	if !slices.Contains(syncTables, table) {
		return nil, fmt.Errorf("unknown table %q", table)
	}
	if ti, ok := e.infos[table]; ok {
		return ti, nil
	}
	rows, err := q.QueryContext(ctx, `SELECT name, type, pk FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ti := &tableInfo{types: map[string]string{}}
	pks := map[int]string{}
	for rows.Next() {
		var name, typ string
		var pk int
		if err := rows.Scan(&name, &typ, &pk); err != nil {
			return nil, err
		}
		ti.cols = append(ti.cols, name)
		ti.types[name] = typ
		if pk > 0 {
			pks[pk] = name
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := 1; i <= len(pks); i++ {
		ti.pk = append(ti.pk, pks[i])
	}
	e.infos[table] = ti
	return ti, nil
}

// pkKey is the outbox key of a row: a JSON object of its primary key, keys sorted.
func pkKey(ti *tableInfo, row map[string]any) string {
	pk := make(map[string]any, len(ti.pk))
	for _, c := range ti.pk {
		pk[c] = row[c]
	}
	b, _ := json.Marshal(pk) // maps marshal with sorted keys
	return string(b)
}

type syncState struct {
	cursor, epoch int64
}

func (e *Engine) loadState(ctx context.Context, ws string) (syncState, error) {
	var st syncState
	err := e.db.QueryRowContext(ctx, `SELECT cursor, access_epoch FROM sync_state WHERE workspace_id = ?`, ws).Scan(&st.cursor, &st.epoch)
	if errors.Is(err, sql.ErrNoRows) {
		return st, nil
	}
	return st, err
}

func (e *Engine) setError(ctx context.Context, ws string, cause error) {
	_, _ = e.db.ExecContext(ctx, `INSERT INTO sync_state (workspace_id, last_error) VALUES (?, ?)
		ON CONFLICT (workspace_id) DO UPDATE SET last_error = excluded.last_error`, ws, cause.Error())
}

// PullFresh pulls one workspace from zero, also when a cursor of an earlier
// login is stored (its workspace row may have been deleted locally since).
func (e *Engine) PullFresh(ctx context.Context, ws string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, err := e.db.ExecContext(ctx, `DELETE FROM sync_state WHERE workspace_id = ?`, ws); err != nil {
		return err
	}
	_, err := e.pullWorkspace(ctx, ws)
	return err
}

// PullWorkspace pulls one workspace and tells the frontend when it changed.
func (e *Engine) PullWorkspace(ctx context.Context, ws string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	changed, err := e.pullWorkspace(ctx, ws)
	if changed {
		e.hub.Publish(Event{Kind: "changed", WS: ws})
	}
	return err
}

// PullOnce pulls every workspace of the account and drops the cache of team
// workspaces the account no longer has.
func (e *Engine) PullOnce(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	list, err := e.client.Workspaces(ctx)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	var first error
	for _, w := range list {
		have[w.ID] = true
		if changed, err := e.pullWorkspace(ctx, w.ID); err != nil {
			if errors.Is(err, ErrOffline) || errors.Is(err, ErrUnauthorized) || ctx.Err() != nil {
				return err
			}
			e.setError(ctx, w.ID, err)
			first = cmpErr(first, err)
		} else if changed {
			e.hub.Publish(Event{Kind: "changed", WS: w.ID})
		}
	}
	local, err := e.localTeamWorkspaces(ctx)
	if err != nil {
		return err
	}
	for _, id := range local {
		if have[id] {
			continue
		}
		if err := e.dropWorkspace(ctx, id); err != nil {
			return err
		}
		e.hub.Publish(Event{Kind: "changed", WS: id})
	}
	return first
}

func cmpErr(first, err error) error {
	if first != nil {
		return first
	}
	return err
}

func (e *Engine) localTeamWorkspaces(ctx context.Context) ([]string, error) {
	rows, err := e.db.QueryContext(ctx, `SELECT id FROM workspaces WHERE kind = 'team'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// dropWorkspace deletes the cache of a workspace the account lost.
func (e *Engine) dropWorkspace(ctx context.Context, ws string) error {
	return database.WithTx(ctx, e.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		if err := e.deleteCache(ctx, tx, ws); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM sync_state WHERE workspace_id = ?`, ws)
		return err
	})
}

// deleteCache deletes every synchronized row of a workspace, children first,
// and the users nobody shares a workspace with any more. Run it in a
// transaction with foreign keys deferred.
func (e *Engine) deleteCache(ctx context.Context, tx *sql.Tx, ws string) error {
	for _, t := range slices.Backward(syncTables) {
		col := "workspace_id"
		if t == "workspaces" {
			col = "id"
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+t+` WHERE `+col+` = ?`, ws); err != nil {
			return fmt.Errorf("delete cache %s: %w", t, err)
		}
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id <> ?
		AND id NOT IN (SELECT user_id FROM memberships) AND id NOT IN (SELECT user_id FROM user_settings)`, e.identity().UserID)
	return err
}

// fetch downloads every page of a workspace after its cursor. When the access
// epoch changed or the cursor is too old it pushes first (personal workspace),
// and starts again from zero with wipe set.
func (e *Engine) fetch(ctx context.Context, ws string, st syncState, personal bool) (pages []PullPage, wipe bool, err error) {
	since := st.cursor
	for {
		pages = pages[:0]
		restart := false
		for len(pages) == 0 || pages[len(pages)-1].More {
			page, err := e.client.Pull(ctx, ws, since, pageLimit)
			reset := errors.Is(err, ErrResync) || (err == nil && len(pages) == 0 && since > 0 && page.AccessEpoch != st.epoch)
			if reset && !wipe {
				if personal {
					if err := e.pushAll(ctx); err != nil {
						return nil, false, err
					}
				}
				wipe, since, restart = true, 0, true
				break
			}
			if err != nil {
				return nil, false, err
			}
			pages = append(pages, page)
			since = page.NextCursor
		}
		if !restart {
			return pages, wipe, nil
		}
	}
}

// pullWorkspace reports whether it changed local rows. The caller holds e.mu.
func (e *Engine) pullWorkspace(ctx context.Context, ws string) (bool, error) {
	personal := ws == e.identity().WorkspaceID
	st, err := e.loadState(ctx, ws)
	if err != nil {
		return false, err
	}
	pages, wipe, err := e.fetch(ctx, ws, st, personal)
	if err != nil {
		return false, err
	}
	last := pages[len(pages)-1]
	changed := wipe
	skipped := 0
	err = database.WithTx(ctx, e.db, func(tx *sql.Tx) error {
		changed, skipped = wipe, 0
		// The rows of a page may reference parents that come later.
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE sync_apply SET active = 1`); err != nil {
			return err
		}
		if wipe {
			if err := e.deleteCache(ctx, tx, ws); err != nil {
				return err
			}
		}
		for _, p := range pages {
			if err := e.applyUsers(ctx, tx, p.Users); err != nil {
				return err
			}
			for _, r := range p.Rows {
				applied, skip, err := e.applyRow(ctx, tx, r, personal)
				if err != nil {
					return err
				}
				changed = changed || applied
				if skip {
					skipped++
				}
			}
		}
		// A row skipped for a local unique clash must come again later:
		// start from zero next time instead of moving the cursor past it.
		// shortcut: every round re-pulls the whole workspace while the clash lasts; upgrade to a per-row retry list if clashes stay common.
		cursor := last.NextCursor
		if skipped > 0 {
			cursor = 0
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sync_state (workspace_id, cursor, access_epoch, last_pull_at, last_error)
			VALUES (?, ?, ?, ?, NULL) ON CONFLICT (workspace_id) DO UPDATE SET cursor = excluded.cursor,
			access_epoch = excluded.access_epoch, last_pull_at = excluded.last_pull_at, last_error = NULL`,
			ws, cursor, last.AccessEpoch, e.now().UTC().Format(time.RFC3339)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE sync_apply SET active = 0`)
		return err
	})
	return changed, err
}

func (e *Engine) applyUsers(ctx context.Context, tx *sql.Tx, users []User) error {
	for _, u := range users {
		if _, err := tx.ExecContext(ctx, `INSERT INTO users (id, display_name, created_at, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET display_name = excluded.display_name, updated_at = excluded.updated_at`,
			u.ID, u.DisplayName, u.UpdatedAt, u.UpdatedAt); err != nil {
			return fmt.Errorf("apply user: %w", err)
		}
	}
	return nil
}

// applyRow upserts one pulled row. skip is set when a local constraint refused
// it (the local data stays as it is).
func (e *Engine) applyRow(ctx context.Context, tx *sql.Tx, r Row, personal bool) (applied, skip bool, err error) {
	ti, err := e.info(ctx, tx, r.Table)
	if err != nil {
		return false, false, nil // a table this version does not know
	}
	if personal {
		// The local edit is newer by arrival: it is pushed next and comes back.
		var pending int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM sync_outbox WHERE table_name = ? AND row_pk = ?`,
			r.Table, pkKey(ti, r.Row)).Scan(&pending); err != nil {
			return false, false, err
		}
		if pending > 0 {
			return false, false, nil
		}
	}
	var cols, marks, sets []string
	var args []any
	for _, c := range ti.cols {
		v, ok := r.Row[c]
		if !ok {
			continue
		}
		cv, err := columnValue(ti.types[c], v)
		if err != nil {
			return false, false, fmt.Errorf("%s.%s: %w", r.Table, c, err)
		}
		cols, marks, args = append(cols, c), append(marks, "?"), append(args, cv)
		if !slices.Contains(ti.pk, c) {
			sets = append(sets, c+" = excluded."+c)
		}
	}
	q := `INSERT INTO ` + r.Table + ` (` + strings.Join(cols, ", ") + `) VALUES (` + strings.Join(marks, ", ") +
		`) ON CONFLICT (` + strings.Join(ti.pk, ", ") + `) DO `
	if len(sets) == 0 {
		q += `NOTHING`
	} else {
		q += `UPDATE SET ` + strings.Join(sets, ", ")
	}
	if _, err := tx.ExecContext(ctx, `SAVEPOINT apply_row`); err != nil {
		return false, false, err
	}
	if _, err := tx.ExecContext(ctx, q, args...); err != nil {
		if _, rbErr := tx.ExecContext(ctx, `ROLLBACK TO apply_row`); rbErr != nil {
			return false, false, rbErr
		}
		_, _ = tx.ExecContext(ctx, `RELEASE apply_row`)
		if database.IsConstraint(err) {
			return false, true, nil
		}
		return false, false, fmt.Errorf("apply %s: %w", r.Table, err)
	}
	_, err = tx.ExecContext(ctx, `RELEASE apply_row`)
	return err == nil, false, err
}

// columnValue converts a decoded JSON value (numbers are json.Number) to what
// SQLite stores in a column of the given declared type.
func columnValue(typ string, v any) (any, error) {
	switch x := v.(type) {
	case nil, string:
		return x, nil
	case json.Number:
		if typ == "INTEGER" {
			if n, err := x.Int64(); err == nil {
				return n, nil
			}
			f, err := x.Float64()
			return int64(f), err
		}
		return x.String(), nil
	case bool:
		if x {
			return int64(1), nil
		}
		return int64(0), nil
	}
	return nil, fmt.Errorf("unsupported value %T", v)
}

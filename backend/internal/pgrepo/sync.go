package pgrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Where a synchronized row's visibility comes from.
const (
	scopeAlways  = iota // workspace, roles, memberships, teams, team_members
	scopeProject        // the projects table itself
	scopeInProj         // a project_id column
	scopePlan           // the plans table itself
	scopeInPlan         // a plan_id column (tasks included)
	scopeInTask         // a task_id column
	scopeRelated        // task_id and related_task_id
)

type syncTable struct {
	name     string
	scope    int
	teamOnly bool     // never pushed: only team workspaces have these
	cols     []string // every column except server_seq, in table order
	pk       []string
}

// wsCol is the column that holds the workspace of a row.
func (t *syncTable) wsCol() string {
	if t.name == "workspaces" {
		return "id"
	}
	return "workspace_id"
}

// syncTables lists the synchronized tables parents first; pull returns the
// rows of one transaction in this order.
func syncTables() []*syncTable {
	return []*syncTable{
		{name: "workspaces", scope: scopeAlways},
		{name: "roles", scope: scopeAlways},
		{name: "memberships", scope: scopeAlways},
		{name: "teams", scope: scopeAlways, teamOnly: true},
		{name: "team_members", scope: scopeAlways, teamOnly: true},
		{name: "projects", scope: scopeProject},
		{name: "project_teams", scope: scopeInProj, teamOnly: true},
		{name: "project_access", scope: scopeInProj, teamOnly: true},
		{name: "plans", scope: scopePlan},
		{name: "plan_access", scope: scopeInPlan, teamOnly: true},
		{name: "statuses", scope: scopeInPlan},
		{name: "labels", scope: scopeInProj},
		{name: "tasks", scope: scopeInPlan},
		{name: "task_assignees", scope: scopeInTask},
		{name: "task_labels", scope: scopeInTask},
		{name: "task_relations", scope: scopeRelated},
		{name: "task_comments", scope: scopeInTask},
		{name: "task_events", scope: scopeInTask},
	}
}

type SyncRepository struct {
	tables []*syncTable
	byName map[string]*syncTable
}

// NewSyncRepository reads the column and primary key lists of the
// synchronized tables from the database, so they cannot drift from the schema.
func NewSyncRepository(ctx context.Context, db *sql.DB) (*SyncRepository, error) {
	r := &SyncRepository{tables: syncTables(), byName: map[string]*syncTable{}}
	names := make([]string, len(r.tables))
	for i, t := range r.tables {
		r.byName[t.name] = t
		names[i] = t.name
	}
	load := func(q string, add func(t *syncTable, col string)) error {
		rows, err := db.QueryContext(ctx, q, names)
		if err != nil {
			return fmt.Errorf("read sync columns: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var table, col string
			if err := rows.Scan(&table, &col); err != nil {
				return err
			}
			add(r.byName[table], col)
		}
		return rows.Err()
	}
	err := load(`SELECT table_name, column_name FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = ANY($1::text[]) AND column_name <> 'server_seq'
		ORDER BY table_name, ordinal_position`,
		func(t *syncTable, c string) { t.cols = append(t.cols, c) })
	if err != nil {
		return nil, err
	}
	err = load(`SELECT tc.table_name, kcu.column_name
		FROM information_schema.table_constraints tc
		JOIN information_schema.key_column_usage kcu
		  ON kcu.constraint_name = tc.constraint_name AND kcu.table_schema = tc.table_schema AND kcu.table_name = tc.table_name
		WHERE tc.table_schema = current_schema() AND tc.constraint_type = 'PRIMARY KEY' AND tc.table_name = ANY($1::text[])
		ORDER BY tc.table_name, kcu.ordinal_position`,
		func(t *syncTable, c string) { t.pk = append(t.pk, c) })
	if err != nil {
		return nil, err
	}
	for _, t := range r.tables {
		if len(t.cols) == 0 || len(t.pk) == 0 {
			return nil, fmt.Errorf("sync table %s not found in the schema", t.name)
		}
	}
	return r, nil
}

func quote(parts ...string) string { return pgx.Identifier(parts).Sanitize() }

func (t *syncTable) colList(alias string) string {
	out := make([]string, len(t.cols))
	for i, c := range t.cols {
		out[i] = quote(alias, c)
	}
	return strings.Join(out, ", ")
}

// visibility returns a SQL condition on the table aliased x that holds when
// the viewer may see the row. ph are the placeholders of the viewer's values.
func (t *syncTable) visibility(ph [3]string) string {
	vp := accessCheck("p", "project_access", "project_id", ph)
	vpl := accessCheck("pl", "plan_access", "plan_id", ph)
	inTask := func(col string) string {
		return `EXISTS (SELECT 1 FROM tasks t JOIN plans pl ON pl.id = t.plan_id JOIN projects p ON p.id = t.project_id
			WHERE t.id = x.` + col + ` AND ` + vp + ` AND ` + vpl + `)`
	}
	switch t.scope {
	case scopeProject:
		return accessCheck("x", "project_access", "project_id", ph)
	case scopeInProj:
		return `EXISTS (SELECT 1 FROM projects p WHERE p.id = x.project_id AND ` + vp + `)`
	case scopePlan:
		return `EXISTS (SELECT 1 FROM projects p WHERE p.id = x.project_id AND ` + vp + `) AND ` +
			accessCheck("x", "plan_access", "plan_id", ph)
	case scopeInPlan:
		return `EXISTS (SELECT 1 FROM plans pl JOIN projects p ON p.id = pl.project_id WHERE pl.id = x.plan_id AND ` + vp + ` AND ` + vpl + `)`
	case scopeInTask:
		return inTask("task_id")
	case scopeRelated:
		return inTask("task_id") + ` AND ` + inTask("related_task_id")
	}
	return "TRUE"
}

// seqUnion selects expr from every table's rows of the workspace ($1) with a
// server_seq above the cursor ($2).
func (r *SyncRepository) seqUnion(expr string, extra string) string {
	parts := make([]string, len(r.tables))
	for i, t := range r.tables {
		parts[i] = `SELECT ` + expr + ` FROM ` + quote(t.name) + ` WHERE ` + quote(t.wsCol()) + ` = $1 AND server_seq > $2` + extra
	}
	return strings.Join(parts, " UNION ALL ")
}

type pulledRow struct {
	seq   int64
	table int
	row   model.SyncRow
}

// Pull returns the rows with since < server_seq <= upto, where upto is the
// limit-th smallest sequence above since, so a transaction is never split
// (a page may exceed limit). Run it in one snapshot.
func (r *SyncRepository) Pull(ctx context.Context, q database.DBTX, ws string, v model.Viewer, since int64, limit int) (model.PullPage, error) {
	page := model.PullPage{NextCursor: since}

	seqs, err := q.QueryContext(ctx, `SELECT s FROM (`+r.seqUnion("server_seq AS s", "")+`) u ORDER BY s LIMIT $3`, ws, since, limit)
	if err != nil {
		return page, fmt.Errorf("pull seqs: %w", err)
	}
	var upto int64
	n := 0
	for seqs.Next() {
		n++
		if err := seqs.Scan(&upto); err != nil {
			seqs.Close()
			return page, err
		}
	}
	seqs.Close()
	if err := seqs.Err(); err != nil {
		return page, err
	}
	if n > 0 {
		page.NextCursor = upto
		if n == limit {
			err := q.QueryRowContext(ctx, `SELECT EXISTS (`+r.seqUnion("1", " AND server_seq > $3")+`)`, ws, since, upto).Scan(&page.More)
			if err != nil {
				return page, fmt.Errorf("pull more: %w", err)
			}
		}
	}

	var out []pulledRow
	if n > 0 {
		for i, t := range r.tables {
			rows, err := r.pullTable(ctx, q, t, i, ws, v, since, upto)
			if err != nil {
				return page, err
			}
			out = append(out, rows...)
		}
		sort.SliceStable(out, func(a, b int) bool {
			if out[a].seq != out[b].seq {
				return out[a].seq < out[b].seq
			}
			return out[a].table < out[b].table
		})
	}
	page.Rows = make([]model.SyncRow, len(out))
	for i, p := range out {
		page.Rows[i] = p.row
	}

	// shortcut: sends all member users each page; fine for tens of members
	users, err := q.QueryContext(ctx, `SELECT u.id, u.display_name, u.updated_at FROM users u
		WHERE EXISTS (SELECT 1 FROM memberships m WHERE m.user_id = u.id AND m.workspace_id = $1) ORDER BY u.id`, ws)
	if err != nil {
		return page, fmt.Errorf("pull users: %w", err)
	}
	defer users.Close()
	page.Users = []model.SyncUser{}
	for users.Next() {
		var u model.SyncUser
		if err := users.Scan(&u.ID, &u.DisplayName, &u.UpdatedAt); err != nil {
			return page, err
		}
		page.Users = append(page.Users, u)
	}
	if err := users.Err(); err != nil {
		return page, err
	}
	if err := q.QueryRowContext(ctx, `SELECT access_epoch FROM workspace_sync WHERE workspace_id = $1`, ws).Scan(&page.AccessEpoch); err != nil {
		return page, fmt.Errorf("pull epoch: %w", err)
	}
	return page, nil
}

func (r *SyncRepository) pullTable(ctx context.Context, q database.DBTX, t *syncTable, idx int, ws string, v model.Viewer, since, upto int64) ([]pulledRow, error) {
	var a args
	wsP, sinceP, uptoP := a.add(ws), a.add(since), a.add(upto)
	cond := "TRUE" // an unused placeholder would have no type
	if t.scope != scopeAlways {
		cond = t.visibility(a.viewer(v))
	}
	order := []string{"x.server_seq"}
	for _, c := range t.pk {
		order = append(order, quote("x", c))
	}
	rows, err := a.query(ctx, q, `SELECT `+t.colList("x")+`, x.server_seq FROM `+quote(t.name)+` x
		WHERE x.`+quote(t.wsCol())+` = `+wsP+` AND x.server_seq > `+sinceP+` AND x.server_seq <= `+uptoP+` AND (`+cond+`)
		ORDER BY `+strings.Join(order, ", "))
	if err != nil {
		return nil, fmt.Errorf("pull %s: %w", t.name, err)
	}
	defer rows.Close()
	var out []pulledRow
	for rows.Next() {
		vals := make([]any, len(t.cols)+1)
		ptrs := make([]any, len(vals))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, fmt.Errorf("scan %s: %w", t.name, err)
		}
		m := make(map[string]any, len(t.cols))
		for i, c := range t.cols {
			m[c] = vals[i]
		}
		out = append(out, pulledRow{seq: vals[len(t.cols)].(int64), table: idx, row: model.SyncRow{Table: t.name, Row: m}})
	}
	return out, rows.Err()
}

func (*SyncRepository) PurgedBefore(ctx context.Context, q database.DBTX, ws string) (int64, error) {
	var n int64
	err := q.QueryRowContext(ctx, `SELECT purged_before_seq FROM workspace_sync WHERE workspace_id = $1`, ws).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("purge watermark: %w", err)
	}
	return n, nil
}

// Push reasons.
const (
	reasonNotAllowed  = "not_allowed"
	reasonInvalidRow  = "invalid_row"
	reasonMismatch    = "workspace_mismatch"
	reasonConflict    = "conflict"
	reasonForeignKey  = "foreign_key"
	reasonUnique      = "unique"
	reasonCheck       = "check"
	maxFKPasses       = 1000
	savepointName     = "sync_row"
	sqlstateFK        = "23503"
	sqlstateUnique    = "23505"
	sqlstateNotNull   = "23502"
	sqlstateCheck     = "23514"
	sqlstateDataClass = "22"
)

type pushItem struct {
	table *syncTable
	cols  []string
	vals  []any
	row   map[string]any
}

// Push upserts the rows in the open transaction. Every row has its own
// savepoint; rows that fail on a foreign key are retried after the others, so
// the order of the batch does not matter. Anything else unexpected fails the
// whole push.
func (r *SyncRepository) Push(ctx context.Context, tx *sql.Tx, s model.Session, rows []model.SyncRow) (model.PushResult, error) {
	res := model.PushResult{Rejected: []model.PushReject{}}
	if _, err := tx.ExecContext(ctx, `SET CONSTRAINTS ALL IMMEDIATE`); err != nil {
		return res, fmt.Errorf("set constraints: %w", err)
	}
	var pending []pushItem
	for _, row := range rows {
		it, reason := r.checkRow(s, row)
		if reason != "" {
			res.Rejected = append(res.Rejected, r.reject(row, reason))
			continue
		}
		pending = append(pending, it)
	}
	for pass := 0; len(pending) > 0 && pass < maxFKPasses; pass++ {
		var retry []pushItem
		accepted := 0
		for _, it := range pending {
			reason, err := r.applyRow(ctx, tx, it)
			switch {
			case err != nil:
				return res, err
			case reason == reasonForeignKey:
				retry = append(retry, it)
			case reason != "":
				res.Rejected = append(res.Rejected, r.reject(model.SyncRow{Table: it.table.name, Row: it.row}, reason))
			default:
				accepted++
			}
		}
		res.Accepted += accepted
		pending = retry
		if accepted == 0 {
			break
		}
	}
	for _, it := range pending {
		res.Rejected = append(res.Rejected, r.reject(model.SyncRow{Table: it.table.name, Row: it.row}, reasonForeignKey))
	}
	var seq sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT current_setting($1, true)`, "yap.seq_"+strings.ReplaceAll(s.WorkspaceID, "-", "_")).Scan(&seq)
	if err != nil {
		return res, fmt.Errorf("read push seq: %w", err)
	}
	if seq.Valid && seq.String != "" {
		if res.Cursor, err = strconv.ParseInt(seq.String, 10, 64); err != nil {
			return res, fmt.Errorf("parse push seq: %w", err)
		}
	}
	return res, nil
}

func (r *SyncRepository) reject(row model.SyncRow, reason string) model.PushReject {
	pk := map[string]any{}
	if t := r.byName[row.Table]; t != nil {
		for _, c := range t.pk {
			if v, ok := row.Row[c]; ok {
				pk[c] = v
			}
		}
	}
	return model.PushReject{Table: row.Table, PK: pk, Reason: reason}
}

// checkRow validates a pushed row against the table lists and the rules of a
// personal workspace; it returns the reason of a rejection or "".
func (r *SyncRepository) checkRow(s model.Session, row model.SyncRow) (pushItem, string) {
	t := r.byName[row.Table]
	if t == nil || t.teamOnly {
		return pushItem{}, reasonNotAllowed
	}
	known := make(map[string]bool, len(t.cols))
	for _, c := range t.cols {
		known[c] = true
	}
	it := pushItem{table: t, row: row.Row}
	for c, v := range row.Row {
		nv, ok := normalizeValue(v)
		if !known[c] || !ok {
			return pushItem{}, reasonInvalidRow
		}
		it.cols = append(it.cols, c)
		it.vals = append(it.vals, nv)
		it.row[c] = nv
	}
	sort.Sort(byCol{&it})
	for _, c := range t.pk {
		if row.Row[c] == nil {
			return pushItem{}, reasonInvalidRow
		}
	}
	if len(it.cols) == len(t.pk) {
		return pushItem{}, reasonInvalidRow
	}
	if row.Row[t.wsCol()] != s.WorkspaceID {
		return pushItem{}, reasonMismatch
	}
	if k, ok := row.Row["kind"]; ok && t.name == "workspaces" && k != model.KindPersonal {
		return pushItem{}, reasonInvalidRow
	}
	if u, ok := row.Row["user_id"]; ok && t.name == "memberships" && u != s.UserID {
		return pushItem{}, reasonInvalidRow
	}
	return it, ""
}

type byCol struct{ it *pushItem }

func (b byCol) Len() int           { return len(b.it.cols) }
func (b byCol) Less(i, j int) bool { return b.it.cols[i] < b.it.cols[j] }
func (b byCol) Swap(i, j int) {
	b.it.cols[i], b.it.cols[j] = b.it.cols[j], b.it.cols[i]
	b.it.vals[i], b.it.vals[j] = b.it.vals[j], b.it.vals[i]
}

// normalizeValue accepts the JSON values a column can hold: string, integer, null.
func normalizeValue(v any) (any, bool) {
	switch x := v.(type) {
	case nil, string, int64:
		return x, true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case float64:
		n := int64(x)
		return n, float64(n) == x
	}
	return nil, false
}

// applyRow upserts one row inside its own savepoint. It returns a reject
// reason (reasonForeignKey asks for a retry) or an error that aborts the push.
func (r *SyncRepository) applyRow(ctx context.Context, tx *sql.Tx, it pushItem) (string, error) {
	t := it.table
	isPK := map[string]bool{}
	pkCols := make([]string, len(t.pk))
	for i, c := range t.pk {
		isPK[c] = true
		pkCols[i] = quote(c)
	}
	var cols, ph, sets []string
	for i, c := range it.cols {
		cols = append(cols, quote(c))
		ph = append(ph, fmt.Sprintf("$%d", i+1))
		if !isPK[c] {
			sets = append(sets, quote(c)+" = EXCLUDED."+quote(c))
		}
	}
	// The WHERE keeps a row id owned by another workspace from being overwritten.
	q := `INSERT INTO ` + quote(t.name) + ` (` + strings.Join(cols, ", ") + `) VALUES (` + strings.Join(ph, ", ") + `)
		ON CONFLICT (` + strings.Join(pkCols, ", ") + `) DO UPDATE SET ` + strings.Join(sets, ", ") + `
		WHERE ` + quote(t.name, t.wsCol()) + ` = EXCLUDED.` + quote(t.wsCol())

	if _, err := tx.ExecContext(ctx, `SAVEPOINT `+savepointName); err != nil {
		return "", fmt.Errorf("savepoint: %w", err)
	}
	res, err := tx.ExecContext(ctx, q, it.vals...)
	if err == nil {
		if _, err := tx.ExecContext(ctx, `RELEASE SAVEPOINT `+savepointName); err != nil {
			return "", fmt.Errorf("release savepoint: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return reasonConflict, nil
		}
		return "", nil
	}
	if _, rbErr := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT `+savepointName); rbErr != nil {
		return "", fmt.Errorf("rollback savepoint: %w", rbErr)
	}
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		return "", fmt.Errorf("push %s: %w", t.name, err)
	}
	switch {
	case pe.Code == sqlstateFK:
		return reasonForeignKey, nil
	case pe.Code == sqlstateUnique:
		return reasonUnique, nil
	case pe.Code == sqlstateCheck || pe.Code == sqlstateNotNull:
		return reasonCheck, nil
	case strings.HasPrefix(pe.Code, sqlstateDataClass): // a number or text the column cannot hold
		return reasonInvalidRow, nil
	}
	return "", fmt.Errorf("push %s: %w", t.name, err)
}

func (*SyncRepository) PurgeWorkspaces(ctx context.Context, q database.DBTX) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT workspace_id FROM workspace_sync ORDER BY workspace_id`)
	if err != nil {
		return nil, fmt.Errorf("purge workspaces: %w", err)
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

// PurgeWorkspace deletes the old soft-deleted rows of one workspace (see
// SyncService.Purge) and raises the watermark to the highest seq it removed.
func (*SyncRepository) PurgeWorkspace(ctx context.Context, tx *sql.Tx, ws, cutoff string) error {
	var maxSeq int64
	del := func(from, where string, params ...any) error {
		var n int64
		err := tx.QueryRowContext(ctx, `WITH d AS (DELETE FROM `+from+` WHERE workspace_id = $1 AND `+where+` RETURNING server_seq)
			SELECT COALESCE(max(server_seq), 0) FROM d`, append([]any{ws}, params...)...).Scan(&n)
		if err != nil {
			return fmt.Errorf("purge %s: %w", from, err)
		}
		maxSeq = max(maxSeq, n)
		return nil
	}
	for _, t := range []string{"task_labels", "task_relations", "project_access", "plan_access"} {
		if err := del(t, `removed_at < $2`, cutoff); err != nil {
			return err
		}
	}
	if err := del("task_comments", `deleted_at < $2`, cutoff); err != nil {
		return err
	}

	// A task with a child that stays cannot go (the child's foreign key).
	rows, err := tx.QueryContext(ctx, `WITH RECURSIVE blocked(id) AS (
			SELECT parent_id FROM tasks WHERE workspace_id = $1 AND parent_id IS NOT NULL AND (deleted_at IS NULL OR deleted_at >= $2)
			UNION
			SELECT t.parent_id FROM tasks t JOIN blocked b ON t.id = b.id WHERE t.parent_id IS NOT NULL
		)
		SELECT id FROM tasks WHERE workspace_id = $1 AND deleted_at < $2 AND id NOT IN (SELECT id FROM blocked)`, ws, cutoff)
	if err != nil {
		return fmt.Errorf("purge tasks: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) > 0 {
		for _, t := range []string{"task_assignees", "task_labels", "task_comments", "task_events"} {
			if err := del(t, `task_id = ANY($2::text[])`, ids); err != nil {
				return err
			}
		}
		if err := del("task_relations", `(task_id = ANY($2::text[]) OR related_task_id = ANY($2::text[]))`, ids); err != nil {
			return err
		}
		if err := del("tasks", `id = ANY($2::text[])`, ids); err != nil {
			return err
		}
	}
	if maxSeq > 0 {
		_, err := tx.ExecContext(ctx, `UPDATE workspace_sync SET purged_before_seq = GREATEST(purged_before_seq, $2) WHERE workspace_id = $1`, ws, maxSeq)
		if err != nil {
			return fmt.Errorf("purge watermark: %w", err)
		}
	}
	return nil
}

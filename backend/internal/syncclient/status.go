package syncclient

import (
	"context"
	"encoding/json"
)

// Tick runs one round of the loop: a push when the outbox has rows, and a
// pull when asked. It reports whether the engine stopped (logged out).
func (e *Engine) Tick(ctx context.Context, pull bool) bool {
	return e.sync(ctx, func() {}, pull)
}

type RejectedRow struct {
	Table  string          `json:"table"`
	PK     json.RawMessage `json:"pk"`
	Reason string          `json:"reason"`
	At     string          `json:"at"`
}

type WorkspaceStatus struct {
	WorkspaceID string        `json:"workspace_id"`
	State       string        `json:"state"` // synced, pending, offline, error, rejected
	Pending     int           `json:"pending"`
	LastPullAt  *string       `json:"last_pull_at"`
	LastError   *string       `json:"last_error"`
	Rejected    []RejectedRow `json:"rejected"`
}

type Status struct {
	State      string            `json:"state"` // off, logged_out, offline, syncing, ok
	Workspaces []WorkspaceStatus `json:"workspaces"`
}

// State is the overall state; off means no account on this device (or no server).
func (e *Engine) State(ctx context.Context) string {
	var n int
	if !e.Configured() || e.db.QueryRowContext(ctx, `SELECT count(*) FROM local_account`).Scan(&n) != nil || n == 0 {
		return "off"
	}
	switch {
	case e.Token() == "":
		return "logged_out"
	case e.offline.Load():
		return "offline"
	case e.busy.Load():
		return "syncing"
	}
	return "ok"
}

func (e *Engine) publishState(ctx context.Context) {
	s := e.State(ctx)
	e.stateMu.Lock()
	changed := s != e.lastState
	e.lastState = s
	e.stateMu.Unlock()
	if changed {
		e.hub.Publish(Event{Kind: "status", State: s})
	}
}

// Status lists the sync state of every workspace of the device's user.
func (e *Engine) Status(ctx context.Context) (Status, error) {
	st := Status{State: e.State(ctx), Workspaces: []WorkspaceStatus{}}
	me := e.identity()
	rs, err := e.db.QueryContext(ctx, `SELECT w.id, s.last_pull_at, s.last_error
		FROM workspaces w
		JOIN memberships m ON m.workspace_id = w.id AND m.user_id = ? AND m.left_at IS NULL
		LEFT JOIN sync_state s ON s.workspace_id = w.id
		WHERE w.deleted_at IS NULL ORDER BY w.created_at, w.id`, me.UserID)
	if err != nil {
		return st, err
	}
	defer rs.Close()
	for rs.Next() {
		var w WorkspaceStatus
		if err := rs.Scan(&w.WorkspaceID, &w.LastPullAt, &w.LastError); err != nil {
			return st, err
		}
		w.Rejected = []RejectedRow{}
		st.Workspaces = append(st.Workspaces, w)
	}
	if err := rs.Err(); err != nil {
		return st, err
	}
	for i := range st.Workspaces {
		w := &st.Workspaces[i]
		if w.WorkspaceID == me.WorkspaceID {
			if err := e.personalStatus(ctx, w); err != nil {
				return st, err
			}
		}
		switch {
		case len(w.Rejected) > 0:
			w.State = "rejected"
		case w.LastError != nil && *w.LastError != "":
			w.State = "error"
		case st.State == "offline":
			w.State = "offline"
		case w.Pending > 0:
			w.State = "pending"
		default:
			w.State = "synced"
		}
	}
	return st, nil
}

func (e *Engine) personalStatus(ctx context.Context, w *WorkspaceStatus) error {
	if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM sync_outbox`).Scan(&w.Pending); err != nil {
		return err
	}
	rs, err := e.db.QueryContext(ctx, `SELECT table_name, row_pk, reason, at FROM sync_rejected ORDER BY at, table_name, row_pk`)
	if err != nil {
		return err
	}
	defer rs.Close()
	for rs.Next() {
		var r RejectedRow
		var pk string
		if err := rs.Scan(&r.Table, &pk, &r.Reason, &r.At); err != nil {
			return err
		}
		r.PK = json.RawMessage(pk)
		w.Rejected = append(w.Rejected, r)
	}
	return rs.Err()
}

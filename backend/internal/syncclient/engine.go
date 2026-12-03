package syncclient

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

const (
	pushEvery  = 2 * time.Second
	pullEvery  = 30 * time.Second
	sseBackoff = 5 * time.Second

	offlineAfter = 60 * time.Second
)

// TokenStore keeps the server token outside the database (the OS keychain).
// Get returns model.ErrNoCredential when there is none.
type TokenStore interface {
	Get(userID string) (string, error)
	Set(userID, token string) error
	Delete(userID string) error
}

// Engine pushes the personal workspace and pulls every workspace of the
// account while the device is logged in.
type Engine struct {
	// ManualRounds keeps Start from running the loop: tests drive the rounds
	// themselves with PushOnce, PullOnce and Tick.
	ManualRounds bool

	db        *sql.DB
	client    *Client
	serverURL string
	identity  func() model.Session
	tokens    TokenStore
	hub       *Hub
	base      context.Context
	now       func() time.Time

	mu    sync.Mutex // one push or pull at a time
	infos map[string]*tableInfo

	token atomic.Pointer[string]

	runMu  sync.Mutex // guards cancel and done
	cancel context.CancelFunc
	done   chan struct{}

	nudge   chan struct{}
	offline atomic.Bool
	busy    atomic.Bool

	lastOK atomic.Int64 // unix nanoseconds of the last answer from the server
	failed atomic.Bool  // the last call failed (network or 5xx)

	stateMu   sync.Mutex
	lastState string
}

// NewEngine makes an engine; nothing runs until Start. An empty serverURL
// turns the account features off.
func NewEngine(base context.Context, db *sql.DB, serverURL string, identity func() model.Session, tokens TokenStore, hub *Hub) *Engine {
	e := &Engine{db: db, serverURL: serverURL, identity: identity, tokens: tokens, hub: hub, base: base,
		now: time.Now, infos: map[string]*tableInfo{}, nudge: make(chan struct{}, 1)}
	e.client = NewClient(serverURL, e.Token)
	e.client.note = e.note
	return e
}

// SetClock replaces the clock Offline reads; for tests, call it before use.
func (e *Engine) SetClock(now func() time.Time) { e.now = now }

func (e *Engine) note(ok bool) {
	if ok {
		e.lastOK.Store(e.now().UnixNano())
	}
	e.failed.Store(!ok)
}

// Offline is true when the last server call failed and none succeeded in the
// last 60 seconds: team workspaces turn read-only.
func (e *Engine) Offline() bool {
	return e.failed.Load() && e.now().Sub(time.Unix(0, e.lastOK.Load())) >= offlineAfter
}

func (e *Engine) Client() *Client { return e.client }

func (e *Engine) Configured() bool { return e.serverURL != "" }

// Token is the token requests carry; empty while logged out.
func (e *Engine) Token() string {
	if t := e.token.Load(); t != nil {
		return *t
	}
	return ""
}

// SetToken changes the token and tells the frontend when that changes the state.
func (e *Engine) SetToken(t string) {
	e.token.Store(&t)
	e.publishState(e.base)
}

// Resume starts the engine at boot when the device is logged in and its
// keychain still holds the token.
func (e *Engine) Resume() {
	var userID string
	err := e.db.QueryRowContext(e.base, `SELECT user_id FROM local_account`).Scan(&userID)
	if err != nil || !e.Configured() {
		return
	}
	tok, err := e.tokens.Get(userID)
	if err != nil {
		if !errors.Is(err, model.ErrNoCredential) {
			slog.Error("sync token", "error", err)
		}
		return
	}
	e.SetToken(tok)
	e.Start()
}

// Start runs the loop with the current token (see SetToken).
func (e *Engine) Start() {
	e.runMu.Lock()
	defer e.runMu.Unlock()
	e.stopLocked()
	if e.ManualRounds {
		return
	}
	ctx, cancel := context.WithCancel(e.base)
	done := make(chan struct{})
	e.cancel, e.done = cancel, done
	go func() {
		defer close(done)
		e.run(ctx, cancel)
	}()
}

// Stop ends the loop and waits for it.
func (e *Engine) Stop() {
	e.runMu.Lock()
	defer e.runMu.Unlock()
	e.stopLocked()
}

func (e *Engine) stopLocked() {
	if e.cancel != nil {
		e.cancel()
		<-e.done
		e.cancel = nil
	}
}

func (e *Engine) run(ctx context.Context, cancel context.CancelFunc) {
	go e.stream(ctx, cancel)
	push, pull := time.NewTicker(pushEvery), time.NewTicker(pullEvery)
	defer push.Stop()
	defer pull.Stop()
	if e.sync(ctx, cancel, true) {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-push.C:
			if e.sync(ctx, cancel, false) {
				return
			}
		case <-pull.C:
			if e.sync(ctx, cancel, true) {
				return
			}
		case <-e.nudge:
			if e.sync(ctx, cancel, true) {
				return
			}
		}
	}
}

// sync pushes a non-empty outbox, then pulls when asked (or right after a
// push). It reports whether the engine must stop.
func (e *Engine) sync(ctx context.Context, cancel context.CancelFunc, pull bool) bool {
	var pending int
	_ = e.db.QueryRowContext(ctx, `SELECT count(*) FROM sync_outbox`).Scan(&pending)
	if pending == 0 && !pull {
		return false
	}
	e.busy.Store(true)
	defer func() { e.busy.Store(false); e.publishState(ctx) }()
	if pending > 0 {
		if stop := e.handle(ctx, cancel, e.PushOnce(ctx)); stop {
			return true
		}
		pull = true
	}
	if pull {
		return e.handle(ctx, cancel, e.PullOnce(ctx))
	}
	return false
}

// handle sorts an error into offline, logged out or a failure to log; it
// reports whether the engine must stop.
func (e *Engine) handle(ctx context.Context, cancel context.CancelFunc, err error) bool {
	switch {
	case err == nil:
		e.offline.Store(false)
	case ctx.Err() != nil:
	case errors.Is(err, ErrUnauthorized):
		e.loggedOut(cancel)
		return true
	case errors.Is(err, ErrOffline):
		e.offline.Store(true)
	default:
		slog.Error("sync failed", "error", err)
	}
	return false
}

// loggedOut forgets a token the server no longer accepts; local data stays.
func (e *Engine) loggedOut(cancel context.CancelFunc) {
	if err := e.tokens.Delete(e.identity().UserID); err != nil {
		slog.Error("delete sync token", "error", err)
	}
	e.SetToken("")
	e.offline.Store(false)
	cancel()
	e.publishState(context.Background())
}

// stream keeps one event connection open and asks for a pull on every change.
func (e *Engine) stream(ctx context.Context, cancel context.CancelFunc) {
	for ctx.Err() == nil {
		err := e.client.Events(ctx, func(string) {
			select {
			case e.nudge <- struct{}{}:
			default:
			}
		})
		if errors.Is(err, ErrUnauthorized) {
			e.loggedOut(cancel)
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(sseBackoff):
		}
	}
}

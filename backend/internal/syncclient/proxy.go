package syncclient

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

var (
	// ErrNotLoggedIn means the device has no server token.
	ErrNotLoggedIn = errors.New("not logged in")
	// ErrOfflineReadOnly means a team workspace cannot be changed while the server is unreachable.
	ErrOfflineReadOnly = errors.New("offline read only")
	// ErrServerUnavailable means the sync server could not be reached; nothing was written.
	ErrServerUnavailable = errors.New("server unavailable")
)

const maxProxyAnswer = 32 << 20

// Result is the server's answer, passed back unchanged.
type Result struct {
	Status      int
	ContentType string
	Body        []byte
}

// Proxy forwards writes of team workspaces to the server.
type Proxy struct{ e *Engine }

func NewProxy(e *Engine) *Proxy { return &Proxy{e: e} }

// Do sends one request to the server with the device's token. On a 2xx answer
// it pulls the workspace pullWS names (from the answer body) before returning,
// so the caller reads its own write; a failed pull is only logged.
func (p *Proxy) Do(ctx context.Context, method, target, contentType string, body []byte, pullWS func([]byte) string) (Result, error) {
	e := p.e
	if !e.Configured() || e.Token() == "" {
		return Result{}, ErrNotLoggedIn
	}
	if e.Offline() {
		return Result{}, ErrOfflineReadOnly
	}
	req, err := http.NewRequestWithContext(ctx, method, e.client.baseURL+target, bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Authorization", "Bearer "+e.Token())
	resp, err := e.client.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		e.note(false)
		return Result{}, ErrServerUnavailable
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxProxyAnswer))
	if err != nil {
		e.note(false)
		return Result{}, ErrServerUnavailable
	}
	e.note(resp.StatusCode < 500)
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		e.loggedOut(func() {})
		e.Stop()
	case resp.StatusCode/100 == 2 && pullWS != nil:
		if ws := pullWS(answer); ws != "" {
			if err := e.PullWorkspace(ctx, ws); err != nil {
				slog.Error("pull after proxied write", "workspace", ws, "error", err)
			}
		}
	}
	return Result{Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: answer}, nil
}

// Package syncclient talks to the YAP server: login, push and pull of the
// personal workspace, pull of team workspaces, and the change stream.
package syncclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrUnauthorized means the server rejected the token (HTTP 401).
	ErrUnauthorized = errors.New("unauthorized")
	// ErrResync means the cursor is older than the server's purge watermark.
	ErrResync = errors.New("resync required")
	// ErrOffline means the server could not be reached or failed (network, 5xx).
	ErrOffline = errors.New("server offline")
)

// APIError is a 4xx answer of the server: its status and {"error": code}.
type APIError struct {
	Status int
	Code   string
}

func (e *APIError) Error() string { return fmt.Sprintf("server: %d %s", e.Status, e.Code) }

func (e *APIError) Is(target error) bool {
	return (target == ErrUnauthorized && e.Status == http.StatusUnauthorized) ||
		(target == ErrResync && e.Code == "resync_required")
}

type Client struct {
	baseURL string
	http    *http.Client
	stream  *http.Client // no timeout: the event stream stays open
	token   func() string
	note    func(ok bool) // reports whether the server answered (not 5xx); may be nil
}

func NewClient(baseURL string, token func() string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 30 * time.Second},
		stream: &http.Client{}, token: token}
}

type Row struct {
	Table string         `json:"table"`
	Row   map[string]any `json:"row"`
}

type User struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	UpdatedAt   string `json:"updated_at"`
}

type PullPage struct {
	Rows        []Row  `json:"rows"`
	Users       []User `json:"users"`
	NextCursor  int64  `json:"next_cursor"`
	More        bool   `json:"more"`
	AccessEpoch int64  `json:"access_epoch"`
}

type Rejected struct {
	Table  string         `json:"table"`
	PK     map[string]any `json:"pk"`
	Reason string         `json:"reason"`
}

type PushResult struct {
	Accepted int        `json:"accepted"`
	Rejected []Rejected `json:"rejected"`
	Cursor   int64      `json:"cursor"`
}

type LoginResult struct {
	Token               string `json:"token"`
	UserID              string `json:"user_id"`
	DisplayName         string `json:"display_name"`
	PersonalWorkspaceID string `json:"personal_workspace_id"`
}

type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func (c *Client) Register(ctx context.Context, email, password, displayName string) error {
	return c.do(ctx, "POST", "/v1/auth/register", map[string]string{"email": email, "password": password, "display_name": displayName}, nil)
}

func (c *Client) Login(ctx context.Context, email, password, device string) (LoginResult, error) {
	var res LoginResult
	err := c.do(ctx, "POST", "/v1/auth/login", map[string]string{"email": email, "password": password, "device_name": device}, &res)
	return res, err
}

func (c *Client) Logout(ctx context.Context) error {
	return c.do(ctx, "POST", "/v1/auth/logout", nil, nil)
}

// Devices returns the server's device list as it is, for the frontend.
func (c *Client) Devices(ctx context.Context) (json.RawMessage, error) {
	var raw json.RawMessage
	err := c.do(ctx, "GET", "/v1/auth/devices", nil, &raw)
	return raw, err
}

func (c *Client) RevokeDevice(ctx context.Context, id string) error {
	return c.do(ctx, "DELETE", "/v1/auth/devices/"+url.PathEscape(id), nil, nil)
}

func (c *Client) Workspaces(ctx context.Context) ([]Workspace, error) {
	var list []Workspace
	err := c.do(ctx, "GET", "/v1/workspaces", nil, &list)
	return list, err
}

func (c *Client) Pull(ctx context.Context, ws string, since int64, limit int) (PullPage, error) {
	var page PullPage
	path := "/v1/w/" + url.PathEscape(ws) + "/sync/pull?since=" + strconv.FormatInt(since, 10) + "&limit=" + strconv.Itoa(limit)
	err := c.do(ctx, "GET", path, nil, &page)
	return page, err
}

func (c *Client) Push(ctx context.Context, ws string, rows []Row) (PushResult, error) {
	var res PushResult
	err := c.do(ctx, "POST", "/v1/w/"+url.PathEscape(ws)+"/sync/push", map[string][]Row{"rows": rows}, &res)
	return res, err
}

func (c *Client) request(ctx context.Context, hc *http.Client, method, path string, body any) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if t := c.token(); t != "" {
		req.Header.Set("Authorization", "Bearer "+t)
	}
	resp, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		c.report(false)
		return nil, fmt.Errorf("%w: %v", ErrOffline, err)
	}
	c.report(resp.StatusCode < 500)
	if resp.StatusCode >= 500 {
		resp.Body.Close()
		return nil, fmt.Errorf("%w: status %d", ErrOffline, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<16)).Decode(&e) // an empty code is still an error
		return nil, &APIError{Status: resp.StatusCode, Code: e.Error}
	}
	return resp, nil
}

func (c *Client) report(ok bool) {
	if c.note != nil {
		c.note(ok)
	}
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	resp, err := c.request(ctx, c.http, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	dec := json.NewDecoder(resp.Body)
	dec.UseNumber() // keep big integers exact
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("%w: bad answer: %v", ErrOffline, err)
	}
	return nil
}

// Events calls onChanged with the workspace id of every "changed" event until
// the stream ends; it always returns an error (ctx.Err() when ctx ended).
func (c *Client) Events(ctx context.Context, onChanged func(ws string)) error {
	resp, err := c.request(ctx, c.stream, "GET", "/v1/events", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	changed := false
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "event: changed":
			changed = true
		case changed && strings.HasPrefix(line, "data: "):
			var d struct {
				WS string `json:"ws"`
			}
			if json.Unmarshal([]byte(line[6:]), &d) == nil && d.WS != "" {
				onChanged(d.WS)
			}
			changed = false
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: event stream ended: %v", ErrOffline, sc.Err())
}

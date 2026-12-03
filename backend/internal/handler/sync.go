package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/realtime"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

const maxPushBytes = 8 << 20

// SyncHandler serves pull, push and the event stream of the server.
type SyncHandler struct {
	sessions SessionFunc
	svc      *service.SyncService
	auth     authenticator
	lists    workspaceSessions
	hub      *realtime.Hub
}

func NewSyncHandler(sessions SessionFunc, svc *service.SyncService, auth authenticator, lists workspaceSessions, hub *realtime.Hub) *SyncHandler {
	return &SyncHandler{sessions: sessions, svc: svc, auth: auth, lists: lists, hub: hub}
}

func (h *SyncHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/w/{ws}/sync/pull", h.pull)
	mux.HandleFunc("POST /v1/w/{ws}/sync/push", h.push)
	mux.HandleFunc("GET /v1/events", h.events)
}

type syncRowDTO struct {
	Table string         `json:"table"`
	Row   map[string]any `json:"row"`
}

type syncUserDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	UpdatedAt   string `json:"updated_at"`
}

type pullResponse struct {
	Rows        []syncRowDTO  `json:"rows"`
	Users       []syncUserDTO `json:"users"`
	NextCursor  int64         `json:"next_cursor"`
	More        bool          `json:"more"`
	AccessEpoch int64         `json:"access_epoch"`
}

func (h *SyncHandler) pull(w http.ResponseWriter, r *http.Request) {
	s, err := h.sessions(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	since, err := intQuery(r, "since", 0)
	if err != nil {
		writeError(w, r, err)
		return
	}
	limit, err := intQuery(r, "limit", 1000)
	if err != nil {
		writeError(w, r, err)
		return
	}
	page, err := h.svc.Pull(r.Context(), s, since, int(limit))
	if err != nil {
		writeError(w, r, err)
		return
	}
	resp := pullResponse{Rows: make([]syncRowDTO, len(page.Rows)), Users: make([]syncUserDTO, len(page.Users)),
		NextCursor: page.NextCursor, More: page.More, AccessEpoch: page.AccessEpoch}
	for i, row := range page.Rows {
		resp.Rows[i] = syncRowDTO{Table: row.Table, Row: row.Row}
	}
	for i, u := range page.Users {
		resp.Users[i] = syncUserDTO{ID: u.ID, DisplayName: u.DisplayName, UpdatedAt: u.UpdatedAt}
	}
	writeJSON(w, http.StatusOK, resp)
}

func intQuery(r *http.Request, key string, def int64) (int64, error) {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %s", service.ErrInvalidInput, key)
	}
	return n, nil
}

type pushRequest struct {
	Rows []syncRowDTO `json:"rows"`
}

type pushRejectDTO struct {
	Table  string         `json:"table"`
	PK     map[string]any `json:"pk"`
	Reason string         `json:"reason"`
}

type pushResponse struct {
	Accepted int             `json:"accepted"`
	Rejected []pushRejectDTO `json:"rejected"`
	Cursor   int64           `json:"cursor"`
}

func (h *SyncHandler) push(w http.ResponseWriter, r *http.Request) {
	s, err := h.sessions(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req pushRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPushBytes))
	dec.UseNumber() // keep big integers exact
	if err := dec.Decode(&req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, r, err)
			return
		}
		writeError(w, r, fmt.Errorf("%w: malformed body", service.ErrInvalidInput))
		return
	}
	rows := make([]model.SyncRow, len(req.Rows))
	for i, row := range req.Rows {
		rows[i] = model.SyncRow{Table: row.Table, Row: row.Row}
		if row.Row == nil {
			rows[i].Row = map[string]any{}
		}
	}
	res, err := h.svc.Push(r.Context(), s, rows)
	if err != nil {
		writeError(w, r, err)
		return
	}
	resp := pushResponse{Accepted: res.Accepted, Rejected: make([]pushRejectDTO, len(res.Rejected)), Cursor: res.Cursor}
	for i, rj := range res.Rejected {
		resp.Rejected[i] = pushRejectDTO{Table: rj.Table, PK: rj.PK, Reason: rj.Reason}
	}
	writeJSON(w, http.StatusOK, resp)
}

// events streams "changed" signals of the user's workspaces (SSE).
// shortcut: new memberships need a reconnect; the client reconnects on every pull anyway
func (h *SyncHandler) events(w http.ResponseWriter, r *http.Request) {
	userID, _, err := requireUser(h.auth, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	list, err := h.lists.Workspaces(r.Context(), userID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	ids := make([]string, len(list))
	for i, ws := range list {
		ids[i] = ws.ID
	}
	ch, cancel := h.hub.Subscribe(ids)
	defer cancel()

	rc := http.NewResponseController(w)
	// The server's WriteTimeout would end the stream.
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if err := rc.Flush(); err != nil {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		var msg string
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-ch:
			if !ok {
				return
			}
			ws, _ := json.Marshal(e.WorkspaceID)
			msg = fmt.Sprintf("event: changed\ndata: {\"ws\":%s,\"seq\":%d}\n\n", ws, e.Seq)
		case <-ping.C:
			msg = ": ping\n\n"
		}
		if _, err := fmt.Fprint(w, msg); err != nil {
			return
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}

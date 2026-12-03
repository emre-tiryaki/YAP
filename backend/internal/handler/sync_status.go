package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/syncclient"
)

// SyncStatusHandler serves the sync state and the event stream of the local app.
type SyncStatusHandler struct {
	engine *syncclient.Engine
	hub    *syncclient.Hub
}

func NewSyncStatusHandler(engine *syncclient.Engine, hub *syncclient.Hub) *SyncStatusHandler {
	return &SyncStatusHandler{engine: engine, hub: hub}
}

func (h *SyncStatusHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sync/status", h.status)
	mux.HandleFunc("GET /api/events", h.events)
}

func (h *SyncStatusHandler) status(w http.ResponseWriter, r *http.Request) {
	st, err := h.engine.Status(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// events streams "changed" and "status" signals to the frontend (SSE).
func (h *SyncStatusHandler) events(w http.ResponseWriter, r *http.Request) {
	ch, cancel := h.hub.Subscribe()
	defer cancel()
	rc := http.NewResponseController(w)
	// A server write timeout would end the stream.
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
		case e := <-ch:
			var data []byte
			if e.Kind == "status" {
				data, _ = json.Marshal(map[string]string{"state": e.State})
			} else {
				data, _ = json.Marshal(map[string]string{"ws": e.WS})
			}
			msg = fmt.Sprintf("event: %s\ndata: %s\n\n", e.Kind, data)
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

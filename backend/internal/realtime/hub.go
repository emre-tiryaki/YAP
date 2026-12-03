// Package realtime fans PostgreSQL change notifications out to SSE streams.
package realtime

import "sync"

// Event says workspace WorkspaceID committed server_seq Seq.
type Event struct {
	WorkspaceID string
	Seq         int64
}

// Hub is an in-memory publish/subscribe point.
type Hub struct {
	mu   sync.Mutex
	subs map[*sub]struct{}
}

type sub struct {
	ws map[string]bool
	ch chan Event
}

func NewHub() *Hub {
	return &Hub{subs: map[*sub]struct{}{}}
}

// Subscribe returns a channel of events of the given workspaces. A slow
// subscriber loses events when its buffer (16) is full: the client pulls
// anyway, so a later event repairs it. cancel closes the channel; it may be
// called more than once.
func (h *Hub) Subscribe(workspaceIDs []string) (<-chan Event, func()) {
	s := &sub{ws: map[string]bool{}, ch: make(chan Event, 16)}
	for _, id := range workspaceIDs {
		s.ws[id] = true
	}
	h.mu.Lock()
	h.subs[s] = struct{}{}
	h.mu.Unlock()
	return s.ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if _, ok := h.subs[s]; ok {
			delete(h.subs, s)
			close(s.ch)
		}
	}
}

// Publish hands the event to every subscriber of its workspace without blocking.
func (h *Hub) Publish(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		if !s.ws[e.WorkspaceID] {
			continue
		}
		select {
		case s.ch <- e:
		default:
		}
	}
}

package handler

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Limiter is an in-memory fixed-window rate limiter keyed by string.
// Expired windows are dropped on access, so there is no background goroutine.
type Limiter struct {
	mu      sync.Mutex
	now     func() time.Time
	windows map[string]*window
	// next is when the next sweep of expired windows runs.
	next time.Time
}

type window struct {
	end   time.Time
	count int
}

func NewLimiter() *Limiter {
	return &Limiter{now: time.Now, windows: map[string]*window{}}
}

// Allow counts one hit on key and reports whether it is within limit per period.
func (l *Limiter) Allow(key string, limit int, period time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.After(l.next) {
		for k, w := range l.windows {
			if now.After(w.end) {
				delete(l.windows, k)
			}
		}
		l.next = now.Add(time.Minute)
	}
	w := l.windows[key]
	if w == nil || now.After(w.end) {
		w = &window{end: now.Add(period)}
		l.windows[key] = w
	}
	w.count++
	return w.count <= limit
}

// clientIP is the peer address; behind a trusted proxy it is the last
// X-Forwarded-For entry, the one the proxy itself appended.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

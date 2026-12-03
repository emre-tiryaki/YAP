package service

import (
	"sync/atomic"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// Identity holds the device's current personal session. Logging in to a
// server replaces it, so callers read it per request instead of keeping a copy.
type Identity struct {
	p atomic.Pointer[model.Session]
}

func NewIdentity(s model.Session) *Identity {
	i := &Identity{}
	i.Set(s)
	return i
}

func (i *Identity) Current() model.Session { return *i.p.Load() }

func (i *Identity) Set(s model.Session) { i.p.Store(&s) }

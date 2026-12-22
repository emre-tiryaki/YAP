// Package webpages serves the few server-rendered pages reached from emails.
package webpages

import (
	"context"
	_ "embed"
	"errors"
	"html/template"
	"log/slog"
	"net/http"

	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

//go:embed reset.html
var resetHTML string

var resetTmpl = template.Must(template.New("reset").Parse(resetHTML))

type resetConfirmer interface {
	ConfirmPasswordReset(ctx context.Context, token, newPassword string) error
}

type Handler struct {
	svc resetConfirmer
	// allow counts one submit and reports whether it is within the rate limit.
	allow func(r *http.Request) bool

	inv                    invitations
	allowView, allowAccept func(r *http.Request) bool
}

func New(svc resetConfirmer, allow func(r *http.Request) bool) *Handler {
	return &Handler{svc: svc, allow: allow}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /reset/{token}", h.resetForm)
	mux.HandleFunc("POST /reset/{token}", h.resetSubmit)
	if h.inv != nil {
		mux.HandleFunc("GET /invite/{token}", h.inviteForm)
		mux.HandleFunc("POST /invite/{token}", h.inviteSubmit)
	}
}

type resetPage struct {
	Token         string
	Error         string
	Done, Invalid bool
}

func render(w http.ResponseWriter, status int, p resetPage) { renderTmpl(w, resetTmpl, status, p) }

func renderTmpl(w http.ResponseWriter, tmpl *template.Template, status int, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := tmpl.Execute(w, data); err != nil {
		slog.Error("render page", "error", err)
	}
}

func (h *Handler) resetForm(w http.ResponseWriter, r *http.Request) {
	render(w, http.StatusOK, resetPage{Token: r.PathValue("token")})
}

func (h *Handler) resetSubmit(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !h.allow(r) {
		render(w, http.StatusTooManyRequests, resetPage{Token: token, Error: "Too many attempts. Try again later."})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		render(w, http.StatusBadRequest, resetPage{Token: token, Error: "The form could not be read."})
		return
	}
	err := h.svc.ConfirmPasswordReset(r.Context(), token, r.PostForm.Get("password"))
	switch {
	case err == nil:
		render(w, http.StatusOK, resetPage{Done: true})
	case errors.Is(err, service.ErrResetInvalid):
		render(w, http.StatusGone, resetPage{Invalid: true})
	case errors.Is(err, service.ErrInvalidInput):
		render(w, http.StatusBadRequest, resetPage{Token: token, Error: "The password must be 10 to 256 characters."})
	default:
		slog.Error("confirm password reset", "error", err)
		render(w, http.StatusInternalServerError, resetPage{Token: token, Error: "Something went wrong. Try again."})
	}
}

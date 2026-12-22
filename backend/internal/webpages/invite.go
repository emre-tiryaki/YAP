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

//go:embed invite.html
var inviteHTML string

var inviteTmpl = template.Must(template.New("invite").Parse(inviteHTML))

type invitations interface {
	Info(ctx context.Context, token string) (service.InvitationInfo, error)
	Accept(ctx context.Context, token, userID, password, displayName string) (service.Accepted, error)
}

// WithInvitations adds the /invite/{token} page; allowView and allowAccept
// count one request against the rate limits.
func (h *Handler) WithInvitations(inv invitations, allowView, allowAccept func(r *http.Request) bool) *Handler {
	h.inv, h.allowView, h.allowAccept = inv, allowView, allowAccept
	return h
}

type invitePage struct {
	Token string
	// Info is nil when the page shows no form.
	Info     *service.InvitationInfo
	Error    string
	Done     *service.Accepted
	Invalid  bool
	Fallback bool // an error page with no form
}

func (h *Handler) inviteForm(w http.ResponseWriter, r *http.Request) {
	if !h.allowView(r) {
		renderTmpl(w, inviteTmpl, http.StatusTooManyRequests, invitePage{Fallback: true, Error: "Too many attempts. Try again later."})
		return
	}
	h.showForm(w, r, http.StatusOK, "")
}

// showForm renders the invitation with its form, or the invalid page.
func (h *Handler) showForm(w http.ResponseWriter, r *http.Request, status int, msg string) {
	token := r.PathValue("token")
	info, err := h.inv.Info(r.Context(), token)
	switch {
	case err == nil:
		renderTmpl(w, inviteTmpl, status, invitePage{Token: token, Info: &info, Error: msg})
	case errors.Is(err, service.ErrInvitationInvalid):
		renderTmpl(w, inviteTmpl, http.StatusGone, invitePage{Invalid: true})
	default:
		slog.Error("invitation info", "error", err)
		renderTmpl(w, inviteTmpl, http.StatusInternalServerError, invitePage{Fallback: true, Error: "Something went wrong. Try again."})
	}
}

func (h *Handler) inviteSubmit(w http.ResponseWriter, r *http.Request) {
	if !h.allowAccept(r) {
		renderTmpl(w, inviteTmpl, http.StatusTooManyRequests, invitePage{Fallback: true, Error: "Too many attempts. Try again later."})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		renderTmpl(w, inviteTmpl, http.StatusBadRequest, invitePage{Fallback: true, Error: "The form could not be read."})
		return
	}
	res, err := h.inv.Accept(r.Context(), r.PathValue("token"), "", r.PostForm.Get("password"), r.PostForm.Get("display_name"))
	switch {
	case err == nil:
		renderTmpl(w, inviteTmpl, http.StatusOK, invitePage{Done: &res})
	case errors.Is(err, service.ErrInvitationInvalid):
		renderTmpl(w, inviteTmpl, http.StatusGone, invitePage{Invalid: true})
	case errors.Is(err, service.ErrInvalidCredentials):
		h.showForm(w, r, http.StatusUnauthorized, "Wrong password.")
	case errors.Is(err, service.ErrInvalidInput):
		h.showForm(w, r, http.StatusBadRequest, "Enter a display name (up to 50 characters) and a password of 10 to 256 characters.")
	case errors.Is(err, service.ErrConflict):
		renderTmpl(w, inviteTmpl, http.StatusConflict, invitePage{Fallback: true, Error: "You are already a member of this workspace."})
	default:
		slog.Error("accept invitation", "error", err)
		renderTmpl(w, inviteTmpl, http.StatusInternalServerError, invitePage{Fallback: true, Error: "Something went wrong. Try again."})
	}
}

package handler

import (
	"net/http"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

// InvitationHandler serves workspace invitations and the public accept routes.
type InvitationHandler struct {
	session    SessionFunc
	svc        *service.InvitationService
	auth       authenticator
	limiter    *Limiter
	trustProxy bool
	// exposeLink adds the invite link to the create response (MAIL_MODE=log).
	exposeLink bool
}

func NewInvitationHandler(session SessionFunc, svc *service.InvitationService, a authenticator, limiter *Limiter, trustProxy, exposeLink bool) *InvitationHandler {
	return &InvitationHandler{session: session, svc: svc, auth: a, limiter: limiter, trustProxy: trustProxy, exposeLink: exposeLink}
}

func (h *InvitationHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/w/{ws}/invitations", h.list)
	mux.HandleFunc("POST /api/w/{ws}/invitations", h.create)
	mux.HandleFunc("DELETE /api/w/{ws}/invitations/{id}", h.revoke)
	mux.HandleFunc("GET /v1/invitations/{token}", h.info)
	mux.HandleFunc("POST /v1/invitations/{token}/accept", h.accept)
}

// AllowInfo counts one view of an invitation from the request's IP.
func (h *InvitationHandler) AllowInfo(r *http.Request) bool {
	return h.limiter.Allow("invite-info:ip:"+clientIP(r, h.trustProxy), 60, time.Hour)
}

// AllowAccept counts one accept attempt; the JSON route and the HTML page share it.
func (h *InvitationHandler) AllowAccept(r *http.Request) bool {
	return h.limiter.Allow("invite-accept:ip:"+clientIP(r, h.trustProxy), 10, time.Hour)
}

type invitationItem struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	RoleID        string `json:"role_id"`
	RoleName      string `json:"role_name"`
	InvitedByName string `json:"invited_by_name"`
	ExpiresAt     string `json:"expires_at"`
	CreatedAt     string `json:"created_at"`
}

func (h *InvitationHandler) list(w http.ResponseWriter, r *http.Request) {
	session, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	rows, err := h.svc.List(r.Context(), session)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]invitationItem, len(rows))
	for i, v := range rows {
		out[i] = invitationItem{ID: v.ID, Email: v.Email, RoleID: v.RoleID, RoleName: v.RoleName,
			InvitedByName: v.InvitedByName, ExpiresAt: v.ExpiresAt, CreatedAt: v.CreatedAt}
	}
	writeJSON(w, http.StatusOK, out)
}

type createInvitationRequest struct {
	Email  string `json:"email"`
	RoleID string `json:"role_id"`
}

type createInvitationResponse struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	RoleID    string `json:"role_id"`
	ExpiresAt string `json:"expires_at"`
	Link      string `json:"link,omitempty"`
}

func (h *InvitationHandler) create(w http.ResponseWriter, r *http.Request) {
	session, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req createInvitationRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	inv, err := h.svc.Create(r.Context(), session, req.Email, req.RoleID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := createInvitationResponse{ID: inv.ID, Email: inv.Email, RoleID: inv.RoleID, ExpiresAt: inv.ExpiresAt}
	if h.exposeLink {
		res.Link = inv.Link
	}
	writeJSON(w, http.StatusCreated, res)
}

func (h *InvitationHandler) revoke(w http.ResponseWriter, r *http.Request) {
	session, err := h.session(r)
	if err == nil {
		err = h.svc.Revoke(r.Context(), session, r.PathValue("id"))
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type invitationInfoResponse struct {
	WorkspaceName string `json:"workspace_name"`
	InvitedByName string `json:"invited_by_name"`
	Email         string `json:"email"`
	RoleName      string `json:"role_name"`
	AccountExists bool   `json:"account_exists"`
}

func (h *InvitationHandler) info(w http.ResponseWriter, r *http.Request) {
	if !h.AllowInfo(r) {
		writeRateLimited(w)
		return
	}
	info, err := h.svc.Info(r.Context(), r.PathValue("token"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, invitationInfoResponse(info))
}

type acceptInvitationRequest struct {
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func (h *InvitationHandler) accept(w http.ResponseWriter, r *http.Request) {
	if !h.AllowAccept(r) {
		writeRateLimited(w)
		return
	}
	var userID string
	if bearer(r) != "" {
		var err error
		if userID, _, err = requireUser(h.auth, r); err != nil {
			writeError(w, r, err)
			return
		}
	}
	var req acceptInvitationRequest
	if userID == "" { // a bearer caller needs no body
		if err := decodeJSON(w, r, &req); err != nil {
			writeError(w, r, err)
			return
		}
	}
	res, err := h.svc.Accept(r.Context(), r.PathValue("token"), userID, req.Password, req.DisplayName)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"workspace_id": res.WorkspaceID})
}

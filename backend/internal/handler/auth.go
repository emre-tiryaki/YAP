package handler

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type authenticator interface {
	Authenticate(ctx context.Context, plain string) (userID, tokenID string, err error)
}

// bearer returns the token of an "Authorization: Bearer <token>" header.
func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// requireUser resolves the request's bearer token to a user and token id.
func requireUser(a authenticator, r *http.Request) (userID, tokenID string, err error) {
	return a.Authenticate(r.Context(), bearer(r))
}

// ServerSessions authenticates the bearer token and resolves the {ws} path
// value against the user's memberships.
func ServerSessions(a authenticator, sessions workspaceSessions) SessionFunc {
	return func(r *http.Request) (model.Session, error) {
		userID, _, err := requireUser(a, r)
		if err != nil {
			return model.Session{}, err
		}
		return sessions.ForWorkspace(r.Context(), userID, r.PathValue("ws"))
	}
}

// AuthHandler serves /v1/auth/*.
type AuthHandler struct {
	svc        *service.AuthService
	limiter    *Limiter
	trustProxy bool
}

func NewAuthHandler(svc *service.AuthService, limiter *Limiter, trustProxy bool) *AuthHandler {
	return &AuthHandler{svc: svc, limiter: limiter, trustProxy: trustProxy}
}

func (h *AuthHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/auth/register", h.register)
	mux.HandleFunc("POST /v1/auth/login", h.login)
	mux.HandleFunc("POST /v1/auth/logout", h.logout)
	mux.HandleFunc("GET /v1/auth/devices", h.devices)
	mux.HandleFunc("DELETE /v1/auth/devices/{id}", h.revokeDevice)
	mux.HandleFunc("POST /v1/auth/password-reset/request", h.resetRequest)
	mux.HandleFunc("POST /v1/auth/password-reset/confirm", h.resetConfirm)
	mux.HandleFunc("POST /v1/workspaces", h.createWorkspace)
	mux.HandleFunc("GET /v1/workspaces", h.listWorkspaces)
}

type createWorkspaceRequest struct {
	Name string `json:"name"`
}

type createWorkspaceResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func (h *AuthHandler) createWorkspace(w http.ResponseWriter, r *http.Request) {
	userID, _, err := requireUser(h.svc, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req createWorkspaceRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	ws, err := h.svc.CreateTeamWorkspace(r.Context(), userID, req.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, createWorkspaceResponse{ID: ws.ID, Name: ws.Name, Kind: ws.Kind})
}

func (h *AuthHandler) listWorkspaces(w http.ResponseWriter, r *http.Request) {
	userID, _, err := requireUser(h.svc, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	list, err := h.svc.Workspaces(r.Context(), userID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, workspaceListItems(list))
}

type resetRequestBody struct {
	Email string `json:"email"`
}

// resetRequest always answers 204 so it does not reveal which emails have accounts.
func (h *AuthHandler) resetRequest(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.Allow("reset:ip:"+clientIP(r, h.trustProxy), 10, time.Hour) {
		writeRateLimited(w)
		return
	}
	var req resetRequestBody
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	if !h.limiter.Allow("reset:email:"+strings.ToLower(strings.TrimSpace(req.Email)), 3, time.Hour) {
		writeRateLimited(w)
		return
	}
	_ = h.svc.RequestPasswordReset(r.Context(), req.Email) // always nil by design
	w.WriteHeader(http.StatusNoContent)
}

type resetConfirmBody struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

// AllowResetConfirm counts one reset-confirm attempt from the request's IP.
// The JSON endpoint and the HTML page share the budget.
func (h *AuthHandler) AllowResetConfirm(r *http.Request) bool {
	return h.limiter.Allow("reset-confirm:ip:"+clientIP(r, h.trustProxy), 10, time.Hour)
}

func (h *AuthHandler) resetConfirm(w http.ResponseWriter, r *http.Request) {
	if !h.AllowResetConfirm(r) {
		writeRateLimited(w)
		return
	}
	var req resetConfirmBody
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.svc.ConfirmPasswordReset(r.Context(), req.Token, req.NewPassword); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeRateLimited(w http.ResponseWriter) {
	writeJSON(w, http.StatusTooManyRequests, errorResponse{Error: "rate_limited"})
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type registerResponse struct {
	UserID              string `json:"user_id"`
	PersonalWorkspaceID string `json:"personal_workspace_id"`
}

func (h *AuthHandler) register(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.Allow("register:ip:"+clientIP(r, h.trustProxy), 5, time.Hour) {
		writeRateLimited(w)
		return
	}
	var req registerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := h.svc.Register(r.Context(), req.Email, req.Password, req.DisplayName)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, registerResponse{UserID: res.UserID, PersonalWorkspaceID: res.PersonalWorkspaceID})
}

type loginRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	DeviceName string `json:"device_name"`
}

type loginResponse struct {
	Token               string `json:"token"`
	UserID              string `json:"user_id"`
	DisplayName         string `json:"display_name"`
	PersonalWorkspaceID string `json:"personal_workspace_id"`
}

func (h *AuthHandler) login(w http.ResponseWriter, r *http.Request) {
	if !h.limiter.Allow("login:ip:"+clientIP(r, h.trustProxy), 10, time.Minute) {
		writeRateLimited(w)
		return
	}
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	if !h.limiter.Allow("login:email:"+strings.ToLower(strings.TrimSpace(req.Email)), 5, time.Minute) {
		writeRateLimited(w)
		return
	}
	res, err := h.svc.Login(r.Context(), req.Email, req.Password, req.DeviceName)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{Token: res.Token, UserID: res.UserID, DisplayName: res.DisplayName,
		PersonalWorkspaceID: res.PersonalWorkspaceID})
}

func (h *AuthHandler) logout(w http.ResponseWriter, r *http.Request) {
	userID, tokenID, err := requireUser(h.svc, r)
	if err == nil {
		err = h.svc.Logout(r.Context(), userID, tokenID)
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type deviceResponse struct {
	ID         string  `json:"id"`
	DeviceName string  `json:"device_name"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
	Current    bool    `json:"current"`
}

func (h *AuthHandler) devices(w http.ResponseWriter, r *http.Request) {
	userID, tokenID, err := requireUser(h.svc, r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	list, err := h.svc.Devices(r.Context(), userID, tokenID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	out := make([]deviceResponse, len(list))
	for i, d := range list {
		out[i] = deviceResponse{ID: d.ID, DeviceName: d.DeviceName, CreatedAt: d.CreatedAt, Current: d.Current}
		if d.LastUsedAt != "" {
			out[i].LastUsedAt = &d.LastUsedAt
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *AuthHandler) revokeDevice(w http.ResponseWriter, r *http.Request) {
	userID, _, err := requireUser(h.svc, r)
	if err == nil {
		err = h.svc.RevokeDevice(r.Context(), userID, r.PathValue("id"))
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Healthz answers 200 "ok" when the database answers a ping, else 503.
func Healthz(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	}
}

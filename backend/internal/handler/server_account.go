package handler

import (
	"errors"
	"net/http"

	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/syncclient"
)

// ServerAccountHandler serves the local /api/server/* routes: account on the
// sync server.
type ServerAccountHandler struct {
	svc *service.ServerAccountService
}

func NewServerAccountHandler(svc *service.ServerAccountService) *ServerAccountHandler {
	return &ServerAccountHandler{svc: svc}
}

func (h *ServerAccountHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/server", h.status)
	mux.HandleFunc("POST /api/server/register", h.guard(h.register))
	mux.HandleFunc("POST /api/server/login", h.guard(h.login))
	mux.HandleFunc("POST /api/server/login/resolve", h.guard(h.resolve))
	mux.HandleFunc("POST /api/server/logout", h.guard(h.logout))
	mux.HandleFunc("GET /api/server/devices", h.guard(h.devices))
	mux.HandleFunc("DELETE /api/server/devices/{id}", h.guard(h.revokeDevice))
}

// guard answers 404 while no SERVER_URL is set.
func (h *ServerAccountHandler) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.svc.Configured() {
			writeError(w, r, service.ErrNotFound)
			return
		}
		next(w, r)
	}
}

// writeServerError passes the server's own 4xx answer through as it is.
func writeServerError(w http.ResponseWriter, r *http.Request, err error) {
	var mf *service.MergeFailedError
	if errors.As(err, &mf) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "merge_failed", "backup_path": mf.BackupPath})
		return
	}
	var api *syncclient.APIError
	if errors.As(err, &api) && api.Code != "" {
		writeJSON(w, api.Status, errorResponse{Error: api.Code})
		return
	}
	writeError(w, r, err)
}

type serverStatusResponse struct {
	Configured   bool   `json:"configured"`
	ServerURL    string `json:"server_url"`
	LoggedIn     bool   `json:"logged_in"`
	Email        string `json:"email"`
	UserID       string `json:"user_id"`
	NeedsResolve bool   `json:"needs_resolve"`
}

func (h *ServerAccountHandler) status(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Status(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, serverStatusResponse(st))
}

type serverLoginResponse struct {
	OK           bool   `json:"ok,omitempty"`
	NeedsResolve bool   `json:"needs_resolve,omitempty"`
	BackupPath   string `json:"backup_path,omitempty"`
}

func writeLogin(w http.ResponseWriter, res service.ServerLoginResult) {
	writeJSON(w, http.StatusOK, serverLoginResponse{OK: !res.NeedsResolve, NeedsResolve: res.NeedsResolve, BackupPath: res.BackupPath})
}

type registerAccountRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func (h *ServerAccountHandler) register(w http.ResponseWriter, r *http.Request) {
	var req registerAccountRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := h.svc.Register(r.Context(), req.Email, req.Password, req.DisplayName)
	if err != nil {
		writeServerError(w, r, err)
		return
	}
	writeLogin(w, res)
}

type loginAccountRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *ServerAccountHandler) login(w http.ResponseWriter, r *http.Request) {
	var req loginAccountRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := h.svc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeServerError(w, r, err)
		return
	}
	writeLogin(w, res)
}

type resolveRequest struct {
	Mode string `json:"mode"`
}

func (h *ServerAccountHandler) resolve(w http.ResponseWriter, r *http.Request) {
	var req resolveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	res, err := h.svc.Resolve(r.Context(), req.Mode)
	if err != nil {
		writeServerError(w, r, err)
		return
	}
	writeLogin(w, res)
}

func (h *ServerAccountHandler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Logout(r.Context()); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ServerAccountHandler) devices(w http.ResponseWriter, r *http.Request) {
	raw, err := h.svc.Devices(r.Context())
	if err != nil {
		writeServerError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

func (h *ServerAccountHandler) revokeDevice(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.RevokeDevice(r.Context(), r.PathValue("id")); err != nil {
		writeServerError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

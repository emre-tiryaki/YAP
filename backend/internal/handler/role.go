package handler

import (
	"net/http"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type RoleHandler struct {
	session SessionFunc
	svc     *service.RoleService
}

func NewRoleHandler(session SessionFunc, svc *service.RoleService) *RoleHandler {
	return &RoleHandler{session: session, svc: svc}
}

func (h *RoleHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/w/{ws}/roles", h.list)
	mux.HandleFunc("POST /api/w/{ws}/roles", h.create)
	mux.HandleFunc("PATCH /api/w/{ws}/roles/{id}", h.update)
	mux.HandleFunc("DELETE /api/w/{ws}/roles/{id}", h.delete)
}

type roleResponse struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	SystemKey   *string  `json:"system_key"`
	Permissions []string `json:"permissions"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

func toRoleResponse(r model.Role) roleResponse {
	res := roleResponse{ID: r.ID, Name: r.Name, Permissions: r.Permissions, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.SystemKey != "" {
		res.SystemKey = &r.SystemKey
	}
	return res
}

type createRoleRequest struct {
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

// updateRoleRequest is a partial update: omitted fields are kept.
type updateRoleRequest struct {
	Name        *string  `json:"name"`
	Permissions []string `json:"permissions"`
}

func (h *RoleHandler) list(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	roles, err := h.svc.List(r.Context(), sess)
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]roleResponse, 0, len(roles))
	for _, role := range roles {
		res = append(res, toRoleResponse(role))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *RoleHandler) create(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req createRoleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	role, err := h.svc.Create(r.Context(), sess, service.CreateRoleInput{Name: req.Name, Permissions: req.Permissions})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toRoleResponse(role))
}

func (h *RoleHandler) update(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req updateRoleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	role, err := h.svc.Update(r.Context(), sess, r.PathValue("id"), service.UpdateRoleInput{Name: req.Name, Permissions: req.Permissions})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toRoleResponse(role))
}

func (h *RoleHandler) delete(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.svc.Delete(r.Context(), sess, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

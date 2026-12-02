package handler

import (
	"net/http"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type MemberHandler struct {
	session SessionFunc
	svc     *service.MemberService
}

func NewMemberHandler(session SessionFunc, svc *service.MemberService) *MemberHandler {
	return &MemberHandler{session: session, svc: svc}
}

func (h *MemberHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/w/{ws}/members", h.list)
	mux.HandleFunc("PATCH /api/w/{ws}/members/{id}", h.update)
	mux.HandleFunc("DELETE /api/w/{ws}/members/{id}", h.remove)
	mux.HandleFunc("POST /api/w/{ws}/members/leave", h.leave)
}

type memberResponse struct {
	ID          string   `json:"id"`
	UserID      string   `json:"user_id"`
	DisplayName string   `json:"display_name"`
	RoleID      string   `json:"role_id"`
	RoleName    string   `json:"role_name"`
	JoinedAt    string   `json:"joined_at"`
	TeamIDs     []string `json:"team_ids"`
}

func toMemberResponse(m model.Member) memberResponse {
	return memberResponse{ID: m.ID, UserID: m.UserID, DisplayName: m.DisplayName, RoleID: m.RoleID,
		RoleName: m.RoleName, JoinedAt: m.JoinedAt, TeamIDs: m.TeamIDs}
}

type updateMemberRequest struct {
	RoleID string `json:"role_id"`
}

func (h *MemberHandler) list(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	members, err := h.svc.List(r.Context(), sess)
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]memberResponse, 0, len(members))
	for _, m := range members {
		res = append(res, toMemberResponse(m))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *MemberHandler) update(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req updateMemberRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	m, err := h.svc.UpdateRole(r.Context(), sess, r.PathValue("id"), req.RoleID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toMemberResponse(m))
}

func (h *MemberHandler) remove(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.svc.Remove(r.Context(), sess, r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *MemberHandler) leave(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.svc.Leave(r.Context(), sess); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

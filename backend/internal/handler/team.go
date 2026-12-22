package handler

import (
	"net/http"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type TeamHandler struct {
	session SessionFunc
	svc     *service.TeamService
}

func NewTeamHandler(session SessionFunc, svc *service.TeamService) *TeamHandler {
	return &TeamHandler{session: session, svc: svc}
}

func (h *TeamHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/w/{ws}/teams", h.list)
	mux.HandleFunc("POST /api/w/{ws}/teams", h.create)
	mux.HandleFunc("PATCH /api/w/{ws}/teams/{id}", h.update)
	mux.HandleFunc("DELETE /api/w/{ws}/teams/{id}", h.delete)
	mux.HandleFunc("GET /api/w/{ws}/teams/{id}/members", h.members)
	mux.HandleFunc("POST /api/w/{ws}/teams/{id}/members", h.addMember)
	mux.HandleFunc("DELETE /api/w/{ws}/teams/{id}/members/{membershipId}", h.removeMember)
}

type teamResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

func toTeamResponse(t model.Team) teamResponse {
	return teamResponse{ID: t.ID, Name: t.Name, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

type teamRequest struct {
	Name string `json:"name"`
}

type teamMemberResponse struct {
	MembershipID string `json:"membership_id"`
	UserID       string `json:"user_id"`
	DisplayName  string `json:"display_name"`
	Role         string `json:"role"`
	AddedAt      string `json:"added_at"`
}

type addTeamMemberRequest struct {
	MembershipID string `json:"membership_id"`
	Role         string `json:"role"`
}

func (h *TeamHandler) list(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	teams, err := h.svc.List(r.Context(), sess)
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]teamResponse, 0, len(teams))
	for _, t := range teams {
		res = append(res, toTeamResponse(t))
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *TeamHandler) create(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req teamRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	team, err := h.svc.Create(r.Context(), sess, req.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toTeamResponse(team))
}

func (h *TeamHandler) update(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req teamRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	team, err := h.svc.Update(r.Context(), sess, r.PathValue("id"), req.Name)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toTeamResponse(team))
}

func (h *TeamHandler) delete(w http.ResponseWriter, r *http.Request) {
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

func (h *TeamHandler) members(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	members, err := h.svc.Members(r.Context(), sess, r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	res := make([]teamMemberResponse, 0, len(members))
	for _, m := range members {
		res = append(res, teamMemberResponse{MembershipID: m.MembershipID, UserID: m.UserID, DisplayName: m.DisplayName, Role: m.Role, AddedAt: m.AddedAt})
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *TeamHandler) addMember(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req addTeamMemberRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.svc.AddMember(r.Context(), sess, r.PathValue("id"), req.MembershipID, req.Role); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *TeamHandler) removeMember(w http.ResponseWriter, r *http.Request) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := h.svc.RemoveMember(r.Context(), sess, r.PathValue("id"), r.PathValue("membershipId")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

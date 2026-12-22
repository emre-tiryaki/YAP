package handler

import (
	"net/http"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

type AccessHandler struct {
	session SessionFunc
	svc     *service.AccessService
}

func NewAccessHandler(session SessionFunc, svc *service.AccessService) *AccessHandler {
	return &AccessHandler{session: session, svc: svc}
}

func (h *AccessHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/w/{ws}/projects/{id}/access", h.getProject)
	mux.HandleFunc("PUT /api/w/{ws}/projects/{id}/access", h.setProject)
	mux.HandleFunc("GET /api/w/{ws}/projects/{id}/plans/{planId}/access", h.getPlan)
	mux.HandleFunc("PUT /api/w/{ws}/projects/{id}/plans/{planId}/access", h.setPlan)
}

// accessBody is both the request and the response shape of an access list.
type accessBody struct {
	Restricted bool     `json:"restricted"`
	RoleIDs    []string `json:"role_ids"`
	TeamIDs    []string `json:"team_ids"`
}

func (b accessBody) model() model.AccessList {
	return model.AccessList{Restricted: b.Restricted, RoleIDs: b.RoleIDs, TeamIDs: b.TeamIDs}
}

func toAccessBody(l model.AccessList) accessBody {
	b := accessBody{Restricted: l.Restricted, RoleIDs: l.RoleIDs, TeamIDs: l.TeamIDs}
	if b.RoleIDs == nil {
		b.RoleIDs = []string{}
	}
	if b.TeamIDs == nil {
		b.TeamIDs = []string{}
	}
	return b
}

func (h *AccessHandler) getProject(w http.ResponseWriter, r *http.Request) {
	h.read(w, r, func(sess model.Session) (model.AccessList, error) {
		return h.svc.Project(r.Context(), sess, r.PathValue("id"))
	})
}

func (h *AccessHandler) getPlan(w http.ResponseWriter, r *http.Request) {
	h.read(w, r, func(sess model.Session) (model.AccessList, error) {
		return h.svc.Plan(r.Context(), sess, r.PathValue("id"), r.PathValue("planId"))
	})
}

func (h *AccessHandler) setProject(w http.ResponseWriter, r *http.Request) {
	h.write(w, r, func(sess model.Session, in model.AccessList) (model.AccessList, error) {
		return h.svc.SetProject(r.Context(), sess, r.PathValue("id"), in)
	})
}

func (h *AccessHandler) setPlan(w http.ResponseWriter, r *http.Request) {
	h.write(w, r, func(sess model.Session, in model.AccessList) (model.AccessList, error) {
		return h.svc.SetPlan(r.Context(), sess, r.PathValue("id"), r.PathValue("planId"), in)
	})
}

func (h *AccessHandler) read(w http.ResponseWriter, r *http.Request, get func(model.Session) (model.AccessList, error)) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	l, err := get(sess)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAccessBody(l))
}

func (h *AccessHandler) write(w http.ResponseWriter, r *http.Request, set func(model.Session, model.AccessList) (model.AccessList, error)) {
	sess, err := h.session(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var req accessBody
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	l, err := set(sess, req.model())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAccessBody(l))
}

package handler

import (
	"context"
	"net/http"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

// SessionFunc resolves the session of one request.
type SessionFunc func(r *http.Request) (model.Session, error)

type workspaceSessions interface {
	ForWorkspace(ctx context.Context, userID, workspaceID string) (model.Session, error)
	Workspaces(ctx context.Context, userID string) ([]model.WorkspaceInfo, error)
}

// LocalSessions resolves the {ws} path value against the local user's memberships.
func LocalSessions(userID string, svc workspaceSessions) SessionFunc {
	return func(r *http.Request) (model.Session, error) {
		return svc.ForWorkspace(r.Context(), userID, r.PathValue("ws"))
	}
}

type WorkspaceListHandler struct {
	userID string
	svc    workspaceSessions
}

func NewWorkspaceListHandler(userID string, svc workspaceSessions) *WorkspaceListHandler {
	return &WorkspaceListHandler{userID: userID, svc: svc}
}

func (h *WorkspaceListHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces", h.list)
}

type workspaceListItem struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	MembershipID string   `json:"membership_id"`
	RoleID       string   `json:"role_id"`
	RoleKey      string   `json:"role_key"`
	RoleName     string   `json:"role_name"`
	Permissions  []string `json:"permissions"`
}

func (h *WorkspaceListHandler) list(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Workspaces(r.Context(), h.userID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, workspaceListItems(list))
}

func workspaceListItems(list []model.WorkspaceInfo) []workspaceListItem {
	out := make([]workspaceListItem, len(list))
	for i, ws := range list {
		out[i] = workspaceListItem{ID: ws.ID, Name: ws.Name, Kind: ws.Kind, MembershipID: ws.MembershipID,
			RoleID: ws.RoleID, RoleKey: ws.RoleKey, RoleName: ws.RoleName, Permissions: ws.Permissions}
	}
	return out
}

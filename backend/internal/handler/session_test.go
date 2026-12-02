package handler

import (
	"net/http"
	"testing"
)

func TestUnknownWorkspaceIs404(t *testing.T) {
	e := newTestEnv(t)
	for _, path := range []string{"/api/w/nope/projects", "/api/w/nope/workspace", "/api/w/nope/search?q=x"} {
		wantErrorCode(t, e.do(t, "GET", path, ""), http.StatusNotFound, "not_found")
	}
}

func TestDeletedWorkspaceIs404(t *testing.T) {
	e := newTestEnv(t)
	wantStatus(t, e.do(t, "GET", "/api/projects", ""), http.StatusOK)
	if _, err := e.db.Exec(`UPDATE workspaces SET deleted_at = '2026-01-01T00:00:00Z' WHERE id = ?`, e.session.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	wantErrorCode(t, e.do(t, "GET", "/api/projects", ""), http.StatusNotFound, "not_found")
}

func TestListWorkspaces(t *testing.T) {
	e := newTestEnv(t)
	got := decode[[]workspaceListItem](t, e.do(t, "GET", "/api/workspaces", ""))
	if len(got) != 1 || got[0].ID != e.session.WorkspaceID || got[0].Kind != "personal" || got[0].RoleKey != "owner" || got[0].MembershipID != e.session.MembershipID {
		t.Errorf("workspaces = %+v", got)
	}
}

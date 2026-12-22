package handler

import (
	"net/http"
	"slices"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

func TestRolesOverHTTP(t *testing.T) {
	env := newTestEnv(t)

	rec := env.do(t, http.MethodGet, "/api/roles", "")
	wantStatus(t, rec, http.StatusOK)
	roles := decode[[]roleResponse](t, rec)
	if len(roles) != 4 {
		t.Fatalf("roles = %+v, want the 4 seeded ones", roles)
	}
	byKey := map[string]roleResponse{}
	for _, r := range roles {
		if r.SystemKey != nil {
			byKey[*r.SystemKey] = r
		}
	}

	rec = env.do(t, http.MethodPost, "/api/roles", `{"name":"QA","permissions":["task.edit","label.manage"]}`)
	wantStatus(t, rec, http.StatusCreated)
	qa := decode[roleResponse](t, rec)
	if qa.SystemKey != nil || !slices.Equal(qa.Permissions, []string{"label.manage", "task.edit"}) {
		t.Errorf("created role = %+v", qa)
	}

	wantErrorCode(t, env.do(t, http.MethodPost, "/api/roles", `{"name":"QA"}`), http.StatusConflict, "conflict")
	wantErrorCode(t, env.do(t, http.MethodPost, "/api/roles", `{"name":"x","permissions":["nope"]}`), http.StatusBadRequest, "invalid_input")
	wantErrorCode(t, env.do(t, http.MethodPatch, "/api/roles/"+byKey[model.RoleOwner].ID, `{"name":"Boss"}`), http.StatusForbidden, "forbidden")
	wantErrorCode(t, env.do(t, http.MethodDelete, "/api/roles/"+byKey[model.RoleOwner].ID, ""), http.StatusForbidden, "forbidden")
	wantErrorCode(t, env.do(t, http.MethodPatch, "/api/roles/missing", `{"name":"y"}`), http.StatusNotFound, "not_found")

	rec = env.do(t, http.MethodPatch, "/api/roles/"+qa.ID, `{"name":"Testers"}`)
	wantStatus(t, rec, http.StatusOK)
	if got := decode[roleResponse](t, rec); got.Name != "Testers" || len(got.Permissions) != 2 {
		t.Errorf("updated role = %+v, want a new name and the same permissions", got)
	}
	wantStatus(t, env.do(t, http.MethodDelete, "/api/roles/"+qa.ID, ""), http.StatusNoContent)
}

func TestRoleInUseOverHTTP(t *testing.T) {
	env := newTestEnv(t)
	rec := env.do(t, http.MethodPost, "/api/roles", `{"name":"Helper"}`)
	wantStatus(t, rec, http.StatusCreated)
	helper := decode[roleResponse](t, rec)

	// A second member holds the role.
	if _, err := env.db.Exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES ('00000000-0000-7000-8000-0000000000aa', 'u', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO memberships (id, workspace_id, user_id, role_id, joined_at, updated_at)
		VALUES ('00000000-0000-7000-8000-0000000000ab', ?, '00000000-0000-7000-8000-0000000000aa', ?, 'x', 'x')`,
		env.session.WorkspaceID, helper.ID); err != nil {
		t.Fatal(err)
	}

	wantErrorCode(t, env.do(t, http.MethodDelete, "/api/roles/"+helper.ID, ""), http.StatusConflict, "role_in_use")
	if _, err := env.db.Exec(`UPDATE memberships SET left_at = 'y' WHERE id = '00000000-0000-7000-8000-0000000000ab'`); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, env.do(t, http.MethodDelete, "/api/roles/"+helper.ID, ""), http.StatusNoContent)
}

func TestViewerWritesAreForbiddenOverHTTP(t *testing.T) {
	env := newTestEnv(t)
	project := createProject(t, env, "Backend")

	// Demote the caller to the seeded viewer role; sessions resolve per request.
	if _, err := env.db.Exec(`UPDATE memberships SET role_id = (SELECT id FROM roles WHERE workspace_id = ? AND system_key = 'viewer') WHERE id = ?`,
		env.session.WorkspaceID, env.session.MembershipID); err != nil {
		t.Fatal(err)
	}

	wantErrorCode(t, env.do(t, http.MethodPost, "/api/projects", `{"name":"Nope"}`), http.StatusForbidden, "forbidden")
	wantErrorCode(t, env.do(t, http.MethodPost, "/api/projects/"+project.ID+"/tasks", `{"title":"T"}`), http.StatusForbidden, "forbidden")
	wantErrorCode(t, env.do(t, http.MethodPost, "/api/roles", `{"name":"x"}`), http.StatusForbidden, "forbidden")
	wantStatus(t, env.do(t, http.MethodGet, "/api/projects", ""), http.StatusOK)
	wantStatus(t, env.do(t, http.MethodGet, "/api/roles", ""), http.StatusOK)

	rec := env.do(t, http.MethodGet, "/api/workspaces", "")
	wantStatus(t, rec, http.StatusOK)
	list := decode[[]workspaceListItem](t, rec)
	if len(list) != 1 || list[0].RoleName != "Viewer" || len(list[0].Permissions) != 0 || list[0].RoleID == "" {
		t.Errorf("workspaces = %+v, want the viewer role", list)
	}
}

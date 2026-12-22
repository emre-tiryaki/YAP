package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
)

// teamWorkspace adds a team workspace where the test user holds the system
// role with the given key, and returns its id and its role ids by key.
func (e testEnv) teamWorkspace(t *testing.T, key string) (string, map[string]string) {
	t.Helper()
	ctx := context.Background()
	ws := model.NewID()
	sessions, roles := repository.NewSessionRepository(), repository.NewRoleRepository()
	if err := sessions.InsertWorkspace(ctx, e.db, ws, "team", "Team", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, sr := range model.SeedRoles {
		r := model.Role{ID: model.NewID(), WorkspaceID: ws, Name: sr.Name, SystemKey: sr.Key, Permissions: sr.Permissions,
			CreatedAt: "2026-01-01T00:00:00Z", UpdatedAt: "2026-01-01T00:00:00Z"}
		if err := roles.Insert(ctx, e.db, r); err != nil {
			t.Fatal(err)
		}
		ids[sr.Key] = r.ID
	}
	if err := sessions.InsertMembership(ctx, e.db, model.NewID(), ws, e.session.UserID, ids[key], "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	return ws, ids
}

func (e testEnv) doIn(t *testing.T, ws, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/w/"+ws+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func TestAccessListOverHTTP(t *testing.T) {
	env := newTestEnv(t)
	ws, roles := env.teamWorkspace(t, model.RoleMember) // member role: project.manage, no bypass

	rec := env.doIn(t, ws, http.MethodPost, "/projects", `{"name":"Secret","access":{"restricted":true,"role_ids":["`+roles[model.RoleMember]+`"],"team_ids":[]}}`)
	wantStatus(t, rec, http.StatusCreated)
	project := decode[projectResponse](t, rec)
	if !project.Restricted {
		t.Errorf("created project = %+v, want restricted", project)
	}

	rec = env.doIn(t, ws, http.MethodGet, "/projects/"+project.ID+"/access", "")
	wantStatus(t, rec, http.StatusOK)
	if got := decode[accessBody](t, rec); !got.Restricted || len(got.RoleIDs) != 1 || got.TeamIDs == nil {
		t.Errorf("access = %+v, want one role and an empty team list", got)
	}

	// Taking the own role out of the list is refused.
	wantErrorCode(t, env.doIn(t, ws, http.MethodPut, "/projects/"+project.ID+"/access",
		`{"restricted":true,"role_ids":["`+roles[model.RoleViewer]+`"],"team_ids":[]}`), http.StatusBadRequest, "access_list_excludes_self")
	wantErrorCode(t, env.doIn(t, ws, http.MethodPut, "/projects/"+project.ID+"/access",
		`{"restricted":true,"role_ids":["nope"],"team_ids":[]}`), http.StatusBadRequest, "invalid_input")
	rec = env.doIn(t, ws, http.MethodPut, "/projects/"+project.ID+"/access", `{"restricted":false}`)
	wantStatus(t, rec, http.StatusOK)
	if got := decode[accessBody](t, rec); got.Restricted || len(got.RoleIDs) != 0 {
		t.Errorf("access after unrestricting = %+v", got)
	}

	rec = env.doIn(t, ws, http.MethodGet, "/projects/"+project.ID+"/plans", "")
	wantStatus(t, rec, http.StatusOK)
	plans := decode[[]planResponse](t, rec)
	rec = env.doIn(t, ws, http.MethodPut, "/projects/"+project.ID+"/plans/"+plans[0].ID+"/access",
		`{"restricted":true,"role_ids":["`+roles[model.RoleMember]+`"],"team_ids":[]}`)
	wantStatus(t, rec, http.StatusOK)
	wantErrorCode(t, env.doIn(t, ws, http.MethodPut, "/projects/"+project.ID+"/plans/"+plans[0].ID+"/access",
		`{"restricted":true,"role_ids":[],"team_ids":[]}`), http.StatusBadRequest, "access_list_excludes_self")

	// Personal workspaces have no access lists.
	rec = env.do(t, http.MethodPost, "/api/projects", `{"name":"P"}`)
	wantStatus(t, rec, http.StatusCreated)
	wantErrorCode(t, env.do(t, http.MethodPut, "/api/projects/"+decode[projectResponse](t, rec).ID+"/access", `{"restricted":false}`),
		http.StatusBadRequest, "invalid_input")
}

func TestInvisibleProjectIsNotFoundOverHTTP(t *testing.T) {
	env := newTestEnv(t)
	ws, _ := env.teamWorkspace(t, model.RoleMember)
	id := model.NewID()
	if _, err := env.db.Exec(`INSERT INTO projects (id, workspace_id, name, restricted, created_at, updated_at) VALUES (?, ?, 'Hidden', 1, 'x', 'x')`, id, ws); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/projects/" + id, "/projects/" + id + "/plans", "/projects/" + id + "/access", "/projects/" + id + "/labels"} {
		wantErrorCode(t, env.doIn(t, ws, http.MethodGet, path, ""), http.StatusNotFound, "not_found")
	}
	wantErrorCode(t, env.doIn(t, ws, http.MethodPatch, "/projects/"+id, `{"name":"x"}`), http.StatusNotFound, "not_found")
	rec := env.doIn(t, ws, http.MethodGet, "/projects", "")
	wantStatus(t, rec, http.StatusOK)
	if got := decode[[]projectResponse](t, rec); len(got) != 0 {
		t.Errorf("project list = %+v, want the hidden project left out", got)
	}
}

func TestLastOwnerOverHTTP(t *testing.T) {
	env := newTestEnv(t)
	ws, roles := env.teamWorkspace(t, model.RoleOwner)
	rec := env.doIn(t, ws, http.MethodGet, "/members", "")
	wantStatus(t, rec, http.StatusOK)
	members := decode[[]memberResponse](t, rec)
	if len(members) != 1 || members[0].RoleName != "Owner" {
		t.Fatalf("members = %+v, want the one owner", members)
	}
	id := members[0].ID
	wantErrorCode(t, env.doIn(t, ws, http.MethodPatch, "/members/"+id, `{"role_id":"`+roles[model.RoleAdmin]+`"}`), http.StatusConflict, "last_owner")
	wantErrorCode(t, env.doIn(t, ws, http.MethodDelete, "/members/"+id, ""), http.StatusConflict, "last_owner")
	wantErrorCode(t, env.doIn(t, ws, http.MethodPost, "/members/leave", ""), http.StatusConflict, "last_owner")
	wantErrorCode(t, env.doIn(t, ws, http.MethodPatch, "/members/"+id, `{"role_id":"nope"}`), http.StatusBadRequest, "invalid_input")

	// Teams over HTTP.
	rec = env.doIn(t, ws, http.MethodPost, "/teams", `{"name":"Core"}`)
	wantStatus(t, rec, http.StatusCreated)
	team := decode[teamResponse](t, rec)
	wantErrorCode(t, env.doIn(t, ws, http.MethodPost, "/teams", `{"name":"Core"}`), http.StatusConflict, "conflict")
	wantStatus(t, env.doIn(t, ws, http.MethodPost, "/teams/"+team.ID+"/members", `{"membership_id":"`+id+`","role":"lead"}`), http.StatusNoContent)
	rec = env.doIn(t, ws, http.MethodGet, "/teams/"+team.ID+"/members", "")
	wantStatus(t, rec, http.StatusOK)
	if got := decode[[]teamMemberResponse](t, rec); len(got) != 1 || got[0].Role != "lead" {
		t.Errorf("team members = %+v", got)
	}
	rec = env.doIn(t, ws, http.MethodGet, "/members", "")
	if got := decode[[]memberResponse](t, rec); len(got[0].TeamIDs) != 1 {
		t.Errorf("member teams = %+v, want the new team", got[0].TeamIDs)
	}
	wantStatus(t, env.doIn(t, ws, http.MethodDelete, "/teams/"+team.ID+"/members/"+id, ""), http.StatusNoContent)
	wantStatus(t, env.doIn(t, ws, http.MethodPatch, "/teams/"+team.ID, `{"name":"Platform"}`), http.StatusOK)
	wantStatus(t, env.doIn(t, ws, http.MethodDelete, "/teams/"+team.ID, ""), http.StatusNoContent)
	wantErrorCode(t, env.doIn(t, ws, http.MethodDelete, "/teams/"+team.ID, ""), http.StatusNotFound, "not_found")

	// A personal workspace has no teams.
	wantErrorCode(t, env.do(t, http.MethodPost, "/api/teams", `{"name":"x"}`), http.StatusBadRequest, "invalid_input")
}

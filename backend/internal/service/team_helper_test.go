package service

import (
	"context"
	"database/sql"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
)

// teamEnv is a synthetic team workspace with the four seeded roles. Members
// are added with a given role; their sessions come from ForWorkspace, like
// the ones handlers get.
type teamEnv struct {
	db          *sql.DB
	workspaceID string
	roles       map[string]string // system key -> role id
	sessions    *SesionService
	roleRepo    *repository.RoleRepository
}

func newTeamEnv(t *testing.T) teamEnv {
	t.Helper()
	db, _ := newTestDB(t)
	roleRepo := repository.NewRoleRepository()
	e := teamEnv{db: db, workspaceID: model.NewID(), roles: map[string]string{}, roleRepo: roleRepo,
		sessions: NewSessionService(db, repository.NewSessionRepository(), roleRepo)}
	ctx := context.Background()
	now := nowUTC()
	if err := repository.NewSessionRepository().InsertWorkspace(ctx, db, e.workspaceID, "team", "Team", now); err != nil {
		t.Fatal(err)
	}
	if _, err := seedRoles(ctx, db, roleRepo, e.workspaceID, now); err != nil {
		t.Fatal(err)
	}
	roles, err := roleRepo.List(ctx, db, e.workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roles {
		e.roles[r.SystemKey] = r.ID
	}
	return e
}

// customRole adds a custom role holding exactly perms and returns its id.
func (e teamEnv) customRole(t *testing.T, name string, perms ...string) string {
	t.Helper()
	if perms == nil {
		perms = []string{}
	}
	now := nowUTC()
	r := model.Role{ID: model.NewID(), WorkspaceID: e.workspaceID, Name: name, Permissions: perms, CreatedAt: now, UpdatedAt: now}
	if err := e.roleRepo.Insert(context.Background(), e.db, r); err != nil {
		t.Fatal(err)
	}
	return r.ID
}

// member adds a user with a live membership of the role and returns their session.
func (e teamEnv) member(t *testing.T, roleID string) model.Session {
	t.Helper()
	ctx := context.Background()
	now := nowUTC()
	repo := repository.NewSessionRepository()
	user := model.User{ID: model.NewID(), DisplayName: "member"}
	if err := repo.InserUser(ctx, e.db, user, now); err != nil {
		t.Fatal(err)
	}
	if err := repo.InsertMembership(ctx, e.db, model.NewID(), e.workspaceID, user.ID, roleID, now); err != nil {
		t.Fatal(err)
	}
	s, err := e.sessions.ForWorkspace(ctx, user.ID, e.workspaceID)
	if err != nil {
		t.Fatalf("ForWorkspace() error = %v", err)
	}
	return s
}

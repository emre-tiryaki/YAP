package service

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

// testRepos is a database with a full set of repositories on it. The rule
// tests run once on SQLite and once on PostgreSQL through eachBackend.
type testRepos struct {
	pg        bool
	db        *sql.DB
	sessions  SessionRepository
	roles     RoleRepository
	workspace WorkspaceRepository
	project   ProjectRepository
	task      TaskRepository
	activity  TaskActivityRepository
	comment   CommentRepository
	label     LabelRepository
	settings  SettingsRepository
	search    SearchRepository
	access    AccessRepository
	team      TeamRepository
	member    MemberRepository
}

func sqliteRepos(t *testing.T) testRepos {
	t.Helper()
	db, err := database.New(context.Background(), testdb.Path(t))
	if err != nil {
		t.Fatalf("database.New() err = %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return testRepos{
		db: db, sessions: repository.NewSessionRepository(), roles: repository.NewRoleRepository(),
		workspace: repository.NewWorkspaceRepository(), project: repository.NewProjectRepository(),
		task: repository.NewTaskRepository(), activity: repository.NewTaskActivityRepository(),
		comment: repository.NewCommentRepository(), label: repository.NewLabelRepository(),
		settings: repository.NewSettingsRepository(), search: repository.NewSearchRepository(),
		access: repository.NewAccessRepository(), team: repository.NewTeamRepository(),
		member: repository.NewMemberRepository(),
	}
}

// pgRepos skips the test without YAP_TEST_PG_DSN.
func pgRepos(t *testing.T) testRepos {
	t.Helper()
	return testRepos{
		pg: true, db: testdb.Postgres(t), sessions: pgrepo.NewSessionRepository(), roles: pgrepo.NewRoleRepository(),
		workspace: pgrepo.NewWorkspaceRepository(), project: pgrepo.NewProjectRepository(),
		task: pgrepo.NewTaskRepository(), activity: pgrepo.NewTaskActivityRepository(),
		comment: pgrepo.NewCommentRepository(), label: pgrepo.NewLabelRepository(),
		settings: pgrepo.NewSettingsRepository(), search: pgrepo.NewSearchRepository(),
		access: pgrepo.NewAccessRepository(), team: pgrepo.NewTeamRepository(),
		member: pgrepo.NewMemberRepository(),
	}
}

// eachBackend runs fn as the subtests sqlite and postgres.
func eachBackend(t *testing.T, fn func(t *testing.T, r testRepos)) {
	t.Run("sqlite", func(t *testing.T) { fn(t, sqliteRepos(t)) })
	t.Run("postgres", func(t *testing.T) { fn(t, pgRepos(t)) })
}

// rebind turns the ? placeholders of a test query into $1, $2, ... on PostgreSQL.
func (r testRepos) rebind(q string) string {
	if !r.pg {
		return q
	}
	var b strings.Builder
	n := 0
	for _, c := range q {
		if c == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// teamEnv is a synthetic team workspace with the four seeded roles. Members
// are added with a given role; their sessions come from ForWorkspace, like
// the ones handlers get.
type teamEnv struct {
	repos       testRepos
	db          *sql.DB
	workspaceID string
	roles       map[string]string // system key -> role id
	sessions    *SesionService
	roleRepo    RoleRepository
}

func newTeamEnv(t *testing.T, r testRepos) teamEnv {
	t.Helper()
	e := teamEnv{repos: r, db: r.db, workspaceID: model.NewID(), roles: map[string]string{}, roleRepo: r.roles,
		sessions: NewSessionService(r.db, r.sessions, r.roles)}
	ctx := context.Background()
	now := nowUTC()
	err := database.WithTx(ctx, r.db, func(tx *sql.Tx) error {
		if r.pg { // the server_seq trigger needs the sync row first
			if err := pgrepo.NewAccountRepository().InsertWorkspaceSync(ctx, tx, e.workspaceID); err != nil {
				return err
			}
		}
		if err := r.sessions.InsertWorkspace(ctx, tx, e.workspaceID, "team", "Team", now); err != nil {
			return err
		}
		_, err := seedRoles(ctx, tx, r.roles, e.workspaceID, now)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	roles, err := r.roles.List(ctx, r.db, e.workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		e.roles[role.SystemKey] = role.ID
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
	repo := e.repos.sessions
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

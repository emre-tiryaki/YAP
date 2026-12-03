package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/github"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repofetch"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
	"github.com/emre-tiryaki/YAP/backend/internal/storage"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

type testEnv struct {
	mux     *http.ServeMux
	db      *sql.DB
	session model.Session
	llm     *fakeAILLM
	keys    *memAIKeys
	// waitAI blocks until running AI generations are finished.
	waitAI func()
}

func newTestEnv(t *testing.T) testEnv {
	t.Helper()
	ctx := context.Background()

	db, err := database.New(ctx, testdb.Path(t))
	if err != nil {
		t.Fatalf("database.New() error = %v", err)
	}
	t.Cleanup(func() { db.Close() })

	sessionSvc := service.NewSessionService(db, repository.NewSessionRepository(), repository.NewRoleRepository())
	session, err := sessionSvc.Bootstrap(ctx, "tester")
	if err != nil {
		t.Fatalf("Bootstrap() error = %v", err)
	}

	projectRepo := repository.NewProjectRepository()
	accessRepo := repository.NewAccessRepository()
	projectSvc := service.NewProjectService(db, projectRepo, repository.NewSettingsRepository()).WithAccess(accessRepo)
	taskRepo := repository.NewTaskRepository()
	taskSvc := service.NewTaskService(db, projectRepo, taskRepo, repository.NewTaskActivityRepository())
	commentSvc := service.NewCommentService(db, taskRepo, repository.NewCommentRepository())
	labelSvc := service.NewLabelService(db, projectRepo, repository.NewLabelRepository())

	current := service.NewIdentity(session).Current
	sessions := LocalSessions(current, sessionSvc)
	mux := http.NewServeMux()
	mux.HandleFunc("/hello-world", HelloWorld)
	NewWorkspaceListHandler(current, sessionSvc).Register(mux)
	NewWorkspaceHandler(sessions, service.NewWorkspaceService(db, repository.NewWorkspaceRepository())).Register(mux)
	NewProjectHandler(sessions, projectSvc).Register(mux)
	NewTaskHandler(sessions, taskSvc).Register(mux)
	NewCommentHandler(sessions, commentSvc).Register(mux)
	NewLabelHandler(sessions, labelSvc).Register(mux)
	NewRoleHandler(sessions, service.NewRoleService(db, repository.NewRoleRepository())).Register(mux)
	NewAccessHandler(sessions, service.NewAccessService(db, accessRepo, projectRepo)).Register(mux)
	NewTeamHandler(sessions, service.NewTeamService(db, repository.NewTeamRepository())).Register(mux)
	NewMemberHandler(sessions, service.NewMemberService(db, repository.NewMemberRepository(), repository.NewRoleRepository())).Register(mux)

	store, err := storage.NewFS(t.TempDir())
	if err != nil {
		t.Fatalf("storage.NewFS() error = %v", err)
	}
	resourceSvc := service.NewResourceService(db, repository.NewResourceRepository(), taskRepo, store)
	NewResourceHandler(sessions, resourceSvc).Register(mux)
	// GitHub is not configured and nobody is connected; no request leaves
	// the test.
	githubSvc := service.NewGitHubService(github.New(""), memCreds{}, false)
	repoSvc := service.NewRepositoryService(db, repository.NewRepoRepository(), resourceSvc, githubSvc,
		repository.NewSettingsRepository(), store, repofetch.NewFetcher(&repofetch.Git{}, repofetch.DefaultLimits))
	NewGitHubHandler(current, githubSvc).Register(mux)
	NewRepositoryHandler(sessions, repoSvc).Register(mux)
	NewSettingsHandler(current, service.NewSettingsService(db, repository.NewSettingsRepository())).Register(mux)
	NewAccountHandler(current, service.NewAccountService(db, repository.NewAccountRepository(), repository.NewResourceRepository(),
		repository.NewWorkspaceRepository(), repository.NewSettingsRepository(), store, "tester")).Register(mux)
	NewSearchHandler(sessions, service.NewSearchService(db, repository.NewSearchRepository())).Register(mux)

	aiRepo := repository.NewAIRepository()
	fake, keys := &fakeAILLM{models: []string{"m1", "m2"}}, &memAIKeys{keys: map[string]string{}}
	conns := service.NewAIConnectionService(db, aiRepo, keys, fake)
	prompt := service.NewAIPrompt(db, service.AIContextSources{
		Tasks: taskRepo, Activity: repository.NewTaskActivityRepository(), Comments: repository.NewCommentRepository(),
		Projects: projectRepo, Resources: resourceSvc, Repos: repoSvc, Placement: aiRepo,
	})
	chats := service.NewAIChatService(db, aiRepo, conns, prompt, repository.NewSettingsRepository(), fake)
	chats.Start(ctx)
	t.Cleanup(chats.Wait)
	NewAIHandler(current, chats, conns).Register(mux)

	return testEnv{mux: mux, db: db, session: session, llm: fake, keys: keys, waitAI: chats.Wait}
}

// wsRoute matches the workspace-scoped route prefixes; ws prefixes them with the personal workspace.
var wsRoute = regexp.MustCompile(`^/api/(projects|tasks|comments|labels|resources|workspace|search|roles|teams|members)\b`)

func (e testEnv) ws(path string) string {
	return wsRoute.ReplaceAllString(path, "/api/w/"+e.session.WorkspaceID+"/$1")
}

func (e testEnv) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	path = e.ws(path)
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, status, rec.Body.String())
	}
}

func wantErrorCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	wantStatus(t, rec, status)
	if got := decode[errorResponse](t, rec).Error; got != code {
		t.Errorf("error code = %q, want %q", got, code)
	}
}

// memCreds is a keychain that never holds a credential.
type memCreds struct{}

func (memCreds) Get(string) (model.GitHubCredential, error) {
	return model.GitHubCredential{}, model.ErrNoCredential
}
func (memCreds) Set(string, model.GitHubCredential) error { return nil }
func (memCreds) Delete(string) error                      { return nil }

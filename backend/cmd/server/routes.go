package main

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/emre-tiryaki/YAP/backend/internal/handler"
	"github.com/emre-tiryaki/YAP/backend/internal/pgrepo"
	"github.com/emre-tiryaki/YAP/backend/internal/realtime"
	"github.com/emre-tiryaki/YAP/backend/internal/service"
)

// registerSyncRoutes serves pull, push and the event stream. The returned
// service also runs the purge job.
func registerSyncRoutes(ctx context.Context, mux *http.ServeMux, db *sql.DB, sessions handler.SessionFunc,
	auth *service.AuthService, sessionSvc *service.SesionService, hub *realtime.Hub) (*service.SyncService, error) {
	repo, err := pgrepo.NewSyncRepository(ctx, db)
	if err != nil {
		return nil, err
	}
	svc := service.NewSyncService(db, repo)
	handler.NewSyncHandler(sessions, svc, auth, sessionSvc, hub).Register(mux)
	return svc, nil
}

// registerWorkspaceRoutes serves the /api/w/{ws}/... routes of the local app,
// except resources, repositories and AI, which stay on the device.
func registerWorkspaceRoutes(mux *http.ServeMux, db *sql.DB, sessions handler.SessionFunc) {
	projectRepo := pgrepo.NewProjectRepository()
	taskRepo := pgrepo.NewTaskRepository()
	roleRepo := pgrepo.NewRoleRepository()
	accessRepo := pgrepo.NewAccessRepository()

	handler.NewWorkspaceHandler(sessions, service.NewWorkspaceService(db, pgrepo.NewWorkspaceRepository())).Register(mux)
	handler.NewProjectHandler(sessions, service.NewProjectService(db, projectRepo, pgrepo.NewSettingsRepository()).WithAccess(accessRepo)).Register(mux)
	handler.NewTaskHandler(sessions, service.NewTaskService(db, projectRepo, taskRepo, pgrepo.NewTaskActivityRepository())).Register(mux)
	handler.NewCommentHandler(sessions, service.NewCommentService(db, taskRepo, pgrepo.NewCommentRepository())).Register(mux)
	handler.NewLabelHandler(sessions, service.NewLabelService(db, projectRepo, pgrepo.NewLabelRepository())).Register(mux)
	handler.NewSearchHandler(sessions, service.NewSearchService(db, pgrepo.NewSearchRepository())).Register(mux)
	handler.NewRoleHandler(sessions, service.NewRoleService(db, roleRepo)).Register(mux)
	handler.NewAccessHandler(sessions, service.NewAccessService(db, accessRepo, projectRepo)).Register(mux)
	handler.NewTeamHandler(sessions, service.NewTeamService(db, pgrepo.NewTeamRepository())).Register(mux)
	handler.NewMemberHandler(sessions, service.NewMemberService(db, pgrepo.NewMemberRepository(), roleRepo)).Register(mux)
}

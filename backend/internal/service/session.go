package service

import (
	"context"
	"database/sql"
	"errors"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

const personalWorkspaceName = "Personal"

type SessionRepository interface {
	FirstUser(ctx context.Context, q database.DBTX) (model.User, error)
	InserUser(ctx context.Context, q database.DBTX, u model.User, now string) error
	InsertWorkspace(ctx context.Context, q database.DBTX, id, kind, name, now string) error
	InsertMembership(ctx context.Context, q database.DBTX, id, workspaceID, userID, roleID, now string) error
	PersonalSession(ctx context.Context, q database.DBTX, u model.User) (model.Session, error)
	SessionForWorkspace(ctx context.Context, q database.DBTX, userID, workspaceID string) (model.Session, error)
	UserWorkspaces(ctx context.Context, q database.DBTX, userID string) ([]model.WorkspaceInfo, error)
}

type SesionService struct {
	db    *sql.DB
	repo  SessionRepository
	roles RoleRepository
}

func NewSessionService(db *sql.DB, repo SessionRepository, roles RoleRepository) *SesionService {
	return &SesionService{db: db, repo: repo, roles: roles}
}

// Bootstrap returns the local user's personal workspace session,
// creating the user, workspace and owner membership on first run
func (s *SesionService) Bootstrap(ctx context.Context, displayName string) (model.Session, error) {
	var session model.Session
	err := database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		now := nowUTC()

		user, err := s.repo.FirstUser(ctx, tx)
		if errors.Is(err, sql.ErrNoRows) {
			user = model.User{ID: model.NewID(), DisplayName: displayName}
			err = s.repo.InserUser(ctx, tx, user, now)
		}
		if err != nil {
			return err
		}

		session, err = s.repo.PersonalSession(ctx, tx, user)
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		workspaceID := model.NewID()
		if err := s.repo.InsertWorkspace(ctx, tx, workspaceID, model.KindPersonal, personalWorkspaceName, now); err != nil {
			return err
		}
		ownerRoleID, err := seedRoles(ctx, tx, s.roles, workspaceID, now)
		if err != nil {
			return err
		}
		if err := s.repo.InsertMembership(ctx, tx, model.NewID(), workspaceID, user.ID, ownerRoleID, now); err != nil {
			return err
		}
		session, err = s.repo.PersonalSession(ctx, tx, user)
		return err
	})
	if err != nil {
		return model.Session{}, err
	}
	return session, nil
}

// ForWorkspace returns the user's session in a workspace, or ErrNotFound when
// the workspace is unknown or deleted or the user is not a live member.
func (s *SesionService) ForWorkspace(ctx context.Context, userID, workspaceID string) (model.Session, error) {
	session, err := s.repo.SessionForWorkspace(ctx, s.db, userID, workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Session{}, ErrNotFound
	}
	return session, err
}

func (s *SesionService) Workspaces(ctx context.Context, userID string) ([]model.WorkspaceInfo, error) {
	return s.repo.UserWorkspaces(ctx, s.db, userID)
}

// seedRoles creates the four system roles of a new workspace and returns the
// owner role's id. Call it in the transaction that creates the workspace.
func seedRoles(ctx context.Context, q database.DBTX, repo RoleRepository, workspaceID, now string) (string, error) {
	var ownerID string
	for _, sr := range model.SeedRoles {
		r := model.Role{
			ID: model.NewID(), WorkspaceID: workspaceID, Name: sr.Name, SystemKey: sr.Key,
			Permissions: sr.Permissions, CreatedAt: now, UpdatedAt: now,
		}
		if err := repo.Insert(ctx, q, r); err != nil {
			return "", err
		}
		if sr.Key == model.RoleOwner {
			ownerID = r.ID
		}
	}
	return ownerID, nil
}

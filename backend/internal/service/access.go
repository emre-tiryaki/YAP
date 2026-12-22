package service

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type AccessRepository interface {
	Get(ctx context.Context, q database.DBTX, workspaceID string, kind model.AccessKind, id string) (model.AccessList, error)
	CountLive(ctx context.Context, q database.DBTX, workspaceID, table string, ids []string) (int, error)
	Set(ctx context.Context, q database.DBTX, workspaceID string, kind model.AccessKind, id string, l model.AccessList, now string) error
}

type AccessService struct {
	db       *sql.DB
	repo     AccessRepository
	projects ProjectRepository
}

func NewAccessService(db *sql.DB, repo AccessRepository, projects ProjectRepository) *AccessService {
	return &AccessService{db: db, repo: repo, projects: projects}
}

// applyAccess validates and stores an access list in the caller's transaction.
// An unrestricted list clears the stored one.
func applyAccess(ctx context.Context, q database.DBTX, repo AccessRepository, session model.Session, kind model.AccessKind, id string, in model.AccessList) error {
	if session.WorkspaceKind == model.KindPersonal {
		return fmt.Errorf("%w: a personal workspace has no access lists", ErrInvalidInput)
	}
	l := model.AccessList{Restricted: in.Restricted, RoleIDs: []string{}, TeamIDs: []string{}}
	if in.Restricted {
		l.RoleIDs, l.TeamIDs = uniqueIDs(in.RoleIDs), uniqueIDs(in.TeamIDs)
		for _, c := range []struct {
			table string
			ids   []string
		}{{"roles", l.RoleIDs}, {"teams", l.TeamIDs}} {
			n, err := repo.CountLive(ctx, q, session.WorkspaceID, c.table, c.ids)
			if err != nil {
				return err
			}
			if n != len(c.ids) {
				return fmt.Errorf("%w: unknown %s in the access list", ErrInvalidInput, c.table)
			}
		}
		if !session.Bypass && !slices.Contains(l.RoleIDs, session.RoleID) &&
			!slices.ContainsFunc(session.TeamIDs, func(t string) bool { return slices.Contains(l.TeamIDs, t) }) {
			return ErrAccessListExcludesSelf
		}
	}
	return repo.Set(ctx, q, session.WorkspaceID, kind, id, l, nowUTC())
}

func uniqueIDs(ids []string) []string {
	out := slices.Clone(ids)
	if out == nil {
		out = []string{}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Project returns the access list of a project the session can see.
func (s *AccessService) Project(ctx context.Context, session model.Session, projectID string) (model.AccessList, error) {
	if _, err := s.projects.Name(ctx, s.db, session.WorkspaceID, projectID, session.Viewer()); err != nil {
		return model.AccessList{}, notFound(err, "project")
	}
	return s.repo.Get(ctx, s.db, session.WorkspaceID, model.AccessProject, projectID)
}

// Plan returns the access list of a plan the session can see.
func (s *AccessService) Plan(ctx context.Context, session model.Session, projectID, planID string) (model.AccessList, error) {
	if _, err := s.projects.PlanID(ctx, s.db, session.WorkspaceID, projectID, planID, session.Viewer()); err != nil {
		return model.AccessList{}, notFound(err, "plan")
	}
	return s.repo.Get(ctx, s.db, session.WorkspaceID, model.AccessPlan, planID)
}

func (s *AccessService) SetProject(ctx context.Context, session model.Session, projectID string, in model.AccessList) (model.AccessList, error) {
	if err := require(session, model.PermProjectManage); err != nil {
		return model.AccessList{}, err
	}
	var out model.AccessList
	err := database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.projects.Name(ctx, tx, session.WorkspaceID, projectID, session.Viewer()); err != nil {
			return notFound(err, "project")
		}
		if err := applyAccess(ctx, tx, s.repo, session, model.AccessProject, projectID, in); err != nil {
			return err
		}
		var err error
		out, err = s.repo.Get(ctx, tx, session.WorkspaceID, model.AccessProject, projectID)
		return err
	})
	return out, err
}

func (s *AccessService) SetPlan(ctx context.Context, session model.Session, projectID, planID string, in model.AccessList) (model.AccessList, error) {
	if err := require(session, model.PermPlanManage); err != nil {
		return model.AccessList{}, err
	}
	var out model.AccessList
	err := database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.projects.PlanID(ctx, tx, session.WorkspaceID, projectID, planID, session.Viewer()); err != nil {
			return notFound(err, "plan")
		}
		if err := applyAccess(ctx, tx, s.repo, session, model.AccessPlan, planID, in); err != nil {
			return err
		}
		var err error
		out, err = s.repo.Get(ctx, tx, session.WorkspaceID, model.AccessPlan, planID)
		return err
	})
	return out, err
}

package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

type MemberRepository interface {
	List(ctx context.Context, q database.DBTX, workspaceID string) ([]model.Member, error)
	Get(ctx context.Context, q database.DBTX, workspaceID, id string) (model.Member, error)
	CountOwners(ctx context.Context, q database.DBTX, workspaceID string) (int, error)
	SetRole(ctx context.Context, q database.DBTX, workspaceID, id, roleID, now string) error
	Leave(ctx context.Context, q database.DBTX, workspaceID, id, now string) error
}

type MemberService struct {
	db    *sql.DB
	repo  MemberRepository
	roles RoleRepository
}

func NewMemberService(db *sql.DB, repo MemberRepository, roles RoleRepository) *MemberService {
	return &MemberService{db: db, repo: repo, roles: roles}
}

func (s *MemberService) List(ctx context.Context, session model.Session) ([]model.Member, error) {
	return s.repo.List(ctx, s.db, session.WorkspaceID)
}

func personalMemberError() error {
	return fmt.Errorf("%w: a personal workspace has one member", ErrInvalidInput)
}

// guardOwner enforces the owner rules for a change that takes the target
// out of the owner role (leaving) or touches it: only owners may touch an
// owner, and the last owner stays.
func (s *MemberService) guardOwner(ctx context.Context, q database.DBTX, session model.Session, target model.Member, losesOwner bool) error {
	if target.RoleKey != model.RoleOwner {
		return nil
	}
	if session.RoleKey != model.RoleOwner {
		return fmt.Errorf("%w: only an owner can change an owner", ErrForbidden)
	}
	if !losesOwner {
		return nil
	}
	n, err := s.repo.CountOwners(ctx, q, session.WorkspaceID)
	if err != nil {
		return err
	}
	if n <= 1 {
		return ErrLastOwner
	}
	return nil
}

func (s *MemberService) UpdateRole(ctx context.Context, session model.Session, id, roleID string) (model.Member, error) {
	if err := require(session, model.PermMemberManage); err != nil {
		return model.Member{}, err
	}
	if session.WorkspaceKind == model.KindPersonal {
		return model.Member{}, personalMemberError()
	}
	var out model.Member
	err := database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		target, err := s.repo.Get(ctx, tx, session.WorkspaceID, id)
		if err != nil {
			return notFound(err, "member")
		}
		role, err := s.roles.Get(ctx, tx, session.WorkspaceID, roleID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: unknown role", ErrInvalidInput)
			}
			return err
		}
		if role.SystemKey == model.RoleOwner && session.RoleKey != model.RoleOwner {
			return fmt.Errorf("%w: only an owner can grant the owner role", ErrForbidden)
		}
		if err := s.guardOwner(ctx, tx, session, target, role.SystemKey != model.RoleOwner); err != nil {
			return err
		}
		if err := s.repo.SetRole(ctx, tx, session.WorkspaceID, id, roleID, nowUTC()); err != nil {
			return err
		}
		out, err = s.repo.Get(ctx, tx, session.WorkspaceID, id)
		return err
	})
	return out, err
}

// Remove ends another member's (or the caller's own) membership.
func (s *MemberService) Remove(ctx context.Context, session model.Session, id string) error {
	if err := require(session, model.PermMemberManage); err != nil {
		return err
	}
	return s.leave(ctx, session, id)
}

// Leave ends the caller's own membership; it needs no permission.
func (s *MemberService) Leave(ctx context.Context, session model.Session) error {
	return s.leave(ctx, session, session.MembershipID)
}

func (s *MemberService) leave(ctx context.Context, session model.Session, id string) error {
	if session.WorkspaceKind == model.KindPersonal {
		return personalMemberError()
	}
	return database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		target, err := s.repo.Get(ctx, tx, session.WorkspaceID, id)
		if err != nil {
			return notFound(err, "member")
		}
		if err := s.guardOwner(ctx, tx, session, target, true); err != nil {
			return err
		}
		return s.repo.Leave(ctx, tx, session.WorkspaceID, id, nowUTC())
	})
}

package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

const maxRoleNameRunes = 50

type RoleRepository interface {
	List(ctx context.Context, q database.DBTX, workspaceID string) ([]model.Role, error)
	Get(ctx context.Context, q database.DBTX, workspaceID, id string) (model.Role, error)
	Insert(ctx context.Context, q database.DBTX, r model.Role) error
	Update(ctx context.Context, q database.DBTX, r model.Role) error
	SoftDelete(ctx context.Context, q database.DBTX, workspaceID, id, now string) error
	NameTaken(ctx context.Context, q database.DBTX, workspaceID, name, exceptID string) (bool, error)
	MemberCount(ctx context.Context, q database.DBTX, workspaceID, id string) (int, error)
}

type RoleService struct {
	db   *sql.DB
	repo RoleRepository
}

func NewRoleService(db *sql.DB, repo RoleRepository) *RoleService {
	return &RoleService{db: db, repo: repo}
}

type CreateRoleInput struct {
	Name        string
	Permissions []string
}

type UpdateRoleInput struct {
	Name        *string
	Permissions []string // nil keeps the current permissions
}

func (s *RoleService) List(ctx context.Context, session model.Session) ([]model.Role, error) {
	return s.repo.List(ctx, s.db, session.WorkspaceID)
}

func validRoleName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxRoleNameRunes {
		return "", fmt.Errorf("%w: role name must be 1 to %d characters", ErrInvalidInput, maxRoleNameRunes)
	}
	return name, nil
}

// normalizePermissions checks every entry against the fixed list and returns
// them deduplicated and sorted.
func normalizePermissions(perms []string) ([]string, error) {
	out := slices.Clone(perms)
	if out == nil {
		out = []string{}
	}
	slices.Sort(out)
	out = slices.Compact(out)
	for _, p := range out {
		if !model.ValidPermission(p) {
			return nil, fmt.Errorf("%w: unknown permission %q", ErrInvalidInput, p)
		}
	}
	return out, nil
}

func (s *RoleService) Create(ctx context.Context, session model.Session, in CreateRoleInput) (model.Role, error) {
	if err := require(session, model.PermRoleManage); err != nil {
		return model.Role{}, err
	}
	name, err := validRoleName(in.Name)
	if err != nil {
		return model.Role{}, err
	}
	perms, err := normalizePermissions(in.Permissions)
	if err != nil {
		return model.Role{}, err
	}
	now := nowUTC()
	role := model.Role{ID: model.NewID(), WorkspaceID: session.WorkspaceID, Name: name, Permissions: perms, CreatedAt: now, UpdatedAt: now}
	err = database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkName(ctx, tx, role.WorkspaceID, name, ""); err != nil {
			return err
		}
		return s.repo.Insert(ctx, tx, role)
	})
	if err != nil {
		return model.Role{}, err
	}
	return role, nil
}

func (s *RoleService) checkName(ctx context.Context, q database.DBTX, workspaceID, name, exceptID string) error {
	taken, err := s.repo.NameTaken(ctx, q, workspaceID, name, exceptID)
	if err != nil {
		return err
	}
	if taken {
		return ErrRoleNameTaken
	}
	return nil
}

// get loads a live role; the owner role is rejected when mutating is true.
func (s *RoleService) get(ctx context.Context, q database.DBTX, workspaceID, id string, mutating bool) (model.Role, error) {
	role, err := s.repo.Get(ctx, q, workspaceID, id)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Role{}, fmt.Errorf("%w: role", ErrNotFound)
	}
	if err != nil {
		return model.Role{}, err
	}
	if mutating && role.SystemKey == model.RoleOwner {
		return model.Role{}, ErrForbidden
	}
	return role, nil
}

func (s *RoleService) Update(ctx context.Context, session model.Session, id string, in UpdateRoleInput) (model.Role, error) {
	if err := require(session, model.PermRoleManage); err != nil {
		return model.Role{}, err
	}
	var role model.Role
	err := database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if role, err = s.get(ctx, tx, session.WorkspaceID, id, true); err != nil {
			return err
		}
		if in.Name != nil {
			if role.Name, err = validRoleName(*in.Name); err != nil {
				return err
			}
			if err := s.checkName(ctx, tx, role.WorkspaceID, role.Name, role.ID); err != nil {
				return err
			}
		}
		if in.Permissions != nil {
			if role.Permissions, err = normalizePermissions(in.Permissions); err != nil {
				return err
			}
		}
		role.UpdatedAt = nowUTC()
		return s.repo.Update(ctx, tx, role)
	})
	if err != nil {
		return model.Role{}, err
	}
	return role, nil
}

func (s *RoleService) Delete(ctx context.Context, session model.Session, id string) error {
	if err := require(session, model.PermRoleManage); err != nil {
		return err
	}
	return database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.get(ctx, tx, session.WorkspaceID, id, true); err != nil {
			return err
		}
		n, err := s.repo.MemberCount(ctx, tx, session.WorkspaceID, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrRoleInUse
		}
		return s.repo.SoftDelete(ctx, tx, session.WorkspaceID, id, nowUTC())
	})
}

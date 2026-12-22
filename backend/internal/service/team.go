package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/emre-tiryaki/YAP/backend/internal/database"
	"github.com/emre-tiryaki/YAP/backend/internal/model"
)

const maxTeamNameRunes = 50

type TeamRepository interface {
	List(ctx context.Context, q database.DBTX, workspaceID string) ([]model.Team, error)
	Get(ctx context.Context, q database.DBTX, workspaceID, id string) (model.Team, error)
	Insert(ctx context.Context, q database.DBTX, t model.Team) error
	Rename(ctx context.Context, q database.DBTX, workspaceID, id, name, now string) error
	NameTaken(ctx context.Context, q database.DBTX, workspaceID, name, exceptID string) (bool, error)
	SoftDelete(ctx context.Context, q database.DBTX, workspaceID, id, now string) error
	Members(ctx context.Context, q database.DBTX, workspaceID, teamID string) ([]model.TeamMember, error)
	MembershipLive(ctx context.Context, q database.DBTX, workspaceID, membershipID string) (bool, error)
	UpsertMember(ctx context.Context, q database.DBTX, workspaceID, teamID, membershipID, role, now string) error
	RemoveMember(ctx context.Context, q database.DBTX, workspaceID, teamID, membershipID, now string) (bool, error)
}

type TeamService struct {
	db   *sql.DB
	repo TeamRepository
}

func NewTeamService(db *sql.DB, repo TeamRepository) *TeamService {
	return &TeamService{db: db, repo: repo}
}

func validTeamName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxTeamNameRunes {
		return "", fmt.Errorf("%w: team name must be 1 to %d characters", ErrInvalidInput, maxTeamNameRunes)
	}
	return name, nil
}

func (s *TeamService) List(ctx context.Context, session model.Session) ([]model.Team, error) {
	return s.repo.List(ctx, s.db, session.WorkspaceID)
}

func (s *TeamService) checkName(ctx context.Context, q database.DBTX, workspaceID, name, exceptID string) error {
	taken, err := s.repo.NameTaken(ctx, q, workspaceID, name, exceptID)
	if err != nil {
		return err
	}
	if taken {
		return ErrTeamNameTaken
	}
	return nil
}

func (s *TeamService) Create(ctx context.Context, session model.Session, name string) (model.Team, error) {
	if err := require(session, model.PermTeamManage); err != nil {
		return model.Team{}, err
	}
	if session.WorkspaceKind == model.KindPersonal {
		return model.Team{}, fmt.Errorf("%w: a personal workspace has no teams", ErrInvalidInput)
	}
	name, err := validTeamName(name)
	if err != nil {
		return model.Team{}, err
	}
	now := nowUTC()
	team := model.Team{ID: model.NewID(), WorkspaceID: session.WorkspaceID, Name: name, CreatedAt: now, UpdatedAt: now}
	err = database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkName(ctx, tx, team.WorkspaceID, name, ""); err != nil {
			return err
		}
		return s.repo.Insert(ctx, tx, team)
	})
	if err != nil {
		return model.Team{}, err
	}
	return team, nil
}

func (s *TeamService) Update(ctx context.Context, session model.Session, id, name string) (model.Team, error) {
	if err := require(session, model.PermTeamManage); err != nil {
		return model.Team{}, err
	}
	name, err := validTeamName(name)
	if err != nil {
		return model.Team{}, err
	}
	var team model.Team
	err = database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if team, err = s.repo.Get(ctx, tx, session.WorkspaceID, id); err != nil {
			return notFound(err, "team")
		}
		if err := s.checkName(ctx, tx, team.WorkspaceID, name, id); err != nil {
			return err
		}
		team.Name, team.UpdatedAt = name, nowUTC()
		return s.repo.Rename(ctx, tx, team.WorkspaceID, id, name, team.UpdatedAt)
	})
	if err != nil {
		return model.Team{}, err
	}
	return team, nil
}

func (s *TeamService) Delete(ctx context.Context, session model.Session, id string) error {
	if err := require(session, model.PermTeamManage); err != nil {
		return err
	}
	return database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.repo.Get(ctx, tx, session.WorkspaceID, id); err != nil {
			return notFound(err, "team")
		}
		return s.repo.SoftDelete(ctx, tx, session.WorkspaceID, id, nowUTC())
	})
}

func (s *TeamService) Members(ctx context.Context, session model.Session, teamID string) ([]model.TeamMember, error) {
	if _, err := s.repo.Get(ctx, s.db, session.WorkspaceID, teamID); err != nil {
		return nil, notFound(err, "team")
	}
	return s.repo.Members(ctx, s.db, session.WorkspaceID, teamID)
}

// AddMember adds a live member to the team, or changes their role there.
func (s *TeamService) AddMember(ctx context.Context, session model.Session, teamID, membershipID, role string) error {
	if err := require(session, model.PermTeamManage); err != nil {
		return err
	}
	if role != model.TeamRoleLead && role != model.TeamRoleMember {
		return fmt.Errorf("%w: team role must be lead or member", ErrInvalidInput)
	}
	return database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.repo.Get(ctx, tx, session.WorkspaceID, teamID); err != nil {
			return notFound(err, "team")
		}
		live, err := s.repo.MembershipLive(ctx, tx, session.WorkspaceID, membershipID)
		if err != nil {
			return err
		}
		if !live {
			return fmt.Errorf("%w: membership is unknown or has left", ErrInvalidInput)
		}
		return s.repo.UpsertMember(ctx, tx, session.WorkspaceID, teamID, membershipID, role, nowUTC())
	})
}

func (s *TeamService) RemoveMember(ctx context.Context, session model.Session, teamID, membershipID string) error {
	if err := require(session, model.PermTeamManage); err != nil {
		return err
	}
	return database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.repo.Get(ctx, tx, session.WorkspaceID, teamID); err != nil {
			return notFound(err, "team")
		}
		removed, err := s.repo.RemoveMember(ctx, tx, session.WorkspaceID, teamID, membershipID, nowUTC())
		if err != nil {
			return err
		}
		if !removed {
			return fmt.Errorf("%w: team member", ErrNotFound)
		}
		return nil
	})
}

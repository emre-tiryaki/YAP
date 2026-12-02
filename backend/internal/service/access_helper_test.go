package service

import (
	"context"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
)

// accessEnv is a team workspace plus every service the access tests call.
type accessEnv struct {
	teamEnv
	projects *ProjectService
	tasks    *TaskService
	comments *CommentService
	labels   *LabelService
	search   *SearchService
	access   *AccessService
	teams    *TeamService
	members  *MemberService
}

func newAccessEnv(t *testing.T) accessEnv {
	t.Helper()
	e := newTeamEnv(t)
	projectRepo := repository.NewProjectRepository()
	taskRepo := repository.NewTaskRepository()
	accessRepo := repository.NewAccessRepository()
	return accessEnv{
		teamEnv:  e,
		projects: NewProjectService(e.db, projectRepo, repository.NewSettingsRepository()).WithAccess(accessRepo),
		tasks:    NewTaskService(e.db, projectRepo, taskRepo, repository.NewTaskActivityRepository()),
		comments: NewCommentService(e.db, taskRepo, repository.NewCommentRepository()),
		labels:   NewLabelService(e.db, projectRepo, repository.NewLabelRepository()),
		search:   NewSearchService(e.db, repository.NewSearchRepository()),
		access:   NewAccessService(e.db, accessRepo, projectRepo),
		teams:    NewTeamService(e.db, repository.NewTeamRepository()),
		members:  NewMemberService(e.db, repository.NewMemberRepository(), e.roleRepo),
	}
}

// reload loads the member's session again, e.g. after a team change.
func (e accessEnv) reload(t *testing.T, s model.Session) model.Session {
	t.Helper()
	s, err := e.sessions.ForWorkspace(context.Background(), s.UserID, e.workspaceID)
	if err != nil {
		t.Fatalf("ForWorkspace() error = %v", err)
	}
	return s
}

func (e accessEnv) team(t *testing.T, owner model.Session, name string) model.Team {
	t.Helper()
	team, err := e.teams.Create(context.Background(), owner, name)
	if err != nil {
		t.Fatalf("Create team error = %v", err)
	}
	return team
}

// addToTeam puts the member in the team and returns their reloaded session.
func (e accessEnv) addToTeam(t *testing.T, owner model.Session, teamID string, member model.Session) model.Session {
	t.Helper()
	if err := e.teams.AddMember(context.Background(), owner, teamID, member.MembershipID, model.TeamRoleMember); err != nil {
		t.Fatalf("AddMember() error = %v", err)
	}
	return e.reload(t, member)
}

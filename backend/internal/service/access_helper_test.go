package service

import (
	"context"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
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

func newAccessEnv(t *testing.T, r testRepos) accessEnv {
	t.Helper()
	e := newTeamEnv(t, r)
	return accessEnv{
		teamEnv:  e,
		projects: NewProjectService(e.db, r.project, r.settings).WithAccess(r.access),
		tasks:    NewTaskService(e.db, r.project, r.task, r.activity),
		comments: NewCommentService(e.db, r.task, r.comment),
		labels:   NewLabelService(e.db, r.project, r.label),
		search:   NewSearchService(e.db, r.search),
		access:   NewAccessService(e.db, r.access, r.project),
		teams:    NewTeamService(e.db, r.team),
		members:  NewMemberService(e.db, r.member, e.roleRepo),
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

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
)

func TestMemberRules(t *testing.T) { eachBackend(t, testMemberRules) }

func testMemberRules(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	admin := e.member(t, e.roles[model.RoleAdmin])
	member := e.member(t, e.roles[model.RoleMember])
	viewer := e.member(t, e.roles[model.RoleViewer])
	ownerRole, adminRole, viewerRole := e.roles[model.RoleOwner], e.roles[model.RoleAdmin], e.roles[model.RoleViewer]

	tests := []struct {
		name string
		run  func() error
		want error
	}{
		{"viewer cannot change a role", func() error { _, err := e.members.UpdateRole(ctx, viewer, member.MembershipID, viewerRole); return err }, ErrForbidden},
		{"viewer cannot remove", func() error { return e.members.Remove(ctx, viewer, member.MembershipID) }, ErrForbidden},
		{"admin cannot grant owner", func() error { _, err := e.members.UpdateRole(ctx, admin, member.MembershipID, ownerRole); return err }, ErrForbidden},
		{"admin cannot make self owner", func() error { _, err := e.members.UpdateRole(ctx, admin, admin.MembershipID, ownerRole); return err }, ErrForbidden},
		{"admin cannot demote an owner", func() error { _, err := e.members.UpdateRole(ctx, admin, owner.MembershipID, adminRole); return err }, ErrForbidden},
		{"admin cannot remove an owner", func() error { return e.members.Remove(ctx, admin, owner.MembershipID) }, ErrForbidden},
		{"unknown role", func() error {
			_, err := e.members.UpdateRole(ctx, owner, member.MembershipID, model.NewID())
			return err
		}, ErrInvalidInput},
		{"unknown member", func() error { _, err := e.members.UpdateRole(ctx, owner, model.NewID(), viewerRole); return err }, ErrNotFound},
		{"unknown member remove", func() error { return e.members.Remove(ctx, owner, model.NewID()) }, ErrNotFound},
		{"admin changes a member", func() error { _, err := e.members.UpdateRole(ctx, admin, member.MembershipID, viewerRole); return err }, nil},
		{"owner grants owner", func() error { _, err := e.members.UpdateRole(ctx, owner, member.MembershipID, ownerRole); return err }, nil},
		// Two owners now: the first owner may be demoted or may leave.
		{"a stale non-owner session cannot demote an owner", func() error { _, err := e.members.UpdateRole(ctx, member, owner.MembershipID, adminRole); return err }, ErrForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.run(); !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestLastOwner(t *testing.T) { eachBackend(t, testLastOwner) }

func testLastOwner(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	adminRole, viewerRole := e.roles[model.RoleAdmin], e.roles[model.RoleViewer]

	for _, tt := range []struct {
		name string
		run  func() error
	}{
		{"demote", func() error { _, err := e.members.UpdateRole(ctx, owner, owner.MembershipID, adminRole); return err }},
		{"remove", func() error { return e.members.Remove(ctx, owner, owner.MembershipID) }},
		{"leave", func() error { return e.members.Leave(ctx, owner) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.run(); !errors.Is(err, ErrLastOwner) {
				t.Errorf("error = %v, want ErrLastOwner", err)
			}
		})
	}
	// Setting the owner role again is not a demotion.
	if _, err := e.members.UpdateRole(ctx, owner, owner.MembershipID, e.roles[model.RoleOwner]); err != nil {
		t.Errorf("UpdateRole(owner to owner) error = %v", err)
	}

	second := e.member(t, viewerRole)
	if _, err := e.members.UpdateRole(ctx, owner, second.MembershipID, e.roles[model.RoleOwner]); err != nil {
		t.Fatal(err)
	}
	// With two owners one may demote themselves, then the other is last.
	if _, err := e.members.UpdateRole(ctx, owner, owner.MembershipID, adminRole); err != nil {
		t.Fatalf("demote with a second owner error = %v", err)
	}
	second = e.reload(t, second)
	if err := e.members.Leave(ctx, second); !errors.Is(err, ErrLastOwner) {
		t.Errorf("Leave() as the last owner error = %v, want ErrLastOwner", err)
	}
	// The demoted admin cannot remove the last owner either.
	if err := e.members.Remove(ctx, e.reload(t, owner), second.MembershipID); !errors.Is(err, ErrForbidden) {
		t.Errorf("Remove() of an owner by an admin error = %v, want ErrForbidden", err)
	}
}

func TestLeaveClosesTeamsAndAssignments(t *testing.T) {
	eachBackend(t, testLeaveClosesTeamsAndAssignments)
}

func testLeaveClosesTeamsAndAssignments(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	team := e.team(t, owner, "Core")
	member := e.addToTeam(t, owner, team.ID, e.member(t, e.roles[model.RoleMember]))
	project, _ := e.projects.Create(ctx, owner, CreateProjectInput{Name: "P"})
	task, err := e.tasks.Create(ctx, member, project.ID, CreateTaskInput{Title: "T"}) // assigned to the creator
	if err != nil {
		t.Fatal(err)
	}

	list, err := e.members.List(ctx, owner)
	if err != nil || len(list) != 2 {
		t.Fatalf("List() = %+v, %v; want 2 members", list, err)
	}
	for _, m := range list {
		if m.ID == member.MembershipID && (len(m.TeamIDs) != 1 || m.TeamIDs[0] != team.ID || m.RoleName != "Member" || m.DisplayName == "") {
			t.Errorf("member listing = %+v", m)
		}
	}

	if err := e.members.Leave(ctx, member); err != nil {
		t.Fatalf("Leave() error = %v", err)
	}
	var left any
	e.db.QueryRow(e.repos.rebind(`SELECT left_at FROM memberships WHERE id = ?`), member.MembershipID).Scan(&left)
	var teams, assignees int
	e.db.QueryRow(e.repos.rebind(`SELECT COUNT(*) FROM team_members WHERE membership_id = ? AND removed_at IS NULL`), member.MembershipID).Scan(&teams)
	e.db.QueryRow(e.repos.rebind(`SELECT COUNT(*) FROM task_assignees WHERE task_id = ? AND membership_id = ? AND removed_at IS NULL`), task.ID, member.MembershipID).Scan(&assignees)
	if left == nil || teams != 0 || assignees != 0 {
		t.Errorf("after leaving: left_at = %v, open team rows = %d, open assignments = %d", left, teams, assignees)
	}
	if list, _ := e.members.List(ctx, owner); len(list) != 1 {
		t.Errorf("List() after leaving = %d members, want 1", len(list))
	}
	if _, err := e.sessions.ForWorkspace(ctx, member.UserID, e.workspaceID); !errors.Is(err, ErrNotFound) {
		t.Errorf("ForWorkspace() after leaving error = %v, want ErrNotFound", err)
	}
	if err := e.members.Leave(ctx, member); !errors.Is(err, ErrNotFound) {
		t.Errorf("Leave() twice error = %v, want ErrNotFound", err)
	}
}

func TestRemoveClosesTeamsAndAssignments(t *testing.T) {
	eachBackend(t, testRemoveClosesTeamsAndAssignments)
}

func testRemoveClosesTeamsAndAssignments(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	team := e.team(t, owner, "Core")
	member := e.addToTeam(t, owner, team.ID, e.member(t, e.roles[model.RoleMember]))
	if err := e.members.Remove(ctx, owner, member.MembershipID); err != nil {
		t.Fatal(err)
	}
	members, _ := e.teams.Members(ctx, owner, team.ID)
	if len(members) != 0 {
		t.Errorf("team members after removal = %+v, want none", members)
	}
}

func TestMemberChangesRejectedInPersonalWorkspace(t *testing.T) {
	ctx := context.Background()
	db, session := newTestDB(t)
	svc := NewMemberService(db, repository.NewMemberRepository(), repository.NewRoleRepository())
	if err := svc.Leave(ctx, session); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("Leave() error = %v, want ErrInvalidInput", err)
	}
	if err := svc.Remove(ctx, session, session.MembershipID); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("Remove() error = %v, want ErrInvalidInput", err)
	}
	if _, err := svc.UpdateRole(ctx, session, session.MembershipID, session.RoleID); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("UpdateRole() error = %v, want ErrInvalidInput", err)
	}
	if list, err := svc.List(ctx, session); err != nil || len(list) != 1 {
		t.Errorf("List() = %+v, %v; want the one member", list, err)
	}
}

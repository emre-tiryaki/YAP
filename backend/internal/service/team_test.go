package service

import (
	"context"
	"errors"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
)

func TestTeamCRUD(t *testing.T) { eachBackend(t, testTeamCRUD) }

func testTeamCRUD(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	viewer := e.member(t, e.roles[model.RoleViewer])

	team, err := e.teams.Create(ctx, owner, "  Core  ")
	if err != nil || team.Name != "Core" {
		t.Fatalf("Create() = %+v, %v; want a trimmed name", team, err)
	}
	for _, tt := range []struct {
		name string
		run  func() error
		want error
	}{
		{"duplicate name", func() error { _, err := e.teams.Create(ctx, owner, "Core"); return err }, ErrTeamNameTaken},
		{"duplicate is a conflict", func() error { _, err := e.teams.Create(ctx, owner, "Core"); return err }, ErrConflict},
		{"empty name", func() error { _, err := e.teams.Create(ctx, owner, "  "); return err }, ErrInvalidInput},
		{"long name", func() error {
			_, err := e.teams.Create(ctx, owner, string(make([]rune, 51)))
			return err
		}, ErrInvalidInput},
		{"viewer create", func() error { _, err := e.teams.Create(ctx, viewer, "X"); return err }, ErrForbidden},
		{"viewer rename", func() error { _, err := e.teams.Update(ctx, viewer, team.ID, "X"); return err }, ErrForbidden},
		{"viewer delete", func() error { return e.teams.Delete(ctx, viewer, team.ID) }, ErrForbidden},
		{"rename missing", func() error { _, err := e.teams.Update(ctx, owner, "missing", "X"); return err }, ErrNotFound},
		{"delete missing", func() error { return e.teams.Delete(ctx, owner, "missing") }, ErrNotFound},
		{"members of missing", func() error { _, err := e.teams.Members(ctx, owner, "missing"); return err }, ErrNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.run(); !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}

	other, _ := e.teams.Create(ctx, owner, "Other")
	if _, err := e.teams.Update(ctx, owner, other.ID, "Core"); !errors.Is(err, ErrTeamNameTaken) {
		t.Errorf("rename to a used name error = %v, want ErrTeamNameTaken", err)
	}
	renamed, err := e.teams.Update(ctx, owner, team.ID, "Platform")
	if err != nil || renamed.Name != "Platform" {
		t.Fatalf("Update() = %+v, %v", renamed, err)
	}
	// Anyone in the workspace may read the list.
	list, err := e.teams.List(ctx, viewer)
	if err != nil || len(list) != 2 {
		t.Fatalf("List() = %+v, %v; want 2 teams", list, err)
	}
	if err := e.teams.Delete(ctx, owner, team.ID); err != nil {
		t.Fatal(err)
	}
	// The name is free again after the delete.
	if _, err := e.teams.Create(ctx, owner, "Platform"); err != nil {
		t.Errorf("Create() after delete error = %v", err)
	}
}

func TestTeamsRejectedInPersonalWorkspace(t *testing.T) {
	db, session := newTestDB(t)
	svc := NewTeamService(db, repository.NewTeamRepository())
	if _, err := svc.Create(context.Background(), session, "Core"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("Create() error = %v, want ErrInvalidInput", err)
	}
}

func TestTeamMembers(t *testing.T) { eachBackend(t, testTeamMembers) }

func testTeamMembers(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	a := e.member(t, e.roles[model.RoleMember])
	b := e.member(t, e.roles[model.RoleMember])
	team := e.team(t, owner, "Core")

	if err := e.teams.AddMember(ctx, owner, team.ID, a.MembershipID, "boss"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("AddMember(bad role) error = %v, want ErrInvalidInput", err)
	}
	if err := e.teams.AddMember(ctx, owner, team.ID, model.NewID(), model.TeamRoleMember); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("AddMember(unknown membership) error = %v, want ErrInvalidInput", err)
	}
	if err := e.teams.AddMember(ctx, a, team.ID, b.MembershipID, model.TeamRoleMember); !errors.Is(err, ErrForbidden) {
		t.Errorf("AddMember(member role) error = %v, want ErrForbidden", err)
	}
	if err := e.teams.AddMember(ctx, owner, team.ID, a.MembershipID, model.TeamRoleMember); err != nil {
		t.Fatal(err)
	}
	// Adding again changes the role, it does not duplicate the row.
	if err := e.teams.AddMember(ctx, owner, team.ID, a.MembershipID, model.TeamRoleLead); err != nil {
		t.Fatal(err)
	}
	members, err := e.teams.Members(ctx, a, team.ID)
	if err != nil || len(members) != 1 || members[0].Role != model.TeamRoleLead || members[0].DisplayName == "" {
		t.Fatalf("Members() = %+v, %v; want one lead", members, err)
	}

	// A member who left cannot be added.
	if err := e.members.Remove(ctx, owner, b.MembershipID); err != nil {
		t.Fatal(err)
	}
	if err := e.teams.AddMember(ctx, owner, team.ID, b.MembershipID, model.TeamRoleMember); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("AddMember(left member) error = %v, want ErrInvalidInput", err)
	}

	if err := e.teams.RemoveMember(ctx, owner, team.ID, b.MembershipID); !errors.Is(err, ErrNotFound) {
		t.Errorf("RemoveMember(not a member) error = %v, want ErrNotFound", err)
	}
	if err := e.teams.RemoveMember(ctx, owner, team.ID, a.MembershipID); err != nil {
		t.Fatal(err)
	}
	// Re-adding after removal reuses the row.
	if err := e.teams.AddMember(ctx, owner, team.ID, a.MembershipID, model.TeamRoleMember); err != nil {
		t.Fatal(err)
	}
	var rows int
	e.db.QueryRow(e.repos.rebind(`SELECT COUNT(*) FROM team_members WHERE team_id = ?`), team.ID).Scan(&rows)
	if rows != 1 {
		t.Errorf("team_members rows = %d, want 1", rows)
	}
}

func TestDeleteTeamClosesMemberships(t *testing.T) { eachBackend(t, testDeleteTeamClosesMemberships) }

func testDeleteTeamClosesMemberships(t *testing.T, rp testRepos) {
	ctx := context.Background()
	e := newAccessEnv(t, rp)
	owner := e.member(t, e.roles[model.RoleOwner])
	team := e.team(t, owner, "Core")
	member := e.addToTeam(t, owner, team.ID, e.member(t, e.roles[model.RoleMember]))
	project, _ := e.projects.Create(ctx, owner, CreateProjectInput{Name: "P"})
	if _, err := e.access.SetProject(ctx, owner, project.ID, model.AccessList{Restricted: true, TeamIDs: []string{team.ID}}); err != nil {
		t.Fatal(err)
	}
	if err := e.teams.Delete(ctx, owner, team.ID); err != nil {
		t.Fatal(err)
	}
	var open int
	e.db.QueryRow(e.repos.rebind(`SELECT COUNT(*) FROM team_members WHERE team_id = ? AND removed_at IS NULL`), team.ID).Scan(&open)
	if open != 0 {
		t.Errorf("open team_members rows = %d, want 0", open)
	}
	e.db.QueryRow(e.repos.rebind(`SELECT COUNT(*) FROM project_access WHERE team_id = ? AND removed_at IS NULL`), team.ID).Scan(&open)
	if open != 0 {
		t.Errorf("open project_access rows = %d, want 0", open)
	}
	if got := e.reload(t, member); len(got.TeamIDs) != 0 {
		t.Errorf("TeamIDs after delete = %v, want none", got.TeamIDs)
	}
	if _, err := e.projects.Get(ctx, member, project.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get() via a deleted team error = %v, want ErrNotFound", err)
	}
}

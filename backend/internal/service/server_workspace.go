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

const kindTeam = "team"

// CreateTeamWorkspace creates a team workspace with its seeded roles and the caller as owner.
func (s *AuthService) CreateTeamWorkspace(ctx context.Context, userID, name string) (model.WorkspaceInfo, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 50 {
		return model.WorkspaceInfo{}, fmt.Errorf("%w: workspace name", ErrInvalidInput)
	}
	id := model.NewID()
	err := database.WithTx(ctx, s.db, func(tx *sql.Tx) error {
		now := s.stamp(s.now())
		// The sync row comes first: the server_seq trigger needs it when the workspace row is written.
		if err := s.repo.InsertWorkspaceSync(ctx, tx, id); err != nil {
			return err
		}
		if err := s.sessions.InsertWorkspace(ctx, tx, id, kindTeam, name, now); err != nil {
			return err
		}
		ownerRoleID, err := seedRoles(ctx, tx, s.roles, id, now)
		if err != nil {
			return err
		}
		return s.sessions.InsertMembership(ctx, tx, model.NewID(), id, userID, ownerRoleID, now)
	})
	if err != nil {
		return model.WorkspaceInfo{}, err
	}
	return model.WorkspaceInfo{ID: id, Name: name, Kind: kindTeam}, nil
}

// Workspaces lists the user's live workspaces.
func (s *AuthService) Workspaces(ctx context.Context, userID string) ([]model.WorkspaceInfo, error) {
	return s.sessions.UserWorkspaces(ctx, s.db, userID)
}

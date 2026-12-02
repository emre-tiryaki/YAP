package service

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/repository"
)

func TestSessionForWorkspace(t *testing.T) {
	ctx := context.Background()
	db, session := newTestDB(t)
	svc := NewSessionService(db, repository.NewSessionRepository(), repository.NewRoleRepository())

	got, err := svc.ForWorkspace(ctx, session.UserID, session.WorkspaceID)
	if err != nil {
		t.Fatalf("ForWorkspace() error = %v", err)
	}
	if !reflect.DeepEqual(got, session) {
		t.Errorf("ForWorkspace() = %+v, want %+v", got, session)
	}
	if got.WorkspaceKind != "personal" {
		t.Errorf("WorkspaceKind = %q, want personal", got.WorkspaceKind)
	}

	tests := []struct {
		name, userID, workspaceID, sql string
	}{
		{"unknown workspace", session.UserID, "nope", ""},
		{"unknown user", "nope", session.WorkspaceID, ""},
		{"left membership", session.UserID, session.WorkspaceID, `UPDATE memberships SET left_at = '2026-01-01T00:00:00Z'`},
		{"deleted workspace", session.UserID, session.WorkspaceID, `UPDATE workspaces SET deleted_at = '2026-01-01T00:00:00Z'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.sql != "" {
				if _, err := db.ExecContext(ctx, tt.sql); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := svc.ForWorkspace(ctx, tt.userID, tt.workspaceID); !errors.Is(err, ErrNotFound) {
				t.Errorf("ForWorkspace() error = %v, want ErrNotFound", err)
			}
		})
	}
}

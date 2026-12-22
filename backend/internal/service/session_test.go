package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
)

func TestSessionBootstrapIsIdempotent(t *testing.T) {
	db, first := newTestDB(t)

	second, err := NewSessionService(db, repository.NewSessionRepository(), repository.NewRoleRepository()).Bootstrap(context.Background(), "other")
	if err != nil {
		t.Fatalf("second bootstrap() error = %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Errorf("session changed: first = %+v, second = %+v", first, second)
	}
}

func TestSessionBootstrapPicksTheLoggedInUser(t *testing.T) {
	db, first := newTestDB(t)
	svc := NewSessionService(db, repository.NewSessionRepository(), repository.NewRoleRepository())

	// A newer user the device is logged in as wins over the oldest one.
	other := model.NewID()
	if _, err := db.Exec(`INSERT INTO users (id, display_name, created_at, updated_at) VALUES (?, 'srv', '2999-01-01T00:00:00Z', '2999-01-01T00:00:00Z')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO local_account (id, user_id, email, server_url) VALUES (1, ?, 'a@b.c', 'http://x')`, other); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Bootstrap(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != other || got.WorkspaceID == first.WorkspaceID {
		t.Errorf("Bootstrap() = %+v, want the logged-in user %s with their own workspace", got, other)
	}

	id := NewIdentity(first)
	id.Set(got)
	if id.Current().UserID != other {
		t.Errorf("Identity.Current() = %+v", id.Current())
	}
}

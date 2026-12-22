package realtime_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/realtime"
	"github.com/emre-tiryaki/YAP/backend/internal/testdb"
)

func TestHubFiltersDropsAndCancels(t *testing.T) {
	h := realtime.NewHub()
	ch, cancel := h.Subscribe([]string{"a"})
	h.Publish(realtime.Event{WorkspaceID: "b", Seq: 1})
	h.Publish(realtime.Event{WorkspaceID: "a", Seq: 2})
	if e := <-ch; e.Seq != 2 {
		t.Errorf("got %+v, want seq 2 of workspace a", e)
	}
	for i := 0; i < 40; i++ { // never blocks on a full buffer
		h.Publish(realtime.Event{WorkspaceID: "a", Seq: int64(i)})
	}
	if len(ch) != 16 {
		t.Errorf("buffered = %d, want 16", len(ch))
	}
	cancel()
	cancel()
	h.Publish(realtime.Event{WorkspaceID: "a", Seq: 99})
	for range ch { // drains and ends: the channel is closed
	}
}

func TestListenDeliversAfterCommit(t *testing.T) {
	db := testdb.Postgres(t)
	dsn := os.Getenv("YAP_TEST_PG_DSN")
	ws := model.NewID()
	const ts = "2026-01-01T00:00:00Z"
	setup, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Rollback()
	for _, q := range []string{
		`INSERT INTO workspace_sync (workspace_id) VALUES ($1)`,
		`INSERT INTO workspaces (id, kind, name, created_at, updated_at) VALUES ($1, 'team', 'w', '` + ts + `', '` + ts + `')`,
	} {
		if _, err := setup.Exec(q, ws); err != nil {
			t.Fatal(err)
		}
	}
	if err := setup.Commit(); err != nil {
		t.Fatal(err)
	}

	hub := realtime.NewHub()
	ch, cancel := hub.Subscribe([]string{ws})
	defer cancel()
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	go realtime.Listen(ctx, dsn, hub)

	// Writes before the listener is connected are missed; repeat until one arrives.
	var first realtime.Event
	for ready := false; !ready; {
		if _, err := db.Exec(`UPDATE workspaces SET name = name WHERE id = $1`, ws); err != nil {
			t.Fatal(err)
		}
		select {
		case first = <-ch:
			ready = true
		case <-time.After(100 * time.Millisecond):
		case <-ctx.Done():
			t.Fatal("no notification")
		}
	}
	if first.WorkspaceID != ws || first.Seq < 1 {
		t.Fatalf("event = %+v", first)
	}
	for len(ch) > 0 {
		<-ch
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE workspaces SET name = 'x' WHERE id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`UPDATE workspaces SET name = 'y' WHERE id = $1`, ws); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-ch:
		t.Fatalf("event %+v before commit", e)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case e := <-ch:
		if e.WorkspaceID != ws || e.Seq <= first.Seq {
			t.Errorf("event = %+v, want seq above %d", e, first.Seq)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event after commit")
	}
	select {
	case e := <-ch:
		t.Errorf("second event %+v for one transaction", e)
	case <-time.After(200 * time.Millisecond):
	}
}

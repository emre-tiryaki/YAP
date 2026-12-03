package service

import (
	"context"
	"testing"
	"time"

	"github.com/emre-tiryaki/YAP/backend/internal/model"
	"github.com/emre-tiryaki/YAP/backend/internal/repository"
)

func TestLocalPurge(t *testing.T) {
	ctx := context.Background()
	env := newTaskEnv(t)
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	old := now.Add(-31 * 24 * time.Hour).Format(time.RFC3339)
	young := now.Add(-29 * 24 * time.Hour).Format(time.RFC3339)

	p := env.project(t, "P")
	tasks := env.createTasks(t, p.ID, "old", "young", "parent")
	oldT, youngT, parent := tasks[0], tasks[1], tasks[2]
	child := env.subtask(t, parent.ID, "live child")
	comments := NewCommentService(env.db, repository.NewTaskRepository(), repository.NewCommentRepository())
	if _, err := comments.Create(ctx, env.session, oldT.ID, "bye"); err != nil {
		t.Fatal(err)
	}

	resID := model.NewID()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := env.db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO resources (id, workspace_id, kind, name, name_key, created_by, created_at, updated_at) VALUES (?, ?, 'folder', 'r', 'r', ?, ?, ?)`,
		resID, env.session.WorkspaceID, env.session.MembershipID, old, old)
	exec(`INSERT INTO task_resources (workspace_id, task_id, resource_id, linked_by, linked_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		env.session.WorkspaceID, oldT.ID, resID, env.session.MembershipID, old, old)
	exec(`UPDATE tasks SET deleted_at = ? WHERE id IN (?, ?)`, old, oldT.ID, parent.ID) // parent has a live child
	exec(`UPDATE tasks SET deleted_at = ? WHERE id = ?`, young, youngT.ID)

	var outbox int
	_ = env.db.QueryRow(`SELECT count(*) FROM sync_outbox`).Scan(&outbox)

	if err := NewLocalPurgeService(env.db, repository.NewPurgeRepository()).Purge(ctx, now); err != nil {
		t.Fatalf("Purge() error = %v", err)
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := env.db.QueryRow(q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM tasks WHERE id = ?`, oldT.ID); n != 0 {
		t.Errorf("old task kept")
	}
	for _, tbl := range []string{"task_comments", "task_assignees", "task_resources", "task_events"} {
		if n := count(`SELECT count(*) FROM `+tbl+` WHERE task_id = ?`, oldT.ID); n != 0 {
			t.Errorf("%s of the old task kept", tbl)
		}
	}
	for _, id := range []string{youngT.ID, parent.ID, child.ID} {
		if count(`SELECT count(*) FROM tasks WHERE id = ?`, id) != 1 {
			t.Errorf("task %s was purged, want kept", id)
		}
	}
	if n := count(`SELECT count(*) FROM sync_outbox`); n != outbox {
		t.Errorf("outbox rows = %d, want %d (purge must not queue)", n, outbox)
	}
	if n := count(`SELECT active FROM sync_apply`); n != 0 {
		t.Errorf("sync_apply left on")
	}
}

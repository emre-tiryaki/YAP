-- Sync client state (local only). The outbox holds the personal-workspace rows
-- that changed since the last push; the triggers below fill it once the device
-- is logged in to a server (local_account) and no pull is being applied.
CREATE TABLE sync_outbox (
    id         INTEGER PRIMARY KEY,
    table_name TEXT NOT NULL,
    -- JSON object of the primary key columns, keys sorted.
    row_pk     TEXT NOT NULL,
    queued_at  TEXT NOT NULL,
    UNIQUE (table_name, row_pk)
) STRICT;

CREATE TABLE sync_apply (
    id     INTEGER PRIMARY KEY CHECK (id = 1),
    active INTEGER NOT NULL CHECK (active IN (0, 1))
) STRICT;
INSERT INTO sync_apply (id, active) VALUES (1, 0);

-- No foreign key: the workspace row may not exist yet when the first pull starts.
CREATE TABLE sync_state (
    workspace_id TEXT PRIMARY KEY,
    cursor       INTEGER NOT NULL DEFAULT 0,
    access_epoch INTEGER NOT NULL DEFAULT 0,
    last_pull_at TEXT,
    last_error   TEXT
) STRICT;

CREATE TABLE sync_rejected (
    table_name TEXT NOT NULL,
    row_pk     TEXT NOT NULL,
    reason     TEXT NOT NULL,
    at         TEXT NOT NULL,
    PRIMARY KEY (table_name, row_pk)
) STRICT;

-- The server account this device's identity belongs to, once logged in.
CREATE TABLE local_account (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    user_id    TEXT NOT NULL,
    email      TEXT NOT NULL,
    server_url TEXT NOT NULL
) STRICT;

CREATE TRIGGER sync_outbox_workspaces_insert AFTER INSERT ON workspaces
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('workspaces', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_workspaces_update AFTER UPDATE ON workspaces
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('workspaces', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_roles_insert AFTER INSERT ON roles
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('roles', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_roles_update AFTER UPDATE ON roles
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('roles', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_memberships_insert AFTER INSERT ON memberships
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('memberships', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_memberships_update AFTER UPDATE ON memberships
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('memberships', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_projects_insert AFTER INSERT ON projects
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('projects', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_projects_update AFTER UPDATE ON projects
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('projects', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_plans_insert AFTER INSERT ON plans
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('plans', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_plans_update AFTER UPDATE ON plans
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('plans', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_statuses_insert AFTER INSERT ON statuses
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('statuses', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_statuses_update AFTER UPDATE ON statuses
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('statuses', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_labels_insert AFTER INSERT ON labels
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('labels', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_labels_update AFTER UPDATE ON labels
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('labels', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_tasks_insert AFTER INSERT ON tasks
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('tasks', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_tasks_update AFTER UPDATE ON tasks
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('tasks', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_comments_insert AFTER INSERT ON task_comments
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_comments', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_comments_update AFTER UPDATE ON task_comments
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_comments', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_events_insert AFTER INSERT ON task_events
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_events', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_events_update AFTER UPDATE ON task_events
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_events', json_object('id', NEW.id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_assignees_insert AFTER INSERT ON task_assignees
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_assignees', json_object('membership_id', NEW.membership_id, 'task_id', NEW.task_id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_assignees_update AFTER UPDATE ON task_assignees
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_assignees', json_object('membership_id', NEW.membership_id, 'task_id', NEW.task_id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_labels_insert AFTER INSERT ON task_labels
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_labels', json_object('label_id', NEW.label_id, 'task_id', NEW.task_id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_labels_update AFTER UPDATE ON task_labels
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_labels', json_object('label_id', NEW.label_id, 'task_id', NEW.task_id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_relations_insert AFTER INSERT ON task_relations
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_relations', json_object('related_task_id', NEW.related_task_id, 'task_id', NEW.task_id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

CREATE TRIGGER sync_outbox_task_relations_update AFTER UPDATE ON task_relations
WHEN (SELECT active FROM sync_apply) = 0
 AND (SELECT kind FROM workspaces WHERE id = NEW.workspace_id) = 'personal'
 AND EXISTS (SELECT 1 FROM local_account)
BEGIN
    INSERT INTO sync_outbox (table_name, row_pk, queued_at)
    VALUES ('task_relations', json_object('related_task_id', NEW.related_task_id, 'task_id', NEW.task_id), strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (table_name, row_pk) DO UPDATE
    SET id = (SELECT coalesce(max(id), 0) + 1 FROM sync_outbox), queued_at = excluded.queued_at;
END;

-- PostgreSQL schema of the server: the synchronized tables as in
-- migrations/sqlite (after migration 016) plus the server-only tables.
-- Ids, timestamps (RFC 3339 UTC) and JSON stay TEXT, booleans stay INTEGER, so
-- repository SQL can stay close to the SQLite one. Every foreign key is
-- DEFERRABLE INITIALLY DEFERRED so a pushed batch can arrive in any order.
-- server_seq is stamped by the writing transaction (docs/database.md section 7).

CREATE TABLE users (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    display_name TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL
);

CREATE TABLE workspaces (
    id         TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    kind       TEXT NOT NULL CHECK (kind IN ('personal', 'team')),
    name       TEXT NOT NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    deleted_at TEXT,
    server_seq BIGINT NOT NULL DEFAULT 0
);
CREATE INDEX idx_workspaces_id_server_seq ON workspaces (id, server_seq);

CREATE TABLE roles (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    name         TEXT NOT NULL,
    system_key   TEXT CHECK (system_key IS NULL OR system_key IN ('owner', 'admin', 'member', 'viewer')),
    permissions  TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    UNIQUE (id, workspace_id)
);
CREATE UNIQUE INDEX idx_roles_workspace_id_name ON roles (workspace_id, name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX idx_roles_workspace_id_system_key ON roles (workspace_id, system_key) WHERE system_key IS NOT NULL;
CREATE INDEX idx_roles_workspace_id_server_seq ON roles (workspace_id, server_seq);

CREATE TABLE memberships (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    user_id      TEXT NOT NULL REFERENCES users (id) DEFERRABLE INITIALLY DEFERRED,
    role_id      TEXT NOT NULL,
    joined_at    TEXT NOT NULL,
    left_at      TEXT,
    updated_at   TEXT NOT NULL,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    UNIQUE (workspace_id, user_id),
    UNIQUE (id, workspace_id),
    FOREIGN KEY (role_id, workspace_id) REFERENCES roles (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_memberships_user_id ON memberships (user_id);
CREATE INDEX idx_memberships_role_id ON memberships (role_id);
CREATE INDEX idx_memberships_workspace_id_server_seq ON memberships (workspace_id, server_seq);

CREATE TABLE teams (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    name         TEXT NOT NULL,
    color        TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    UNIQUE (id, workspace_id)
);
CREATE UNIQUE INDEX idx_teams_workspace_id_name
    ON teams (workspace_id, name)
    WHERE deleted_at IS NULL;
CREATE INDEX idx_teams_workspace_id_server_seq ON teams (workspace_id, server_seq);

CREATE TABLE projects (
    id               TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id     TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    name             TEXT NOT NULL,
    description      TEXT,
    icon             TEXT,
    identifier       TEXT,
    next_task_number INTEGER NOT NULL DEFAULT 1,
    restricted       INTEGER NOT NULL DEFAULT 0 CHECK (restricted IN (0, 1)),
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    archived_at      TEXT,
    deleted_at       TEXT,
    server_seq       BIGINT NOT NULL DEFAULT 0,
    UNIQUE (id, workspace_id)
);
CREATE INDEX idx_projects_workspace_id
    ON projects (workspace_id)
    WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX idx_projects_workspace_id_identifier
    ON projects (workspace_id, identifier)
    WHERE deleted_at IS NULL;
CREATE INDEX idx_projects_workspace_id_server_seq ON projects (workspace_id, server_seq);

CREATE TABLE project_teams (
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    project_id   TEXT NOT NULL,
    team_id      TEXT NOT NULL,
    added_at     TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    removed_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (project_id, team_id),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (team_id, workspace_id) REFERENCES teams (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_project_teams_team_id ON project_teams (team_id);
CREATE INDEX idx_project_teams_workspace_id_server_seq ON project_teams (workspace_id, server_seq);

CREATE TABLE team_members (
    workspace_id  TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    membership_id TEXT NOT NULL,
    team_id       TEXT NOT NULL,
    role          TEXT NOT NULL CHECK (role IN ('lead', 'member')),
    added_at      TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    removed_at    TEXT,
    server_seq    BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (membership_id, team_id),
    FOREIGN KEY (membership_id, workspace_id) REFERENCES memberships (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (team_id, workspace_id) REFERENCES teams (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_team_members_team_id ON team_members (team_id);
CREATE INDEX idx_team_members_workspace_id_server_seq ON team_members (workspace_id, server_seq);

CREATE TABLE project_access (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    project_id   TEXT NOT NULL,
    role_id      TEXT,
    team_id      TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    removed_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    CHECK ((role_id IS NULL) <> (team_id IS NULL)),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (role_id, workspace_id) REFERENCES roles (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (team_id, workspace_id) REFERENCES teams (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
-- One row per project and role / team; re-adding clears removed_at.
CREATE UNIQUE INDEX idx_project_access_project_id_role_id ON project_access (project_id, role_id) WHERE role_id IS NOT NULL;
CREATE UNIQUE INDEX idx_project_access_project_id_team_id ON project_access (project_id, team_id) WHERE team_id IS NOT NULL;
CREATE INDEX idx_project_access_role_id ON project_access (role_id) WHERE removed_at IS NULL;
CREATE INDEX idx_project_access_team_id ON project_access (team_id) WHERE removed_at IS NULL;
CREATE INDEX idx_project_access_workspace_id_server_seq ON project_access (workspace_id, server_seq);

CREATE TABLE plans (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    project_id   TEXT NOT NULL,
    team_id      TEXT,
    name         TEXT NOT NULL,
    description  TEXT,
    icon         TEXT,
    restricted   INTEGER NOT NULL DEFAULT 0 CHECK (restricted IN (0, 1)),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    archived_at  TEXT,
    deleted_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    UNIQUE (id, workspace_id),
    UNIQUE (id, project_id),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (project_id, team_id) REFERENCES project_teams (project_id, team_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_plans_project_id_team_id
    ON plans (project_id, team_id)
    WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX idx_plans_project_id_team_id_name
    ON plans (project_id, COALESCE(team_id, ''), name)
    WHERE deleted_at IS NULL;
CREATE INDEX idx_plans_workspace_id_server_seq ON plans (workspace_id, server_seq);

CREATE TABLE plan_access (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    plan_id      TEXT NOT NULL,
    role_id      TEXT,
    team_id      TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    removed_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    CHECK ((role_id IS NULL) <> (team_id IS NULL)),
    FOREIGN KEY (plan_id, workspace_id) REFERENCES plans (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (role_id, workspace_id) REFERENCES roles (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (team_id, workspace_id) REFERENCES teams (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE UNIQUE INDEX idx_plan_access_plan_id_role_id ON plan_access (plan_id, role_id) WHERE role_id IS NOT NULL;
CREATE UNIQUE INDEX idx_plan_access_plan_id_team_id ON plan_access (plan_id, team_id) WHERE team_id IS NOT NULL;
CREATE INDEX idx_plan_access_role_id ON plan_access (role_id) WHERE removed_at IS NULL;
CREATE INDEX idx_plan_access_team_id ON plan_access (team_id) WHERE removed_at IS NULL;
CREATE INDEX idx_plan_access_workspace_id_server_seq ON plan_access (workspace_id, server_seq);

CREATE TABLE statuses (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    plan_id      TEXT NOT NULL,
    title        TEXT NOT NULL,
    description  TEXT,
    color        TEXT NOT NULL,
    category     TEXT NOT NULL CHECK (category IN ('todo', 'in_progress', 'done')),
    position     TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    UNIQUE (id, plan_id),
    FOREIGN KEY (plan_id, workspace_id) REFERENCES plans (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_statuses_plan_id_position ON statuses (plan_id, position);
CREATE INDEX idx_statuses_workspace_id_server_seq ON statuses (workspace_id, server_seq);

CREATE TABLE tasks (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    project_id   TEXT NOT NULL,
    plan_id      TEXT NOT NULL,
    status_id    TEXT NOT NULL,
    parent_id    TEXT,
    created_by   TEXT NOT NULL,
    title        TEXT NOT NULL,
    description  TEXT,
    position     TEXT NOT NULL,
    due_date     TEXT,
    start_date   TEXT,
    completed_at TEXT,
    priority     TEXT NOT NULL DEFAULT 'none' CHECK (priority IN ('urgent', 'high', 'medium', 'low', 'none')),
    number       INTEGER,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    UNIQUE (id, workspace_id),
    UNIQUE (id, project_id),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (plan_id, project_id) REFERENCES plans (id, project_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (status_id, plan_id) REFERENCES statuses (id, plan_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (parent_id, project_id) REFERENCES tasks (id, project_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (created_by, workspace_id) REFERENCES memberships (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_tasks_parent_id ON tasks (parent_id);
CREATE INDEX idx_tasks_project_id ON tasks (project_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_tasks_plan_id_status_id_position ON tasks (plan_id, status_id, position);
CREATE UNIQUE INDEX idx_tasks_project_id_number ON tasks (project_id, number);
CREATE INDEX idx_tasks_workspace_id_server_seq ON tasks (workspace_id, server_seq);

CREATE TABLE task_assignees (
    workspace_id  TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    task_id       TEXT NOT NULL,
    membership_id TEXT NOT NULL,
    assigned_at   TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    removed_at    TEXT,
    server_seq    BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (task_id, membership_id),
    FOREIGN KEY (task_id, workspace_id) REFERENCES tasks (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (membership_id, workspace_id) REFERENCES memberships (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_task_assignees_membership_id
    ON task_assignees (membership_id)
    WHERE removed_at IS NULL;
CREATE INDEX idx_task_assignees_workspace_id_server_seq ON task_assignees (workspace_id, server_seq);

CREATE TABLE task_comments (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    task_id      TEXT NOT NULL,
    author_id    TEXT NOT NULL,
    body         TEXT NOT NULL CHECK (length(body) > 0),
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    UNIQUE (id, workspace_id),
    FOREIGN KEY (task_id, workspace_id) REFERENCES tasks (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (author_id, workspace_id) REFERENCES memberships (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_task_comments_task_id
    ON task_comments (task_id, created_at)
    WHERE deleted_at IS NULL;
CREATE INDEX idx_task_comments_workspace_id_server_seq ON task_comments (workspace_id, server_seq);

CREATE TABLE labels (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    project_id   TEXT NOT NULL,
    name         TEXT NOT NULL,
    color        TEXT NOT NULL,
    position     TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    UNIQUE (id, workspace_id),
    UNIQUE (id, project_id),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE UNIQUE INDEX idx_labels_project_id_name ON labels (project_id, name) WHERE deleted_at IS NULL;
CREATE INDEX idx_labels_workspace_id_server_seq ON labels (workspace_id, server_seq);

CREATE TABLE task_labels (
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    project_id   TEXT NOT NULL,
    task_id      TEXT NOT NULL,
    label_id     TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    removed_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (task_id, label_id),
    FOREIGN KEY (task_id, project_id) REFERENCES tasks (id, project_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (label_id, project_id) REFERENCES labels (id, project_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_task_labels_label_id ON task_labels (label_id) WHERE removed_at IS NULL;
CREATE INDEX idx_task_labels_workspace_id_server_seq ON task_labels (workspace_id, server_seq);

-- details is a JSON object of strings.
CREATE TABLE task_events (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    task_id      TEXT NOT NULL,
    actor_id     TEXT NOT NULL,
    action       TEXT NOT NULL CHECK (action IN (
        'created', 'renamed', 'described', 'status_changed', 'priority_changed',
        'due_changed', 'start_changed', 'labels_changed', 'done', 'reopened',
        'relation_added', 'relation_removed')),
    details      TEXT NOT NULL DEFAULT '{}',
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    server_seq   BIGINT NOT NULL DEFAULT 0,
    FOREIGN KEY (task_id, workspace_id) REFERENCES tasks (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (actor_id, workspace_id) REFERENCES memberships (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_task_events_task_id_id ON task_events (task_id, id);
CREATE INDEX idx_task_events_workspace_id_server_seq ON task_events (workspace_id, server_seq);

CREATE TABLE task_relations (
    workspace_id    TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    project_id      TEXT NOT NULL,
    task_id         TEXT NOT NULL,
    related_task_id TEXT NOT NULL,
    kind            TEXT NOT NULL CHECK (kind IN ('blocks', 'relates', 'duplicates')),
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    removed_at      TEXT,
    server_seq      BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (task_id, related_task_id),
    CHECK (task_id <> related_task_id),
    FOREIGN KEY (task_id, workspace_id) REFERENCES tasks (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (related_task_id, workspace_id) REFERENCES tasks (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_task_relations_related_task_id ON task_relations (related_task_id) WHERE removed_at IS NULL;
CREATE INDEX idx_task_relations_workspace_id_server_seq ON task_relations (workspace_id, server_seq);

-- Not synchronized, not workspace-scoped: no server_seq.
CREATE TABLE user_settings (
    user_id    TEXT NOT NULL REFERENCES users (id) DEFERRABLE INITIALLY DEFERRED,
    key        TEXT NOT NULL CHECK (length(key) > 0),
    value      TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    PRIMARY KEY (user_id, key)
);

-- Server-only tables.
CREATE TABLE accounts (
    user_id       TEXT NOT NULL PRIMARY KEY REFERENCES users (id) DEFERRABLE INITIALLY DEFERRED,
    email         TEXT NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash TEXT NOT NULL,
    created_at    TEXT NOT NULL
);

CREATE TABLE device_tokens (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    user_id      TEXT NOT NULL REFERENCES users (id) DEFERRABLE INITIALLY DEFERRED,
    token_hash   TEXT NOT NULL UNIQUE,
    device_name  TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    last_used_at TEXT,
    revoked_at   TEXT
);
CREATE INDEX idx_device_tokens_user_id ON device_tokens (user_id);

CREATE TABLE password_resets (
    token_hash TEXT NOT NULL PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) DEFERRABLE INITIALLY DEFERRED,
    expires_at TEXT NOT NULL,
    used_at    TEXT
);

CREATE TABLE invitations (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    invited_by   TEXT NOT NULL,
    email        TEXT NOT NULL CHECK (email = lower(email)),
    role_id      TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    expires_at   TEXT NOT NULL,
    accepted_at  TEXT,
    revoked_at   TEXT,
    created_at   TEXT NOT NULL,
    FOREIGN KEY (invited_by, workspace_id) REFERENCES memberships (id, workspace_id) DEFERRABLE INITIALLY DEFERRED,
    FOREIGN KEY (role_id, workspace_id) REFERENCES roles (id, workspace_id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX idx_invitations_workspace_id ON invitations (workspace_id);
CREATE INDEX idx_invitations_lower_email ON invitations (lower(email));

CREATE TABLE workspace_sync (
    workspace_id      TEXT NOT NULL PRIMARY KEY REFERENCES workspaces (id) DEFERRABLE INITIALLY DEFERRED,
    last_seq          BIGINT NOT NULL DEFAULT 0,
    access_epoch      BIGINT NOT NULL DEFAULT 0,
    purged_before_seq BIGINT NOT NULL DEFAULT 0
);

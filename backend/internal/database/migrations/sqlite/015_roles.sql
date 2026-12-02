-- Roles: named permission sets per workspace. Memberships point to a role.
CREATE TABLE roles (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id),
    name         TEXT NOT NULL,
    system_key   TEXT CHECK (system_key IS NULL OR system_key IN ('owner', 'admin', 'member', 'viewer')),
    permissions  TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    deleted_at   TEXT,
    UNIQUE (id, workspace_id)
) STRICT;

CREATE UNIQUE INDEX idx_roles_workspace_id_name ON roles (workspace_id, name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX idx_roles_workspace_id_system_key ON roles (workspace_id, system_key) WHERE system_key IS NOT NULL;

-- Seed the four system roles for every existing workspace. SQLite has no
-- UUIDv7: seeded ids are random 36-char hex ids, not v7.
INSERT INTO roles (id, workspace_id, name, system_key, permissions, created_at, updated_at)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-' || hex(randomblob(2)) || '-' || hex(randomblob(2)) || '-' || hex(randomblob(6))),
       w.id, s.name, s.key, s.permissions, w.created_at, w.created_at
  FROM workspaces w
  CROSS JOIN (
    SELECT 'Owner' AS name, 'owner' AS key,
           '["access.bypass","comment.create","label.manage","member.invite","member.manage","plan.delete","plan.manage","project.delete","project.manage","role.manage","task.create","task.delete","task.edit","team.manage","workspace.manage"]' AS permissions
    UNION ALL SELECT 'Admin', 'admin',
           '["access.bypass","comment.create","label.manage","member.invite","member.manage","plan.delete","plan.manage","project.delete","project.manage","role.manage","task.create","task.delete","task.edit","team.manage"]'
    UNION ALL SELECT 'Member', 'member',
           '["comment.create","label.manage","plan.manage","project.manage","task.create","task.delete","task.edit"]'
    UNION ALL SELECT 'Viewer', 'viewer', '[]'
  ) s;

-- Rebuild memberships with role_id. Foreign keys are off while migrations
-- run (see migrate.go), so tables referencing memberships keep their text
-- references and resolve to the new table once it takes the old name.
CREATE TABLE memberships_new (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id),
    user_id      TEXT NOT NULL REFERENCES users (id),
    role_id      TEXT NOT NULL,
    joined_at    TEXT NOT NULL,
    left_at      TEXT,
    updated_at   TEXT NOT NULL,
    UNIQUE (workspace_id, user_id),
    UNIQUE (id, workspace_id),
    FOREIGN KEY (role_id, workspace_id) REFERENCES roles (id, workspace_id)
) STRICT;

INSERT INTO memberships_new (id, workspace_id, user_id, role_id, joined_at, left_at, updated_at)
SELECT m.id, m.workspace_id, m.user_id, r.id, m.joined_at, m.left_at, m.updated_at
  FROM memberships m
  JOIN roles r ON r.workspace_id = m.workspace_id AND r.system_key = m.role;

DROP TABLE memberships;
ALTER TABLE memberships_new RENAME TO memberships;
CREATE INDEX idx_memberships_user_id ON memberships (user_id);
CREATE INDEX idx_memberships_role_id ON memberships (role_id);

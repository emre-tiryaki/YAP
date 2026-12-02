-- Access lists: a restricted project or plan is visible only to listed roles
-- and teams (plus members holding access.bypass).
ALTER TABLE projects ADD COLUMN restricted INTEGER NOT NULL DEFAULT 0 CHECK (restricted IN (0, 1));
ALTER TABLE plans ADD COLUMN restricted INTEGER NOT NULL DEFAULT 0 CHECK (restricted IN (0, 1));

CREATE TABLE project_access (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id),
    project_id   TEXT NOT NULL,
    role_id      TEXT,
    team_id      TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    removed_at   TEXT,
    CHECK ((role_id IS NULL) <> (team_id IS NULL)),
    FOREIGN KEY (project_id, workspace_id) REFERENCES projects (id, workspace_id),
    FOREIGN KEY (role_id, workspace_id) REFERENCES roles (id, workspace_id),
    FOREIGN KEY (team_id, workspace_id) REFERENCES teams (id, workspace_id)
) STRICT;
-- One row per project and role / team; re-adding clears removed_at.
CREATE UNIQUE INDEX idx_project_access_project_id_role_id ON project_access (project_id, role_id) WHERE role_id IS NOT NULL;
CREATE UNIQUE INDEX idx_project_access_project_id_team_id ON project_access (project_id, team_id) WHERE team_id IS NOT NULL;
CREATE INDEX idx_project_access_role_id ON project_access (role_id) WHERE removed_at IS NULL;
CREATE INDEX idx_project_access_team_id ON project_access (team_id) WHERE removed_at IS NULL;

CREATE TABLE plan_access (
    id           TEXT NOT NULL PRIMARY KEY CHECK (length(id) = 36),
    workspace_id TEXT NOT NULL REFERENCES workspaces (id),
    plan_id      TEXT NOT NULL,
    role_id      TEXT,
    team_id      TEXT,
    created_at   TEXT NOT NULL,
    updated_at   TEXT NOT NULL,
    removed_at   TEXT,
    CHECK ((role_id IS NULL) <> (team_id IS NULL)),
    FOREIGN KEY (plan_id, workspace_id) REFERENCES plans (id, workspace_id),
    FOREIGN KEY (role_id, workspace_id) REFERENCES roles (id, workspace_id),
    FOREIGN KEY (team_id, workspace_id) REFERENCES teams (id, workspace_id)
) STRICT;
CREATE UNIQUE INDEX idx_plan_access_plan_id_role_id ON plan_access (plan_id, role_id) WHERE role_id IS NOT NULL;
CREATE UNIQUE INDEX idx_plan_access_plan_id_team_id ON plan_access (plan_id, team_id) WHERE team_id IS NOT NULL;
CREATE INDEX idx_plan_access_role_id ON plan_access (role_id) WHERE removed_at IS NULL;
CREATE INDEX idx_plan_access_team_id ON plan_access (team_id) WHERE removed_at IS NULL;

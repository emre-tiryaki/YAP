-- Sync signals (docs/server.md section 6). The change signal and the access
-- epoch live in triggers so no repository can forget them.

-- Same as 002, plus: right after a NEW seq is allocated, tell listeners that
-- the workspace committed it. NOTIFY is delivered on commit only and merged
-- per transaction, so it reads "workspace X committed seq Y".
CREATE OR REPLACE FUNCTION stamp_server_seq() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    ws   TEXT;
    name TEXT;
    seq  TEXT;
BEGIN
    IF TG_TABLE_NAME = 'workspaces' THEN
        ws := NEW.id;
    ELSE
        ws := NEW.workspace_id;
    END IF;
    name := 'yap.seq_' || replace(ws, '-', '_');
    seq := current_setting(name, true);
    IF seq IS NULL OR seq = '' THEN
        UPDATE workspace_sync SET last_seq = last_seq + 1 WHERE workspace_id = ws RETURNING last_seq INTO seq;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'workspace % has no workspace_sync row', ws;
        END IF;
        PERFORM set_config(name, seq, true);
        PERFORM pg_notify('yap_changes', ws || ':' || seq);
    END IF;
    NEW.server_seq := seq::BIGINT;
    RETURN NEW;
END;
$$;

-- A change that can alter what a member may see bumps the access epoch; the
-- local backend then drops its cache and pulls again from zero.
CREATE FUNCTION bump_access_epoch() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE workspace_sync SET access_epoch = access_epoch + 1 WHERE workspace_id = NEW.workspace_id;
    RETURN NULL;
END;
$$;

CREATE TRIGGER project_access_epoch AFTER INSERT OR UPDATE ON project_access
    FOR EACH ROW EXECUTE FUNCTION bump_access_epoch();
CREATE TRIGGER plan_access_epoch AFTER INSERT OR UPDATE ON plan_access
    FOR EACH ROW EXECUTE FUNCTION bump_access_epoch();
CREATE TRIGGER team_members_epoch AFTER INSERT OR UPDATE ON team_members
    FOR EACH ROW EXECUTE FUNCTION bump_access_epoch();

-- New roles, memberships, projects and plans arrive through the normal pull,
-- so only updates that change visibility bump.
CREATE TRIGGER roles_epoch AFTER UPDATE ON roles
    FOR EACH ROW WHEN (OLD.permissions IS DISTINCT FROM NEW.permissions OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at)
    EXECUTE FUNCTION bump_access_epoch();
CREATE TRIGGER memberships_epoch AFTER UPDATE ON memberships
    FOR EACH ROW WHEN (OLD.role_id IS DISTINCT FROM NEW.role_id OR OLD.left_at IS DISTINCT FROM NEW.left_at)
    EXECUTE FUNCTION bump_access_epoch();
CREATE TRIGGER projects_epoch AFTER UPDATE ON projects
    FOR EACH ROW WHEN (OLD.restricted IS DISTINCT FROM NEW.restricted)
    EXECUTE FUNCTION bump_access_epoch();
CREATE TRIGGER plans_epoch AFTER UPDATE ON plans
    FOR EACH ROW WHEN (OLD.restricted IS DISTINCT FROM NEW.restricted)
    EXECUTE FUNCTION bump_access_epoch();
CREATE TRIGGER tasks_epoch AFTER UPDATE ON tasks
    FOR EACH ROW WHEN (OLD.plan_id IS DISTINCT FROM NEW.plan_id)
    EXECUTE FUNCTION bump_access_epoch();

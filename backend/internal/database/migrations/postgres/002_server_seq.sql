-- Stamps server_seq in one place. The first write of a transaction to a
-- workspace bumps workspace_sync.last_seq; the row lock is held until commit,
-- so seq order equals commit order (docs/server.md section 5). Later writes of
-- the same transaction reuse the value, kept in a transaction-local setting.
CREATE FUNCTION stamp_server_seq() RETURNS trigger LANGUAGE plpgsql AS $$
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
    END IF;
    NEW.server_seq := seq::BIGINT;
    RETURN NEW;
END;
$$;

DO $$
DECLARE
    t TEXT;
BEGIN
    FOR t IN
        SELECT table_name FROM information_schema.columns
         WHERE table_schema = current_schema() AND column_name = 'server_seq'
    LOOP
        EXECUTE format('CREATE TRIGGER %I BEFORE INSERT OR UPDATE ON %I FOR EACH ROW EXECUTE FUNCTION stamp_server_seq()',
                       t || '_server_seq', t);
    END LOOP;
END;
$$;

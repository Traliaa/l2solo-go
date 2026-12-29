-- +goose Up
SET LOCAL lock_timeout = '3s';
-- Append-only history. The latest decision for this character and owner
-- is authoritative. Deleted characters leave an audit trail.
CREATE TABLE interlude_gm_events (
 event_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 character_id integer NOT NULL,
 owner_name text NOT NULL,
 character_name text NOT NULL,
 revision integer NOT NULL CHECK (revision > 0),
 enabled boolean NOT NULL,
 actor text NOT NULL CHECK (actor <> ''),
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(character_id,owner_name,revision)
);
-- +goose Down
-- Never silently discard grants or their audit trail during rollback.
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE interlude_gm_events IN ACCESS EXCLUSIVE MODE;
 IF EXISTS (SELECT FROM interlude_gm_events) THEN
  RAISE EXCEPTION 'archive GM decisions before dropping the audit table';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE interlude_gm_events;

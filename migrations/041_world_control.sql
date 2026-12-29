-- +goose Up
SET LOCAL lock_timeout='3s';
ALTER TABLE game_servers
 ADD COLUMN wanted boolean NOT NULL DEFAULT false,
 ADD COLUMN command_revision bigint NOT NULL DEFAULT 0,
 ADD COLUMN runtime_state text NOT NULL DEFAULT 'offline'
   CHECK (runtime_state IN ('offline','starting','online','stopping','failed')),
 ADD COLUMN reported_at timestamptz,
 ADD CONSTRAINT supported_start CHECK (NOT wanted OR (chronicle='interlude' AND id BETWEEN 1 AND 255));
ALTER TABLE directory_events DROP CONSTRAINT directory_events_action_check;
ALTER TABLE directory_events ADD CONSTRAINT directory_events_action_check
 CHECK (action IN ('create','block','unblock','server','start','stop'));
-- +goose StatementBegin
DO $$
BEGIN
 IF to_regrole('soloapp') IS NOT NULL THEN
  GRANT UPDATE(wanted,command_revision) ON public.game_servers TO soloapp;
 END IF;
 IF to_regrole('sologin') IS NOT NULL THEN
  GRANT UPDATE(wanted,command_revision,runtime_state,reported_at) ON public.game_servers TO sologin;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT FROM game_servers WHERE wanted OR
    (runtime_state IN ('online','starting','stopping') AND reported_at > now()-interval '15 seconds')) THEN
  RAISE EXCEPTION 'stop all managed servers before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
-- Preserve historical start and stop events.
ALTER TABLE game_servers DROP COLUMN wanted, DROP COLUMN command_revision,
 DROP COLUMN runtime_state, DROP COLUMN reported_at;

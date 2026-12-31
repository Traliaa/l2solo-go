-- +goose Up
SET LOCAL lock_timeout='3s';
-- Administrative state survives a world wipe. No game data or login secrets.
CREATE TABLE public.world_session_control (
 server_id integer PRIMARY KEY REFERENCES public.game_servers(id),
 paused boolean NOT NULL DEFAULT false,
 request text NOT NULL DEFAULT '',
 action text NOT NULL DEFAULT '' CHECK(action IN ('','logout','resume')),
 status text NOT NULL DEFAULT 'idle' CHECK(status IN ('idle','queued','saving','done','failed','blocked','unavailable')),
 revision bigint NOT NULL DEFAULT 0,
 requested_at timestamptz NOT NULL DEFAULT now(),
 disconnected integer NOT NULL DEFAULT 0
);
REVOKE ALL ON public.world_session_control FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE r text;
BEGIN
 FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('soloapp','l2solo_web') LOOP
  EXECUTE format('REVOKE ALL ON public.world_session_control FROM %I',r);
  EXECUTE format('GRANT SELECT, INSERT(server_id,action,request,status,revision), UPDATE(action,request,status,revision,requested_at,disconnected) ON public.world_session_control TO %I',r);
 END LOOP;
 FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
  EXECUTE format('REVOKE ALL ON public.world_session_control FROM %I',r);
  EXECUTE format('GRANT SELECT, UPDATE(paused,status,disconnected) ON public.world_session_control TO %I',r);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.expire_world_tickets() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
 DELETE FROM public.player_sessions WHERE server_id=NEW.server_id;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.expire_world_tickets() FROM PUBLIC;
CREATE TRIGGER expire_world_tickets AFTER UPDATE OF status ON public.world_session_control
 FOR EACH ROW WHEN (OLD.status='queued' AND NEW.status='saving' AND NEW.action='logout')
 EXECUTE FUNCTION public.expire_world_tickets();

-- Runs before 081's wipe_resume_bots (alphabetical trigger order).
-- Hold the profile through initialization. A disabled or missing profile
-- cannot silently unpause empty service slots, even after a valid preview.
-- +goose StatementBegin
CREATE FUNCTION public.guard_world_resume() RETURNS trigger
 LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF NOT OLD.paused OR OLD.action<>'resume' OR OLD.request<>NEW.request
    OR OLD.revision<>NEW.revision OR NEW.paused THEN
  RAISE EXCEPTION 'Invalid resume transition';
 END IF;
 PERFORM 1 FROM public.bot_profile WHERE server_id=NEW.server_id
  AND settings->>'BotPopulation.enabled'='true' FOR SHARE NOWAIT;
 IF NOT FOUND THEN
  NEW.status:='blocked';
  NEW.paused:=true;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.guard_world_resume() FROM PUBLIC;
CREATE TRIGGER guard_world_resume BEFORE UPDATE OF status ON public.world_session_control
 FOR EACH ROW WHEN (OLD.status='queued' AND NEW.status='saving' AND NEW.action='resume')
 EXECUTE FUNCTION public.guard_world_resume();

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT FROM public.world_session_control WHERE paused OR status IN ('queued','saving')) THEN
  RAISE EXCEPTION 'resolve active world controls before rollback';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE public.world_session_control;
DROP FUNCTION public.guard_world_resume();
DROP FUNCTION public.expire_world_tickets();

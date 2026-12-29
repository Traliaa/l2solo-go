-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE TABLE public.interlude_shortcuts (
 character_id integer NOT NULL REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
 class_slot integer NOT NULL CHECK(class_slot BETWEEN 0 AND 3),
 position_id integer NOT NULL CHECK(position_id BETWEEN 0 AND 131),
 kind integer NOT NULL CHECK(kind BETWEEN 1 AND 3),
 target_id integer NOT NULL CHECK(target_id>0 OR (kind=3 AND target_id=0)),
 PRIMARY KEY(character_id,class_slot,position_id)
);
-- Future worlds clone public.interlude_* in create_world (040).
-- +goose StatementBegin
DO $$
DECLARE ns text; role_name text;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  IF ns<>'public' THEN
   EXECUTE format('CREATE TABLE %I.interlude_shortcuts (LIKE public.interlude_shortcuts INCLUDING ALL, FOREIGN KEY(character_id) REFERENCES %I.interlude_characters(object_id) ON DELETE CASCADE)',ns,ns);
  END IF;
  FOR role_name IN SELECT rolname FROM pg_roles WHERE rolname IN ('sologin','l2solo_game') LOOP
   EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON %I.interlude_shortcuts TO %I',ns,role_name);
  END LOOP;
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
-- +goose StatementBegin
DO $$
DECLARE ns text; used boolean;
BEGIN
 FOR ns IN SELECT 'public' UNION ALL SELECT 'world_'||id FROM public.game_servers WHERE chronicle='interlude' AND id<>1 LOOP
  EXECUTE format('LOCK TABLE %I.interlude_shortcuts IN ACCESS EXCLUSIVE MODE',ns);
  EXECUTE format('SELECT EXISTS(SELECT FROM %I.interlude_shortcuts)',ns) INTO used;
  IF used THEN RAISE EXCEPTION 'Archive and clear saved shortcuts before downgrade'; END IF;
  EXECUTE format('DROP TABLE %I.interlude_shortcuts',ns);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Up
CREATE TABLE interlude_profession_pets (
 control_id integer PRIMARY KEY REFERENCES interlude_items(object_id) ON DELETE CASCADE,
 owner_name text NOT NULL,
 character_id integer NOT NULL REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 item_id integer NOT NULL,
 xp integer NOT NULL CHECK (xp>=0),
 before_xp integer NOT NULL CHECK (before_xp=0 OR before_xp>=xp),
 hp integer NOT NULL CHECK (hp>=0),
 mp integer NOT NULL CHECK (mp>=0),
 fed integer NOT NULL CHECK (fed>=0),
 active boolean NOT NULL,
 until_ms bigint NOT NULL,
 x integer NOT NULL, y integer NOT NULL, z integer NOT NULL,
 CHECK ((hp=0 AND active AND until_ms>0) OR (hp>0 AND until_ms=0 AND before_xp=0))
);
CREATE UNIQUE INDEX profession_active_pet ON interlude_profession_pets(character_id) WHERE active;
CREATE INDEX profession_pet_owner ON interlude_profession_pets(character_id);
CREATE INDEX profession_pet_decay ON interlude_profession_pets(until_ms) WHERE active AND hp=0;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM interlude_profession_pets) THEN RAISE EXCEPTION 'Archive pet state before downgrade'; END IF;
END $$;
-- +goose StatementEnd
DROP TABLE interlude_profession_pets;

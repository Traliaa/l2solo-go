-- +goose Up
CREATE TABLE interlude_clans (
 leader integer PRIMARY KEY REFERENCES interlude_characters(object_id),
 name text NOT NULL CHECK(name ~ '^[A-Za-z0-9]{2,16}$'),
 rank integer NOT NULL DEFAULT 0 CHECK(rank BETWEEN 0 AND 8)
);
CREATE UNIQUE INDEX interlude_clan_name ON interlude_clans(lower(name));
CREATE TABLE interlude_members (
 member integer PRIMARY KEY REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 clan integer NOT NULL REFERENCES interlude_clans(leader)
);
CREATE INDEX interlude_members_by_clan ON interlude_members(clan);
CREATE TABLE interlude_castles (
 castle integer PRIMARY KEY CHECK(castle BETWEEN 1 AND 9),
 lord integer REFERENCES interlude_clans(leader),
 start_at timestamptz NOT NULL,
 dusk boolean NOT NULL DEFAULT false
);
CREATE TABLE interlude_attackers (
 castle integer NOT NULL REFERENCES interlude_castles(castle),
 start_at timestamptz NOT NULL,
 clan integer NOT NULL REFERENCES interlude_clans(leader),
 PRIMARY KEY(castle,start_at,clan)
);
-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM interlude_clans) OR EXISTS(SELECT FROM interlude_castles) THEN
 RAISE EXCEPTION 'Archive clan and siege state before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
DROP TABLE interlude_attackers,interlude_castles,interlude_members,interlude_clans;

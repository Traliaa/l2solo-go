-- +goose Up
CREATE TABLE interlude_cabal (
 character_id integer PRIMARY KEY REFERENCES interlude_characters(object_id) ON DELETE CASCADE,
 side text NOT NULL CHECK(side IN ('dawn','dusk'))
);
-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM interlude_cabal) THEN RAISE EXCEPTION 'Archive cabal membership before downgrade'; END IF;
END $$;
-- +goose StatementEnd
DROP TABLE interlude_cabal;

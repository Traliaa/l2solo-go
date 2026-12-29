-- +goose Up
ALTER TABLE interlude_clans ADD COLUMN alliance integer NOT NULL DEFAULT 0 CHECK(alliance>=0);
ALTER TABLE interlude_castles ADD COLUMN phase integer NOT NULL DEFAULT 0 CHECK(phase>=0);
ALTER TABLE interlude_attackers ADD COLUMN defending boolean NOT NULL DEFAULT false;
ALTER TABLE interlude_attackers ADD COLUMN waiting boolean NOT NULL DEFAULT false;
-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM interlude_castles WHERE phase<>0) OR EXISTS(SELECT FROM interlude_clans WHERE alliance<>0) OR EXISTS(SELECT FROM interlude_attackers WHERE defending OR waiting) THEN
 RAISE EXCEPTION 'Archive siege sides before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE interlude_attackers DROP COLUMN defending, DROP COLUMN waiting;
ALTER TABLE interlude_castles DROP COLUMN phase;
ALTER TABLE interlude_clans DROP COLUMN alliance;

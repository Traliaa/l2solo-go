-- +goose Up
ALTER TABLE interlude_castles
 ADD COLUMN seal_validation boolean NOT NULL DEFAULT false,
 ADD COLUMN dawn boolean NOT NULL DEFAULT false,
 ADD COLUMN fortifications jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(fortifications)='object'),
 ADD COLUMN mercenaries jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(mercenaries)='array' AND jsonb_array_length(mercenaries)<=100),
 ADD CONSTRAINT gludio_seal CHECK (NOT (dawn AND dusk));
-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM interlude_castles WHERE dawn OR seal_validation OR fortifications<>'{}' OR mercenaries<>'[]') THEN
 RAISE EXCEPTION 'Archive castle defences before downgrade';
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE interlude_castles DROP CONSTRAINT gludio_seal, DROP COLUMN dawn, DROP COLUMN seal_validation, DROP COLUMN fortifications, DROP COLUMN mercenaries;

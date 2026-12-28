-- +goose Up
-- One shared contest. Row locking serializes standings, rollover and payment.
CREATE TABLE interlude_fishing_championship (
 singleton boolean PRIMARY KEY CHECK (singleton),
 standings jsonb NOT NULL CHECK (jsonb_typeof(standings) = 'object')
);
INSERT INTO interlude_fishing_championship VALUES (true, '{}');

-- +goose Down
-- Archive standings with the inventory backup before dropping unclaimed prizes.
DROP TABLE interlude_fishing_championship;

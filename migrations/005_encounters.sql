-- +goose Up
ALTER TABLE avatars
 ADD COLUMN hp integer NOT NULL DEFAULT 4 CHECK (hp BETWEEN 1 AND 4),
 ADD COLUMN xp bigint NOT NULL DEFAULT 0 CHECK (xp >= 0),
 ADD COLUMN shards bigint NOT NULL DEFAULT 0 CHECK (shards >= 0);

CREATE TABLE creatures (
    name text PRIMARY KEY,
    x integer NOT NULL CHECK (x BETWEEN -64 AND 64),
    y integer NOT NULL CHECK (y BETWEEN -64 AND 64),
    hp integer NOT NULL DEFAULT 3 CHECK (hp BETWEEN 1 AND 3),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    available_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (x,y)
);
INSERT INTO creatures(name,x,y) VALUES
 ('flint',1,0), ('mire',-4,2), ('bramble',12,-3);

-- +goose Down
DROP TABLE creatures;
ALTER TABLE avatars DROP COLUMN hp, DROP COLUMN xp, DROP COLUMN shards;

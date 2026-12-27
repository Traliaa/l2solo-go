-- Opt-in sandbox only. Not part of the game migration chain.
CREATE SCHEMA IF NOT EXISTS siege_preview;
CREATE TABLE IF NOT EXISTS siege_preview.battles (
 castle bigint NOT NULL CHECK (castle > 0),
 starts bigint NOT NULL,
 version bigint NOT NULL DEFAULT 0,
 owner_id bigint NOT NULL CHECK (owner_id >= 0),
 finished boolean NOT NULL DEFAULT false,
 state jsonb NOT NULL,
 PRIMARY KEY (castle, starts)
);
CREATE TABLE IF NOT EXISTS siege_preview.results (
 castle bigint NOT NULL,
 starts bigint NOT NULL,
 version bigint NOT NULL,
 at_ms bigint NOT NULL,
 former bigint NOT NULL,
 winner bigint NOT NULL,
 finished boolean NOT NULL,
 PRIMARY KEY (castle, starts, version),
 FOREIGN KEY (castle, starts) REFERENCES siege_preview.battles
);

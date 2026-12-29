-- +goose Up
SET LOCAL lock_timeout='3s';
CREATE SCHEMA hf5_catalog;
REVOKE ALL ON SCHEMA hf5_catalog FROM PUBLIC;

CREATE TABLE hf5_catalog.sources (
    path text PRIMARY KEY,
    revision text NOT NULL CHECK (revision ~ '^[0-9a-f]{40}$'),
    sha256 text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    content bytea NOT NULL
);
CREATE TABLE hf5_catalog.entries (
    kind text NOT NULL,
    code integer NOT NULL CHECK (code >= 0),
    name text NOT NULL,
    subtype text NOT NULL,
    source text NOT NULL REFERENCES hf5_catalog.sources(path),
    properties jsonb NOT NULL CHECK (jsonb_typeof(properties)='object'),
    definition text NOT NULL,
    PRIMARY KEY (kind,code)
);
-- +goose StatementBegin
DO $$
BEGIN
 IF to_regrole('l2solo_web') IS NOT NULL THEN
   GRANT USAGE ON SCHEMA hf5_catalog TO l2solo_web;
   GRANT SELECT ON hf5_catalog.entries TO l2solo_web;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
DROP TABLE hf5_catalog.entries;
DROP TABLE hf5_catalog.sources;
DROP SCHEMA hf5_catalog;

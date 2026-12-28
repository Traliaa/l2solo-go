-- Optional, only after backing up the old schema and retiring old binaries.
-- Never run during application startup. Refuse external dependencies.
BEGIN;
SET LOCAL lock_timeout='4s';
SELECT pg_advisory_xact_lock(10681772);
DROP VIEW IF EXISTS world_observer.definition_hashes RESTRICT;
DROP TABLE IF EXISTS world_observer.catalog RESTRICT;
DROP TABLE IF EXISTS world_observer.source RESTRICT;
COMMIT;

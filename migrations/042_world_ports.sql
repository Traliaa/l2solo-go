-- +goose Up
SET LOCAL lock_timeout='3s';
-- All workers bind on one host. Stopped worlds retain their port.
ALTER TABLE game_servers
 ADD CONSTRAINT world_port_range CHECK (
   (chronicle='interlude' AND port BETWEEN 7777 AND 7781) OR
   (chronicle='hf5' AND port BETWEEN 7782 AND 7786)
 ),
 ADD CONSTRAINT world_port_unique UNIQUE (port);

-- +goose Down
SET LOCAL lock_timeout='3s';
ALTER TABLE game_servers DROP CONSTRAINT world_port_unique, DROP CONSTRAINT world_port_range;

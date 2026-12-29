-- +goose Up
CREATE TABLE interlude_profession_pet_items (
 object_id integer PRIMARY KEY DEFAULT nextval('interlude_items_object_id_seq'),
 control_id integer NOT NULL REFERENCES interlude_profession_pets(control_id) ON DELETE CASCADE,
 item_id integer NOT NULL CHECK (item_id>0),
 quantity integer NOT NULL CHECK (quantity>0),
 slot integer NOT NULL DEFAULT -1 CHECK(slot IN (-1,7,10))
);
CREATE INDEX profession_pet_bag ON interlude_profession_pet_items(control_id,object_id);
CREATE UNIQUE INDEX profession_pet_slot ON interlude_profession_pet_items(control_id,slot) WHERE slot>=0;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS(SELECT FROM interlude_profession_pet_items) THEN RAISE EXCEPTION 'Archive pet gear before downgrade'; END IF;
END $$;
-- +goose StatementEnd
DROP TABLE interlude_profession_pet_items;

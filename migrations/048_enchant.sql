-- +goose Up
SET LOCAL lock_timeout = '3s';
ALTER TABLE interlude_items ADD COLUMN enchant_level integer NOT NULL DEFAULT 0
 CHECK (enchant_level BETWEEN 0 AND 16 AND (enchant_level=0 OR quantity=1));

-- +goose Down
SET LOCAL lock_timeout = '3s';
LOCK TABLE interlude_items IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
 IF EXISTS (SELECT FROM interlude_items WHERE enchant_level<>0) THEN
  RAISE EXCEPTION 'Cannot remove stored enchantments';
 END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE interlude_items DROP COLUMN enchant_level;

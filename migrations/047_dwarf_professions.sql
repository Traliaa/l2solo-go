-- +goose Up
SET LOCAL lock_timeout = '3s';
-- Preserve other promotions already enabled by the profession branch.
-- +goose StatementBegin
DO $$
DECLARE original text;
BEGIN
 LOCK TABLE interlude_characters IN ACCESS EXCLUSIVE MODE;
 SELECT pg_get_expr(conbin,conrelid) INTO STRICT original FROM pg_constraint
 WHERE conrelid='interlude_characters'::regclass AND conname='interlude_characters_class_id_check';
 EXECUTE format('ALTER TABLE interlude_characters DROP CONSTRAINT interlude_characters_class_id_check,
 ADD CONSTRAINT interlude_characters_class_id_check CHECK ((%s) OR class_id IN (55,117,118))',original);
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout = '3s';
-- Refuse rollback if any advanced dwarf in these classes exists.
-- +goose StatementBegin
DO $$
DECLARE original text;
BEGIN
 LOCK TABLE interlude_characters IN ACCESS EXCLUSIVE MODE;
 SELECT pg_get_expr(conbin,conrelid) INTO STRICT original FROM pg_constraint
 WHERE conrelid='interlude_characters'::regclass AND conname='interlude_characters_class_id_check';
 EXECUTE format('ALTER TABLE interlude_characters DROP CONSTRAINT interlude_characters_class_id_check,
 ADD CONSTRAINT interlude_characters_class_id_check CHECK ((%s) AND class_id NOT IN (55,117,118))',original);
END $$;
-- +goose StatementEnd

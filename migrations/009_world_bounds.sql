-- +goose Up
-- World.TILE_X_MIN..MAX = 16..26, TILE_Y_MIN..MAX = 10..25.
ALTER TABLE interlude_characters
    DROP CONSTRAINT interlude_characters_pos_x_check,
    DROP CONSTRAINT interlude_characters_pos_y_check,
    ADD CONSTRAINT interlude_characters_pos_x_check CHECK (pos_x BETWEEN -131072 AND 229375),
    ADD CONSTRAINT interlude_characters_pos_y_check CHECK (pos_y BETWEEN -262144 AND 262143);

-- +goose Down
-- Fails without modifying rows if a character has left region 17_25.
ALTER TABLE interlude_characters
    DROP CONSTRAINT interlude_characters_pos_x_check,
    DROP CONSTRAINT interlude_characters_pos_y_check,
    ADD CONSTRAINT interlude_characters_pos_x_check CHECK (pos_x BETWEEN -98304 AND -65537),
    ADD CONSTRAINT interlude_characters_pos_y_check CHECK (pos_y BETWEEN 229376 AND 262143);

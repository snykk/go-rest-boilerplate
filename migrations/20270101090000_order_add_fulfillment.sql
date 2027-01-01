-- +goose Up
ALTER TABLE orders ADD COLUMN tracking text NOT NULL DEFAULT '';
CREATE INDEX orders_state_placed_at_idx ON orders (state, placed_at DESC, id DESC);

-- +goose Down
DROP INDEX orders_state_placed_at_idx;
ALTER TABLE orders DROP COLUMN tracking;

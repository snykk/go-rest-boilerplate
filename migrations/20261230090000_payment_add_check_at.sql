-- +goose Up
ALTER TABLE payments ADD COLUMN check_at timestamptz NOT NULL DEFAULT now();
CREATE INDEX payments_check_at_idx ON payments (check_at) WHERE state = 'processing';

-- +goose Down
ALTER TABLE payments DROP COLUMN check_at;

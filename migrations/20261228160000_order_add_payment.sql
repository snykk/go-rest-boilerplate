-- +goose Up
ALTER TABLE orders ADD COLUMN payment_id text NOT NULL DEFAULT '';

CREATE TABLE order_inbox (
    consumer text,
    event_id uuid,
    seen_at  timestamptz NOT NULL,
    PRIMARY KEY (consumer, event_id)
);

-- +goose Down
DROP TABLE order_inbox;
ALTER TABLE orders DROP COLUMN payment_id;

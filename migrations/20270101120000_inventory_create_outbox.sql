-- +goose Up
CREATE TABLE inventory_outbox (
    id          uuid        PRIMARY KEY,
    type        text        NOT NULL,
    payload     jsonb       NOT NULL,
    traceparent text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL,
    sent_at     timestamptz,
    attempts    int         NOT NULL DEFAULT 0
);
CREATE INDEX inventory_outbox_created_at_idx ON inventory_outbox (created_at) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE inventory_outbox;

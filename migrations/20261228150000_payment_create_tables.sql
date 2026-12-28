-- +goose Up
CREATE TABLE payments (
    id             uuid        PRIMARY KEY,
    order_id       uuid        NOT NULL,
    account_id     uuid        NOT NULL,
    amount         bigint      NOT NULL,
    currency       text        NOT NULL,
    state          text        NOT NULL,
    intent_id      text        NOT NULL,
    confirm_url    text        NOT NULL,
    failure_reason text        NOT NULL,
    created_at     timestamptz NOT NULL
);
-- An order has one payment at a time: only a failed one can be followed by another.
CREATE UNIQUE INDEX payments_order_id_active_key ON payments (order_id) WHERE state <> 'failed';
CREATE UNIQUE INDEX payments_intent_id_key ON payments (intent_id) WHERE intent_id <> '';
CREATE INDEX payments_order_id_created_at_idx ON payments (order_id, created_at DESC, id DESC);

CREATE TABLE payment_webhook_events (
    event_id text        PRIMARY KEY,
    seen_at  timestamptz NOT NULL
);

CREATE TABLE payment_outbox (
    id          uuid        PRIMARY KEY,
    type        text        NOT NULL,
    payload     jsonb       NOT NULL,
    traceparent text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL,
    sent_at     timestamptz,
    attempts    int         NOT NULL DEFAULT 0
);
CREATE INDEX payment_outbox_created_at_idx ON payment_outbox (created_at) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE payment_outbox;
DROP TABLE payment_webhook_events;
DROP TABLE payments;

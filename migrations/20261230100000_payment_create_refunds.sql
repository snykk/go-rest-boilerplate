-- +goose Up
CREATE TABLE payment_refunds (
    id             uuid        PRIMARY KEY,
    payment_id     uuid        NOT NULL UNIQUE REFERENCES payments (id),
    amount         bigint      NOT NULL,
    currency       text        NOT NULL,
    reason         text        NOT NULL,
    state          text        NOT NULL,
    provider_id    text        NOT NULL,
    failure_reason text        NOT NULL,
    created_at     timestamptz NOT NULL
);

-- +goose Down
DROP TABLE payment_refunds;

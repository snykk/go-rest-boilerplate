-- +goose Up
CREATE TABLE vouchers (
    id           uuid        PRIMARY KEY,
    code         text        NOT NULL,
    kind         text        NOT NULL,
    value        bigint      NOT NULL,
    min_subtotal bigint      NOT NULL,
    max_discount bigint      NOT NULL,
    valid_from   timestamptz NOT NULL,
    valid_until  timestamptz NOT NULL,
    quota        integer     NOT NULL,
    per_account  integer     NOT NULL,
    held         integer     NOT NULL CHECK (held >= 0),
    redeemed     integer     NOT NULL CHECK (redeemed >= 0),
    created_at   timestamptz NOT NULL
);
CREATE UNIQUE INDEX vouchers_code_key ON vouchers (code);
CREATE INDEX vouchers_created_at_idx ON vouchers (created_at DESC, id DESC);

CREATE TABLE voucher_holds (
    order_id   uuid        PRIMARY KEY,
    voucher_id uuid        NOT NULL REFERENCES vouchers (id),
    account_id uuid        NOT NULL,
    discount   bigint      NOT NULL,
    state      text        NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX voucher_holds_voucher_id_account_id_idx ON voucher_holds (voucher_id, account_id);
CREATE INDEX voucher_holds_held_expires_at_idx ON voucher_holds (expires_at) WHERE state = 'held';

CREATE TABLE voucher_inbox (
    consumer text,
    event_id uuid,
    seen_at  timestamptz NOT NULL,
    PRIMARY KEY (consumer, event_id)
);

-- +goose Down
DROP TABLE voucher_inbox;
DROP TABLE voucher_holds;
DROP TABLE vouchers;

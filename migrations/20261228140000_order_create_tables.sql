-- +goose Up
CREATE TABLE orders (
    id            uuid        PRIMARY KEY,
    account_id    uuid        NOT NULL,
    state         text        NOT NULL,
    currency      text        NOT NULL,
    subtotal      bigint      NOT NULL,
    voucher_code  text        NOT NULL,
    discount      bigint      NOT NULL,
    total         bigint      NOT NULL,
    recipient     text        NOT NULL,
    phone         text        NOT NULL,
    street        text        NOT NULL,
    city          text        NOT NULL,
    postal_code   text        NOT NULL,
    delivery_note text        NOT NULL,
    placed_at     timestamptz NOT NULL,
    expires_at    timestamptz NOT NULL
);
CREATE INDEX orders_account_id_placed_at_idx ON orders (account_id, placed_at DESC, id DESC);
CREATE INDEX orders_placed_at_idx ON orders (placed_at DESC, id DESC);
CREATE INDEX orders_pending_expires_at_idx ON orders (expires_at) WHERE state = 'pending';

CREATE TABLE order_lines (
    order_id   uuid    NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    position   integer NOT NULL,
    product_id uuid    NOT NULL,
    name       text    NOT NULL,
    quantity   integer NOT NULL,
    unit_price bigint  NOT NULL,
    PRIMARY KEY (order_id, position)
);

CREATE TABLE order_history (
    order_id uuid        NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    position integer     NOT NULL,
    state    text        NOT NULL,
    note     text        NOT NULL,
    at       timestamptz NOT NULL,
    PRIMARY KEY (order_id, position)
);

CREATE TABLE order_outbox (
    id          uuid        PRIMARY KEY,
    type        text        NOT NULL,
    payload     jsonb       NOT NULL,
    traceparent text        NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL,
    sent_at     timestamptz,
    attempts    int         NOT NULL DEFAULT 0
);
CREATE INDEX order_outbox_created_at_idx ON order_outbox (created_at) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE order_outbox;
DROP TABLE order_history;
DROP TABLE order_lines;
DROP TABLE orders;

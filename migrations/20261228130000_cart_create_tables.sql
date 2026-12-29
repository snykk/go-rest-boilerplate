-- +goose Up
CREATE TABLE carts (
    account_id uuid        PRIMARY KEY,
    updated_at timestamptz NOT NULL
);

CREATE TABLE cart_items (
    account_id uuid        NOT NULL REFERENCES carts (account_id) ON DELETE CASCADE,
    product_id uuid        NOT NULL,
    quantity   integer     NOT NULL CHECK (quantity > 0),
    added_at   timestamptz NOT NULL,
    PRIMARY KEY (account_id, product_id)
);

CREATE TABLE cart_inbox (
    consumer text,
    event_id uuid,
    seen_at  timestamptz NOT NULL,
    PRIMARY KEY (consumer, event_id)
);

-- +goose Down
DROP TABLE cart_inbox;
DROP TABLE cart_items;
DROP TABLE carts;

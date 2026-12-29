-- +goose Up
CREATE TABLE stock (
    product_id uuid    PRIMARY KEY,
    on_hand    integer NOT NULL,
    reserved   integer NOT NULL CHECK (reserved >= 0)
);

CREATE TABLE reservations (
    order_id   uuid        PRIMARY KEY,
    state      text        NOT NULL,
    expires_at timestamptz NOT NULL
);
CREATE INDEX reservations_held_expires_at_idx ON reservations (expires_at) WHERE state = 'held';

CREATE TABLE reservation_items (
    order_id   uuid    NOT NULL REFERENCES reservations (order_id),
    product_id uuid    NOT NULL,
    quantity   integer NOT NULL CHECK (quantity > 0),
    PRIMARY KEY (order_id, product_id)
);

CREATE TABLE inventory_inbox (
    consumer text,
    event_id uuid,
    seen_at  timestamptz NOT NULL,
    PRIMARY KEY (consumer, event_id)
);

-- +goose Down
DROP TABLE inventory_inbox;
DROP TABLE reservation_items;
DROP TABLE reservations;
DROP TABLE stock;

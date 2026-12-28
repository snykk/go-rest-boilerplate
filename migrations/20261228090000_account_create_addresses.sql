-- +goose Up
CREATE TABLE addresses (
    id          uuid        PRIMARY KEY,
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    recipient   text        NOT NULL,
    phone       text        NOT NULL,
    street      text        NOT NULL,
    city        text        NOT NULL,
    postal_code text        NOT NULL,
    note        text        NOT NULL,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL
);
CREATE INDEX addresses_user_id_idx ON addresses (user_id, created_at);

-- +goose Down
DROP TABLE addresses;

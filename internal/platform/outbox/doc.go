// Package outbox carries the events a module publishes out of its database without losing one. A module writes
// each event with Append into its own outbox table, in the transaction of the change the event announces, so the
// event is stored if and only if the change commits. A Relay, run as a lifecycle component, then claims the
// waiting rows, hands each to a Publisher, such as a stream, and marks it sent.
//
// Delivery is at least once: a row published before its batch could commit is published again, so consumers
// ignore an event ID they have handled, as package inbox records.
//
// Every module that publishes events creates its outbox table, named <module>_outbox, in a migration of its own
// with this layout, shown for a module named order:
//
//	CREATE TABLE order_outbox (
//	    id          uuid        PRIMARY KEY,
//	    type        text        NOT NULL,
//	    payload     jsonb       NOT NULL,
//	    traceparent text        NOT NULL DEFAULT '',
//	    created_at  timestamptz NOT NULL,
//	    sent_at     timestamptz,
//	    attempts    int         NOT NULL DEFAULT 0
//	);
//	CREATE INDEX order_outbox_created_at_idx ON order_outbox (created_at) WHERE sent_at IS NULL;
//
// A row waits while sent_at is null. created_at is the event's time and orders publishing; attempts counts the
// publishes of the row that failed.
package outbox

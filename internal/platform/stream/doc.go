// Package stream carries events between modules over Redis Streams.
//
// A Publisher adds each event an outbox Relay hands it to a stream as one entry, whose fields are event_id, type,
// payload, at and traceparent, and trims the stream to about Config.MaxLen entries. A group that falls further
// behind than that loses the oldest entries it has not acknowledged, read or not, so MaxLen stays well above any
// backlog.
//
// A Consumer reads a stream through a consumer group. Every group gets every entry, and the consumers of one
// group, in one process or in several replicas, share its entries. A Consumer hands each entry to its Handler as a
// Record and acknowledges it only once the handler succeeds. An entry whose handler fails stays pending, and a
// consumer of the group claims it again once it has been idle for Config.ClaimIdle. An entry that fails on its
// Config.MaxDeliveries-th delivery, that is delivered more often, or that does not carry an event, is moved to the
// dead letter stream DeadLetter(name) and acknowledged; staff move it back with cmd/streams once its cause is
// fixed. A Consumer built WithDeadLetterHook tells the module first, so that it can announce what will not happen.
//
// Delivery is at least once: a handler may see an event again, after a failure or a relay's second publish, and
// records the event IDs it has handled with package inbox. Nothing orders the entries of different streams, nor
// an entry delivered again against the ones after it.
package stream

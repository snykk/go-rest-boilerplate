package stream

import "context"

// DeadLetterHook is called before a Consumer moves record to the dead letter stream for cause: the handler's error, or
// that the record was delivered too often. It returns nil once its effect, such as announcing the failure, is done, and
// an error to have the record stay pending: the record is then given up again on its next delivery, without a handler
// call and with being delivered too often as the cause. It may be called again for a record, also after it returned nil,
// so its effect must be idempotent. ctx carries the span and the request ID of the record's delivery; it ends after 5s,
// and not when the Consumer stops. A hook is safe for concurrent use, as a Handler is.
type DeadLetterHook func(ctx context.Context, record Record, cause error) error

// Option changes a Consumer that NewConsumer builds.
type Option func(c *Consumer)

// WithDeadLetterHook has the Consumer call hook for each record it gives up. An entry that carries no event is no record,
// and is moved without a call.
func WithDeadLetterHook(hook DeadLetterHook) Option {
	return func(c *Consumer) { c.deadLetterHook = hook }
}

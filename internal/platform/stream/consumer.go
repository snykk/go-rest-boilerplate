package stream

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"runtime/debug"
	"slices"
	"strconv"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/requestid"
)

// instrumentationName is the instrumentation scope of a Consumer's spans and metrics.
const instrumentationName = "github.com/snykk/go-rest-boilerplate/internal/platform/stream"

const (
	// readBlock is the longest a read waits for new entries.
	readBlock = 5 * time.Second
	// settleTimeout bounds acknowledging an entry, the dead letter hook, moving an entry to the dead letter stream
	// and leaving the group, which each go on after Run's context has ended.
	settleTimeout = 5 * time.Second
	// maxBackoff is the longest Run waits after a failed read before it reads again.
	maxBackoff = 30 * time.Second
)

// The results of the metric stream_records_total.
const (
	resultOK    = "ok"
	resultError = "error"
)

// The fields a dead letter entry adds to the fields of the entry it holds.
const (
	fieldError      = "error"
	fieldGroup      = "group"
	fieldConsumer   = "consumer"
	fieldDeliveries = "deliveries"
	fieldOriginalID = "original_id"
)

var (
	// errPanicked reports a handler that panicked.
	errPanicked = errors.New("stream handler panicked")
	// errOverdelivered reports an entry delivered more often than Config.MaxDeliveries allows.
	errOverdelivered = errors.New("stream record delivered too often")
)

// DeadLetter returns the name of the dead letter stream of the stream name: name followed by ".dead".
func DeadLetter(name string) string { return name + ".dead" }

// OriginalFields returns the fields of the entry that the dead letter entry dead holds, as its stream had them:
// dead's fields without error, group, consumer, deliveries and original_id, which a Consumer adds when it moves an
// entry. For an entry a Publisher added, they are event_id, type, payload, at and traceparent. The map is new;
// changing it leaves dead as it is.
func OriginalFields(dead goredis.XMessage) map[string]any {
	fields := maps.Clone(dead.Values)
	for _, added := range []string{fieldError, fieldGroup, fieldConsumer, fieldDeliveries, fieldOriginalID} {
		delete(fields, added)
	}
	return fields
}

// Consumer reads one stream through one consumer group and hands each entry to a Handler, as the package
// documentation describes. Several Consumers may read one group, in one process or in several replicas: each has
// a name of its own in the group, the host's name followed by a hyphen and a random suffix.
type Consumer struct {
	client   *goredis.Client
	stream   string
	group    string
	consumer string
	handler  Handler
	cfg      Config
	// deadLetterHook is nil when no one is to be told of dead letters.
	deadLetterHook DeadLetterHook
	// poll is how long a read waits for new entries, and how often a claim looks for idle ones.
	poll    time.Duration
	log     *slog.Logger
	tracer  trace.Tracer
	records metric.Int64Counter
	dead    metric.Int64Counter
	ok      metric.MeasurementOption
	failed  metric.MeasurementOption
	labels  metric.MeasurementOption

	mu     sync.Mutex
	inHand map[string]bool
}

// delivery is an entry a read or a claim gave the consumer, with the times the group has delivered it.
type delivery struct {
	message    goredis.XMessage
	deliveries int64
}

// readState is what Run's reads carry from one to the next.
type readState struct {
	// grouped reports that the group is known to exist.
	grouped bool
	// cursor is the pending entry the next claim scans from; 0-0 starts from the oldest.
	cursor string
	// claimAt is when the next claim is due.
	claimAt time.Time
	// failures counts the reads that have failed in a row.
	failures int
}

// NewConsumer returns a Consumer of the stream name in the consumer group group, which hands each record to
// handler. cfg's values must be positive, as LoadConfig ensures. Run creates the group when it does not exist, at
// the stream's first entry, so no event published before the group existed is lost: a group created on an
// existing stream reads the stream's retained history, which cfg.MaxLen bounds. The consumer logs to log, traces
// each record with tracerProvider, and records two counters with meterProvider, each with the attributes stream
// and group: stream_records_total, the records it has finished, with the attribute result, ok when the handler
// succeeded and error otherwise; and stream_dead_letters_total, the records it has moved to the dead letter
// stream. options change it further.
func NewConsumer(client *goredis.Client, name, group string, handler Handler, cfg Config, log *slog.Logger,
	tracerProvider trace.TracerProvider, meterProvider metric.MeterProvider, options ...Option) *Consumer {
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "consumer"
	}
	streamAttr, groupAttr := attribute.String("stream", name), attribute.String("group", group)
	c := &Consumer{
		client:   client,
		stream:   name,
		group:    group,
		consumer: hostname + "-" + rand.Text(),
		handler:  handler,
		cfg:      cfg,
		poll:     max(min(readBlock, cfg.ClaimIdle), time.Millisecond),
		log:      log,
		tracer:   tracerProvider.Tracer(instrumentationName),
		ok: metric.WithAttributeSet(attribute.NewSet(streamAttr, groupAttr,
			attribute.String("result", resultOK))),
		failed: metric.WithAttributeSet(attribute.NewSet(streamAttr, groupAttr,
			attribute.String("result", resultError))),
		labels: metric.WithAttributeSet(attribute.NewSet(streamAttr, groupAttr)),
		inHand: map[string]bool{},
	}

	meter := meterProvider.Meter(instrumentationName)
	records, err := meter.Int64Counter("stream_records_total",
		metric.WithDescription("Stream records a consumer has finished, by result."),
		metric.WithUnit("{record}"))
	if err != nil {
		otel.Handle(err)
	}
	c.records = records

	dead, err := meter.Int64Counter("stream_dead_letters_total",
		metric.WithDescription("Stream records moved to their dead letter stream."),
		metric.WithUnit("{record}"))
	if err != nil {
		otel.Handle(err)
	}
	c.dead = dead

	for _, option := range options {
		option(c)
	}
	return c
}

// Run reads the stream until ctx ends, then returns nil; it is a lifecycle component, called once. It creates the
// group when it does not exist, reading the stream from its first entry, and the stream with it when that does not
// exist either. It hands up to cfg.Concurrency records at once to the handler, each on a goroutine of its own: the
// stream's new entries, read with a block of 5s or cfg.ClaimIdle when that is shorter, and the group's entries
// idle for cfg.ClaimIdle, which it claims from any consumer of the group (XAUTOCLAIM), looking for them as often.
//
// For each record, Run starts a span named "process <stream>", of kind consumer, child of the span of the entry's
// traceparent when it has one; puts the span's trace ID in the context with requestid.With; and calls the handler
// with a context that ends after cfg.HandlerTimeout. Then:
//
//   - when the handler returns nil, Run acknowledges the entry;
//   - when it returns an error, panics or outlasts its context, the entry stays pending for a later delivery, and
//     Run logs the error at WARN as "stream record failed", or the panic at ERROR as "stream handler panicked",
//     with panic and stack;
//   - when that was the entry's cfg.MaxDeliveries-th delivery, Run moves the entry to the dead letter stream
//     instead.
//
// An entry delivered more often than cfg.MaxDeliveries, or one that carries no event, is moved there without a
// handler call. When the consumer has a DeadLetterHook, Run calls it with the record before each such move, except for
// an entry that carries no event; when the hook fails or panics, the entry stays pending instead, and Run logs the
// error at WARN as "stream dead letter hook failed", or the panic at ERROR as "stream dead letter hook panicked". Moving
// an entry adds one to DeadLetter(stream) with the entry's fields and error (the error's
// text), group, consumer (this consumer's name), deliveries and original_id (the entry's ID) in place of any it
// had, and acknowledges the entry in the same transaction; Run logs the error at ERROR as "stream record dead".
//
// Every record of a log about an entry carries the stream, group, entry_id, event.id, event.type and deliveries,
// and the error with its error_stack when there is one. A read or claim that fails, such as while Redis is down,
// is logged at WARN as "stream read failed", and Run reads again after a wait that doubles from 1s up to 30s while
// reads keep failing. A failed acknowledgement or move is logged at WARN as "stream acknowledge failed" or "stream
// dead letter failed", and the entry stays pending.
//
// Once ctx ends, Run stops reading, after the read in progress, which may take up to its block. It waits for the
// handlers in hand, whose contexts end with ctx, and acknowledges the entries whose handlers succeeded; the others
// stay pending, without a log, a count or a dead letter, for a consumer of the group to claim. It then leaves the
// group when no entry is pending on it, and returns nil.
func (c *Consumer) Run(ctx context.Context) error {
	free := make(chan struct{}, c.cfg.Concurrency)
	for range c.cfg.Concurrency {
		free <- struct{}{}
	}
	var handling sync.WaitGroup
	state := readState{cursor: "0-0"}

	for ctx.Err() == nil {
		slots := acquire(ctx, free)
		if slots == 0 {
			break
		}

		taken, err := c.fetch(ctx, &state, slots)
		for _, d := range taken {
			c.hold(d.message.ID)
			handling.Go(func() {
				defer func() {
					c.release(d.message.ID)
					free <- struct{}{}
				}()
				c.process(ctx, d)
			})
		}
		for range slots - len(taken) {
			free <- struct{}{}
		}
		c.pace(ctx, &state, err)
	}

	handling.Wait()
	c.leave(ctx)
	return nil
}

// acquire waits for a free slot, takes it and every other free one, and returns how many it took; 0 when ctx ends
// first.
func acquire(ctx context.Context, free chan struct{}) int {
	select {
	case <-free:
	case <-ctx.Done():
		return 0
	}

	taken := 1
	for {
		select {
		case <-free:
			taken++
		default:
			return taken
		}
	}
}

// fetch returns up to count entries for the consumer: the group's idle ones when a claim is due and finds some, the
// stream's new ones otherwise.
func (c *Consumer) fetch(ctx context.Context, state *readState, count int) ([]delivery, error) {
	if !state.grouped {
		if err := c.createGroup(ctx); err != nil {
			return nil, err
		}
		state.grouped = true
		state.cursor = "0-0"
	}

	if !time.Now().Before(state.claimAt) {
		claimed, err := c.claim(ctx, state, count)
		if err != nil || len(claimed) > 0 {
			return claimed, state.checked(err)
		}
	}
	read, err := c.read(ctx, count)
	return read, state.checked(err)
}

// checked returns err, and marks the group as unknown when err reports that it does not exist, so the next fetch
// creates it again.
func (s *readState) checked(err error) error {
	if goredis.HasErrorPrefix(err, "NOGROUP") {
		s.grouped = false
	}
	return err
}

// createGroup creates the group, reading the stream from its first entry, and the stream when it does not exist. A
// group that exists already is left as it is.
func (c *Consumer) createGroup(ctx context.Context) error {
	err := c.client.XGroupCreateMkStream(ctx, c.stream, c.group, "0").Err()
	if err != nil && !goredis.HasErrorPrefix(err, "BUSYGROUP") {
		return errstack.Wrap(err, "create stream group")
	}
	return nil
}

// claim takes up to count of the group's entries idle for the claim idle time, scanning on from state's cursor,
// and returns those not in hand already with their deliveries. Once a scan has reached the newest pending entry,
// the next claim is due after the poll interval.
func (c *Consumer) claim(ctx context.Context, state *readState, count int) ([]delivery, error) {
	messages, next, err := c.client.XAutoClaim(ctx, &goredis.XAutoClaimArgs{
		Stream:   c.stream,
		Group:    c.group,
		Consumer: c.consumer,
		MinIdle:  c.cfg.ClaimIdle,
		Start:    state.cursor,
		Count:    int64(count),
	}).Result()
	if err != nil {
		return nil, errstack.Wrap(err, "claim stream records")
	}
	state.cursor = next
	if next == "0-0" {
		state.claimAt = time.Now().Add(c.poll)
	}

	messages = slices.DeleteFunc(messages, c.holds)
	if len(messages) == 0 {
		return nil, nil
	}
	return c.deliveriesOf(ctx, messages)
}

// deliveriesOf returns messages, claimed just before, with the times the group has delivered each, leaving out
// those no longer pending.
func (c *Consumer) deliveriesOf(ctx context.Context, messages []goredis.XMessage) ([]delivery, error) {
	pipe := c.client.Pipeline()
	pending := make([]*goredis.XPendingExtCmd, len(messages))
	for n, message := range messages {
		pending[n] = pipe.XPendingExt(ctx, &goredis.XPendingExtArgs{
			Stream: c.stream,
			Group:  c.group,
			Start:  message.ID,
			End:    message.ID,
			Count:  1,
		})
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, errstack.Wrap(err, "count stream record deliveries")
	}

	deliveries := make([]delivery, 0, len(messages))
	for n, message := range messages {
		if entries := pending[n].Val(); len(entries) == 1 {
			deliveries = append(deliveries, delivery{
				message:    message,
				deliveries: entries[0].RetryCount,
			})
		}
	}
	return deliveries, nil
}

// read returns up to count of the stream's entries no consumer of the group has been given yet, waiting up to the
// poll interval for one; it returns none when none came.
func (c *Consumer) read(ctx context.Context, count int) ([]delivery, error) {
	streams, err := c.client.XReadGroup(ctx, &goredis.XReadGroupArgs{
		Group:    c.group,
		Consumer: c.consumer,
		Streams:  []string{c.stream, ">"},
		Count:    int64(count),
		Block:    c.poll,
	}).Result()
	if errors.Is(err, goredis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, errstack.Wrap(err, "read stream records")
	}

	var deliveries []delivery
	for _, read := range streams {
		for _, message := range read.Messages {
			deliveries = append(deliveries, delivery{
				message:    message,
				deliveries: 1,
			})
		}
	}
	return deliveries, nil
}

// pace forgets past failures after a fetch that succeeded. After one that failed, unless ctx has ended, it logs
// the failure and waits until ctx ends or for twice as long as after the previous failure in a row, from 1s up to
// maxBackoff.
func (c *Consumer) pace(ctx context.Context, state *readState, err error) {
	if err == nil {
		state.failures = 0
		return
	}
	if ctx.Err() != nil {
		return
	}

	c.logFailure(ctx, slog.LevelWarn, "stream read failed", err, c.groupAttrs()...)
	wait := min(time.Second<<min(state.failures, 5), maxBackoff)
	state.failures++

	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// hold records that the entry entryID is in hand.
func (c *Consumer) hold(entryID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.inHand[entryID] = true
}

// release records that the entry entryID is no longer in hand.
func (c *Consumer) release(entryID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.inHand, entryID)
}

// holds reports whether message's entry is in hand.
func (c *Consumer) holds(message goredis.XMessage) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.inHand[message.ID]
}

// process handles d in a span of its own and settles its entry, as Run describes.
func (c *Consumer) process(ctx context.Context, d delivery) {
	ctx, span := c.startSpan(ctx, d)
	defer span.End()

	record, err := recordOf(d.message, d.deliveries)
	if err != nil {
		c.bury(ctx, span, d, err)
		return
	}
	if d.deliveries > c.cfg.MaxDeliveries {
		c.giveUp(ctx, span, d, record,
			fmt.Errorf("%w: delivery %d of at most %d", errOverdelivered, d.deliveries, c.cfg.MaxDeliveries))
		return
	}

	err = c.call(ctx, d, record)
	switch {
	case err == nil:
		c.ack(ctx, d)
	case ctx.Err() != nil:
		// Run is stopping: the entry stays pending for a consumer of the group to claim.
	case d.deliveries >= c.cfg.MaxDeliveries:
		c.giveUp(ctx, span, d, record, err)
	default:
		c.retry(ctx, span, d, err)
	}
}

// startSpan starts d's span, continuing the trace of its entry's traceparent, and returns it with a context that
// holds it and its trace ID as request ID.
func (c *Consumer) startSpan(ctx context.Context, d delivery) (context.Context, trace.Span) {
	carrier := propagation.MapCarrier{"traceparent": textOf(d.message, fieldTraceparent)}
	ctx = propagation.TraceContext{}.Extract(ctx, carrier)
	ctx, span := c.tracer.Start(ctx, "process "+c.stream,
		trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(
			attribute.String("messaging.operation.type", "process"),
			attribute.String("messaging.destination.name", c.stream),
			attribute.String("messaging.consumer.group.name", c.group),
			attribute.String("messaging.message.id", d.message.ID),
			attribute.String("event.type", textOf(d.message, fieldType)),
		))
	if traceID := span.SpanContext().TraceID(); traceID.IsValid() {
		ctx = requestid.With(ctx, traceID.String())
	}
	return ctx, span
}

// call runs the handler on record with a context that ends after the handler timeout, and returns its error as guard
// does.
func (c *Consumer) call(ctx context.Context, d delivery, record Record) error {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.HandlerTimeout)
	defer cancel()
	return c.guard(ctx, d, "stream handler panicked", func() error { return c.handler(ctx, record) })
}

// guard returns the error of work, or, when work panics, an error wrapping errPanicked once it has logged the panic of
// d as message.
func (c *Consumer) guard(ctx context.Context, d delivery, message string, work func() error) (err error) {
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		attrs := append(c.attrsOf(d), slog.Any("panic", recovered), slog.String("stack", string(debug.Stack())))
		c.log.LogAttrs(ctx, slog.LevelError, message, attrs...)
		err = fmt.Errorf("%w: %v", errPanicked, recovered)
	}()

	return work()
}

// ack counts d as handled and acknowledges its entry.
func (c *Consumer) ack(ctx context.Context, d delivery) {
	ctx, cancel := settling(ctx)
	defer cancel()
	c.records.Add(ctx, 1, c.ok)

	if err := c.client.XAck(ctx, c.stream, c.group, d.message.ID).Err(); err != nil {
		c.logFailure(ctx, slog.LevelWarn, "stream acknowledge failed",
			errstack.Wrap(err, "acknowledge stream record"), c.attrsOf(d)...)
	}
}

// retry counts d as failed with err and logs it, unless a panic it logged already caused it; the entry stays
// pending.
func (c *Consumer) retry(ctx context.Context, span trace.Span, d delivery, err error) {
	c.records.Add(ctx, 1, c.failed)
	markFailed(span, err)

	if !errors.Is(err, errPanicked) {
		c.logFailure(ctx, slog.LevelWarn, "stream record failed", err, c.attrsOf(d)...)
	}
}

// giveUp tells the dead letter hook, when there is one, that record is given up for cause, and then buries d. When the
// hook fails, it counts d as failed and logs the hook's error instead, unless a panic it logged already caused it; the
// entry stays pending.
func (c *Consumer) giveUp(ctx context.Context, span trace.Span, d delivery, record Record, cause error) {
	if err := c.tellHook(ctx, d, record, cause); err != nil {
		c.records.Add(ctx, 1, c.failed)
		markFailed(span, cause)
		if !errors.Is(err, errPanicked) {
			attrs := append(c.attrsOf(d), slog.String("cause", cause.Error()))
			c.logFailure(ctx, slog.LevelWarn, "stream dead letter hook failed", err, attrs...)
		}
		return
	}
	c.bury(ctx, span, d, cause)
}

// tellHook runs the dead letter hook, when there is one, and returns its error as guard does.
func (c *Consumer) tellHook(ctx context.Context, d delivery, record Record, cause error) error {
	if c.deadLetterHook == nil {
		return nil
	}
	ctx, cancel := settling(ctx)
	defer cancel()
	return c.guard(ctx, d, "stream dead letter hook panicked",
		func() error { return c.deadLetterHook(ctx, record, cause) })
}

// bury counts d as failed with cause, adds its dead letter entry and acknowledges its entry, in one transaction,
// and logs cause.
func (c *Consumer) bury(ctx context.Context, span trace.Span, d delivery, cause error) {
	ctx, cancel := settling(ctx)
	defer cancel()
	c.records.Add(ctx, 1, c.failed)
	markFailed(span, cause)

	if _, err := c.client.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
		pipe.XAdd(ctx, &goredis.XAddArgs{
			Stream: DeadLetter(c.stream),
			Values: c.deadFields(d, cause),
		})
		pipe.XAck(ctx, c.stream, c.group, d.message.ID)
		return nil
	}); err != nil {
		attrs := append(c.attrsOf(d), slog.String("cause", cause.Error()))
		c.logFailure(ctx, slog.LevelWarn, "stream dead letter failed",
			errstack.Wrap(err, "move stream record to dead letter"), attrs...)
		return
	}

	c.dead.Add(ctx, 1, c.labels)
	c.logFailure(ctx, slog.LevelError, "stream record dead", cause, c.attrsOf(d)...)
}

// deadFields returns the fields of d's dead letter entry: its entry's own, with error, group, consumer,
// deliveries and original_id in place of any it had, sorted by name.
func (c *Consumer) deadFields(d delivery, cause error) []any {
	values := make(map[string]any, len(d.message.Values)+5)
	maps.Copy(values, d.message.Values)
	values[fieldError] = cause.Error()
	values[fieldGroup] = c.group
	values[fieldConsumer] = c.consumer
	values[fieldDeliveries] = strconv.FormatInt(d.deliveries, 10)
	values[fieldOriginalID] = d.message.ID

	fields := make([]any, 0, 2*len(values))
	for _, key := range slices.Sorted(maps.Keys(values)) {
		fields = append(fields, key, values[key])
	}
	return fields
}

// leave removes the consumer from its group when no entry is pending on it, so the consumers a group lists stay
// those that run or hold entries. It runs once Run has stopped, and gives up quietly when Redis fails.
func (c *Consumer) leave(ctx context.Context) {
	ctx, cancel := settling(ctx)
	defer cancel()

	pending, err := c.client.XPendingExt(ctx, &goredis.XPendingExtArgs{
		Stream:   c.stream,
		Group:    c.group,
		Start:    "-",
		End:      "+",
		Count:    1,
		Consumer: c.consumer,
	}).Result()
	if err != nil || len(pending) > 0 {
		return
	}
	_ = c.client.XGroupDelConsumer(ctx, c.stream, c.group, c.consumer).Err()
}

// groupAttrs returns the log attributes of the consumer's stream and group.
func (c *Consumer) groupAttrs() []slog.Attr {
	return []slog.Attr{
		slog.String("stream", c.stream),
		slog.String("group", c.group),
	}
}

// attrsOf returns the log attributes of d, after those of the stream and group.
func (c *Consumer) attrsOf(d delivery) []slog.Attr {
	return append(c.groupAttrs(),
		slog.String("entry_id", d.message.ID),
		slog.String("event.id", textOf(d.message, fieldEventID)),
		slog.String("event.type", textOf(d.message, fieldType)),
		slog.Int64("deliveries", d.deliveries))
}

// logFailure logs err at level with message and attrs, adding error and, when err carries errstack frames,
// error_stack.
func (c *Consumer) logFailure(ctx context.Context, level slog.Level, message string, err error, attrs ...slog.Attr) {
	attrs = append(attrs, slog.String("error", err.Error()))
	if frames := errstack.Frames(err); frames != nil {
		attrs = append(attrs, slog.Any("error_stack", frames))
	}
	c.log.LogAttrs(ctx, level, message, attrs...)
}

// settling returns a context for what settles an entry after its handler returned: it keeps ctx's
// values, such as its span, but not its end, and ends after settleTimeout.
func settling(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
}

// markFailed records err on span and marks the span failed.
func markFailed(span trace.Span, err error) {
	span.RecordError(err)
	span.SetStatus(codes.Error, "record failed")
}

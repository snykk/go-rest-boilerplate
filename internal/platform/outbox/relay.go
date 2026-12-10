package outbox

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// purgeInterval is how often Run purges sent rows after the purge it runs when it starts.
const purgeInterval = time.Hour

// meterName is the instrumentation scope of a Relay's metrics.
const meterName = "github.com/snykk/go-rest-boilerplate/internal/platform/outbox"

// Relay publishes the waiting rows of one outbox table through a Publisher and marks them sent. Several relays may
// run on one table, in one process or in several replicas: a batch claims its rows with FOR UPDATE SKIP LOCKED, so
// a row is in one batch at a time and another relay's batch takes the waiting rows after it. Delivery is at least
// once, as the package documentation describes. A Relay is safe for concurrent use.
type Relay struct {
	pool      *pgxpool.Pool
	table     string
	publisher Publisher
	cfg       Config
	log       *slog.Logger
	queries   queries
	labels    metric.MeasurementOption
	meter     metric.Meter
	published metric.Int64Counter
	pending   metric.Int64ObservableGauge
}

// queries are a Relay's SQL statements on its table.
type queries struct {
	claim        string
	markSent     string
	countAttempt string
	countWaiting string
	purge        string
}

// NewRelay returns a Relay that publishes the waiting rows of the outbox table table, on pool, through publisher.
// cfg's poll interval, batch size and retention must be positive, as LoadConfig ensures. table is a name from code,
// never user input; the relay quotes it. The relay logs to log and records two metrics with meterProvider, each
// with the attribute table: the counter outbox_published_total, the rows it has published and marked sent, and,
// while Run runs, the gauge outbox_pending, the table's waiting rows (see Run). Every replica reports the rows of
// the whole table, so a dashboard takes the gauge's maximum over the replicas, not its sum.
func NewRelay(pool *pgxpool.Pool, table string, publisher Publisher, cfg Config, log *slog.Logger,
	meterProvider metric.MeterProvider) *Relay {
	r := &Relay{
		pool:      pool,
		table:     table,
		publisher: publisher,
		cfg:       cfg,
		log:       log,
		queries:   queriesOn(pgx.Identifier{table}.Sanitize()),
		labels:    metric.WithAttributeSet(attribute.NewSet(attribute.String("table", table))),
		meter:     meterProvider.Meter(meterName),
	}

	published, err := r.meter.Int64Counter("outbox_published_total",
		metric.WithDescription("Outbox rows published and marked sent."),
		metric.WithUnit("{event}"))
	if err != nil {
		otel.Handle(err)
	}
	r.published = published

	pending, err := r.meter.Int64ObservableGauge("outbox_pending",
		metric.WithDescription("Outbox rows waiting to be published."),
		metric.WithUnit("{event}"))
	if err != nil {
		otel.Handle(err)
	}
	r.pending = pending
	return r
}

// PublishBatch claims up to the batch size of the table's waiting rows, oldest first and skipping those another
// batch holds, in one transaction. It hands each to the publisher in that order, marks it sent, and commits; it
// returns how many rows it published, 0 when none was waiting. The first publish that fails ends the batch: that
// row's attempts grow by one, the rows after it are left as they were for the next batch, and PublishBatch returns
// the rows published before it with the publisher's error, wrapped with errstack. When the rows cannot be claimed,
// marked or committed, such as when ctx ends, it returns 0 and the error, wrapped with errstack, and the rows the
// batch published wait to be published again.
func (r *Relay) PublishBatch(ctx context.Context) (int, error) {
	var (
		count      int
		publishErr error
	)
	err := database.InTransaction(ctx, r.pool, "publish outbox batch", func(transaction pgx.Tx) error {
		events, err := r.claim(ctx, transaction)
		if err != nil {
			return err
		}

		for _, event := range events {
			if err := r.publisher.Publish(ctx, event); err != nil {
				publishErr = errstack.Wrap(err, "publish outbox event")
				return r.exec(ctx, transaction, r.queries.countAttempt, event.ID, "count outbox attempt")
			}
			if err := r.exec(ctx, transaction, r.queries.markSent, event.ID, "mark outbox row sent"); err != nil {
				return err
			}
			count++
		}
		return nil
	})
	if err != nil {
		return 0, errors.Join(publishErr, err)
	}

	if count > 0 {
		r.published.Add(ctx, int64(count), r.labels)
	}
	return count, publishErr
}

// Run publishes the table's rows until ctx ends, then returns nil; it is a lifecycle component. It publishes a
// batch when it starts and every poll interval after, one batch at a time, and purges the sent rows whose sent_at
// is more than the retention ago when it starts and every hour after; a waiting row is never purged. A failed batch
// or purge is logged at WARN, as "outbox batch failed" or "outbox purge failed", with the table, error and, when
// the error carries errstack frames, error_stack; a panic in a batch, such as in the publisher, is recovered and
// logged at ERROR as "outbox batch panicked", with the table, panic and stack. Either way Run goes on. A batch or
// purge cut short because ctx ended is not logged.
//
// While Run runs, each collection of the relay's metrics counts the table's waiting rows for the gauge
// outbox_pending. A count that fails is handed to otel.Handle and skipped, so it never fails the collection of the
// process's other metrics. Once Run returns, the gauge is no longer observed and collecting no longer queries the
// table, so a collection after the pool is closed, such as a final flush at shutdown, does not touch it.
func (r *Relay) Run(ctx context.Context) error {
	registration, err := r.meter.RegisterCallback(r.observePending, r.pending)
	if err != nil {
		otel.Handle(err)
	} else {
		defer func() {
			if err := registration.Unregister(); err != nil {
				otel.Handle(err)
			}
		}()
	}

	poll := time.NewTicker(r.cfg.PollInterval)
	defer poll.Stop()
	purge := time.NewTicker(purgeInterval)
	defer purge.Stop()

	r.purge(ctx)
	r.publish(ctx)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-poll.C:
			r.publish(ctx)
		case <-purge.C:
			r.purge(ctx)
		}
	}
}

// claim locks and returns up to the batch size of the waiting rows no other transaction holds, oldest first.
func (r *Relay) claim(ctx context.Context, transaction pgx.Tx) ([]Event, error) {
	rows, err := transaction.Query(ctx, r.queries.claim, r.cfg.BatchSize)
	if err != nil {
		return nil, errstack.Wrap(err, "claim outbox rows")
	}
	events, err := pgx.CollectRows(rows, scanEvent)
	if err != nil {
		return nil, errstack.Wrap(err, "claim outbox rows")
	}
	return events, nil
}

func scanEvent(row pgx.CollectableRow) (Event, error) {
	var event Event
	if err := row.Scan(&event.ID, &event.Type, (*[]byte)(&event.Payload), &event.Traceparent,
		&event.At); err != nil {
		return Event{}, err
	}
	event.At = event.At.UTC()
	return event, nil
}

// exec runs query on transaction for the row of the event eventID, wrapping a failure with operation.
func (r *Relay) exec(ctx context.Context, transaction pgx.Tx, query, eventID, operation string) error {
	if _, err := transaction.Exec(ctx, query, eventID); err != nil {
		return errstack.Wrap(err, operation)
	}
	return nil
}

// publish runs one batch for Run, and logs its failure or panic.
func (r *Relay) publish(ctx context.Context) {
	defer func() {
		if recovered := recover(); recovered != nil {
			r.log.LogAttrs(ctx, slog.LevelError, "outbox batch panicked", slog.String("table", r.table),
				slog.Any("panic", recovered), slog.String("stack", string(debug.Stack())))
		}
	}()

	if _, err := r.PublishBatch(ctx); err != nil {
		r.warn(ctx, "outbox batch failed", err)
	}
}

// purge deletes the sent rows whose sent_at is more than the retention ago, for Run, and logs its failure.
func (r *Relay) purge(ctx context.Context) {
	if _, err := r.pool.Exec(ctx, r.queries.purge, r.cfg.Retention.Seconds()); err != nil {
		r.warn(ctx, "outbox purge failed", errstack.Wrap(err, "purge sent outbox rows"))
	}
}

// warn logs err at WARN with message, unless ctx has ended, which then caused it.
func (r *Relay) warn(ctx context.Context, message string, err error) {
	if ctx.Err() != nil {
		return
	}

	attrs := []slog.Attr{
		slog.String("table", r.table),
		slog.String("error", err.Error()),
	}
	if frames := errstack.Frames(err); frames != nil {
		attrs = append(attrs, slog.Any("error_stack", frames))
	}
	r.log.LogAttrs(ctx, slog.LevelWarn, message, attrs...)
}

// observePending observes the number of the table's waiting rows for the gauge outbox_pending. It hands a count
// that fails to otel.Handle and observes nothing, and never returns an error, which would make the SDK drop the
// whole collection.
func (r *Relay) observePending(ctx context.Context, observer metric.Observer) error {
	var waiting int64
	if err := r.pool.QueryRow(ctx, r.queries.countWaiting).Scan(&waiting); err != nil {
		otel.Handle(fmt.Errorf("count the waiting rows of outbox table %s: %w", r.table, err))
		return nil
	}
	observer.ObserveInt64(r.pending, waiting, r.labels)
	return nil
}

// queriesOn returns the statements on table, an identifier already quoted.
func queriesOn(table string) queries {
	return queries{
		claim: "SELECT id, type, payload, traceparent, created_at FROM " + table +
			" WHERE sent_at IS NULL ORDER BY created_at, id LIMIT $1 FOR UPDATE SKIP LOCKED",
		markSent:     "UPDATE " + table + " SET sent_at = now() WHERE id = $1",
		countAttempt: "UPDATE " + table + " SET attempts = attempts + 1 WHERE id = $1",
		countWaiting: "SELECT count(*) FROM " + table + " WHERE sent_at IS NULL",
		purge:        "DELETE FROM " + table + " WHERE sent_at < now() - make_interval(secs => $1)",
	}
}

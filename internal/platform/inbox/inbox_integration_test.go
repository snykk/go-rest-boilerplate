//go:build integration

package inbox_test

import (
	"context"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/platform/inbox"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const table = "test_inbox"

// tables returns the migration that creates table with the layout the package documents.
func tables() fstest.MapFS {
	return fstest.MapFS{
		"20261208000000_test_create_inbox.sql": &fstest.MapFile{Data: []byte(`-- +goose Up
CREATE TABLE test_inbox (
    consumer text,
    event_id uuid,
    seen_at  timestamptz NOT NULL,
    PRIMARY KEY (consumer, event_id)
);

-- +goose Down
DROP TABLE test_inbox;
`)},
	}
}

// begin starts a transaction on pool that the test rolls back when it ends, unless it ended before.
func begin(t *testing.T, pool *pgxpool.Pool) pgx.Tx {
	t.Helper()
	transaction, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin = %v", err)
	}
	t.Cleanup(func() { _ = transaction.Rollback(context.Background()) })
	return transaction
}

// end commits transaction, or rolls it back when rollback is set.
func end(t *testing.T, transaction pgx.Tx, rollback bool) {
	t.Helper()
	finish := transaction.Commit
	if rollback {
		finish = transaction.Rollback
	}
	if err := finish(t.Context()); err != nil {
		t.Fatalf("end the transaction = %v", err)
	}
}

// seen calls Seen in transaction for consumer and eventID, and fails the test when it returns an error.
func seen(t *testing.T, transaction pgx.Tx, consumer, eventID string) bool {
	t.Helper()
	got, err := inbox.Seen(t.Context(), transaction, table, consumer, eventID)
	if err != nil {
		t.Fatalf("Seen = %v, want no error", err)
	}
	return got
}

// Seen reports false the first time a consumer records an event and true after, later in the same transaction or
// in another once that one has committed. A record of one consumer does not count for another, and one made in a
// transaction that rolls back is forgotten.
func TestSeen(t *testing.T) {
	tCases := []struct {
		name            string
		second          string
		sameTransaction bool
		rollback        bool
		want            bool
	}{
		{
			name:   "an event recorded in a committed transaction is seen",
			second: "inventory",
			want:   true,
		},
		{
			name:            "an event recorded earlier in the same transaction is seen",
			second:          "inventory",
			sameTransaction: true,
			want:            true,
		},
		{
			name:     "an event recorded in a rolled-back transaction is forgotten",
			second:   "inventory",
			rollback: true,
		},
		{
			name:   "an event another consumer recorded is not seen",
			second: "voucher",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			pool := testenv.Postgres(t, tables())
			eventID := id.New()
			transaction := begin(t, pool)
			if seen(t, transaction, "inventory", eventID) {
				t.Fatal("first Seen = true, want false")
			}
			if !tc.sameTransaction {
				end(t, transaction, tc.rollback)
				transaction = begin(t, pool)
			}

			got := seen(t, transaction, tc.second, eventID)

			if got != tc.want {
				t.Errorf("second Seen = %t, want %t", got, tc.want)
			}
		})
	}
}

// Seen waits while another transaction holds an uncommitted record of the same event for the same consumer: it
// reports true once that transaction commits, and false once it rolls back.
func TestSeenConcurrent(t *testing.T) {
	type result struct {
		seen bool
		err  error
	}
	tCases := []struct {
		name     string
		rollback bool
		want     bool
	}{
		{
			name: "the other transaction committing makes the event seen",
			want: true,
		},
		{
			name:     "the other transaction rolling back leaves the event unseen",
			rollback: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			pool := testenv.Postgres(t, tables())
			eventID := id.New()
			first := begin(t, pool)
			if seen(t, first, "inventory", eventID) {
				t.Fatal("first Seen = true, want false")
			}

			results := make(chan result, 1)
			go func() {
				ctx := context.Background()
				second, err := pool.Begin(ctx)
				if err != nil {
					results <- result{err: err}
					return
				}
				defer func() { _ = second.Rollback(ctx) }()
				got, err := inbox.Seen(ctx, second, table, "inventory", eventID)
				results <- result{
					seen: got,
					err:  err,
				}
			}()
			waitForLockWait(t, pool)
			end(t, first, tc.rollback)

			got := <-results
			if got.err != nil || got.seen != tc.want {
				t.Errorf("concurrent Seen = %t, %v, want %t, no error", got.seen, got.err, tc.want)
			}
		})
	}
}

// waitForLockWait waits up to ten seconds for a session on pool's database to wait for a lock.
func waitForLockWait(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatalf("select waiting sessions = %v", err)
		}
		if waiting > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("no session waited for a lock within 10s")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

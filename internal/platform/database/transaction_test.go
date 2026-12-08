package database_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

var (
	errBegin    = errors.New("begin refused")
	errCommit   = errors.New("commit refused")
	errRollback = errors.New("rollback refused")
	errWork     = errors.New("work failed")
	errStore    = errors.New("store down")
)

// fakeTx is a pgx.Tx whose Commit fails with commitErr and whose Rollback fails with rollbackErr. It appends
// "commit" and "rollback" to calls.
type fakeTx struct {
	pgx.Tx
	commitErr   error
	rollbackErr error
	calls       *[]string
}

func (tx *fakeTx) Commit(context.Context) error {
	*tx.calls = append(*tx.calls, "commit")
	return tx.commitErr
}

func (tx *fakeTx) Rollback(context.Context) error {
	*tx.calls = append(*tx.calls, "rollback")
	return tx.rollbackErr
}

// fakeDB is a database.Querier whose Begin fails with beginErr, or returns tx.
type fakeDB struct {
	database.Querier
	beginErr error
	tx       *fakeTx
}

func (db *fakeDB) Begin(context.Context) (pgx.Tx, error) {
	if db.beginErr != nil {
		return nil, db.beginErr
	}
	return db.tx, nil
}

// inTransaction runs database.InTransaction on db for the operation "save order" and returns what it returned,
// and the value fn panicked with, if any.
func inTransaction(ctx context.Context, db database.Querier,
	fn func(transaction pgx.Tx) error) (panicked any, err error) {
	defer func() { panicked = recover() }()
	return nil, database.InTransaction(ctx, db, "save order", fn)
}

// InTransaction commits when fn succeeds; it rolls back and returns fn's error unchanged when fn fails, even when
// the rollback fails, and rolls back when fn panics; it wraps a failed begin or commit with its stack under the
// operation's name.
func TestInTransaction(t *testing.T) {
	stored := errstack.Wrap(errStore, "insert order")
	storedFrames := errstack.Frames(stored)
	if len(storedFrames) == 0 {
		t.Fatalf("Frames(stored) = %q, want at least one frame", storedFrames)
	}

	tCases := []struct {
		name          string
		beginErr      error
		commitErr     error
		rollbackErr   error
		fn            func(transaction pgx.Tx) error
		wantSame      error
		wantFrames    []string
		wantCause     error
		wantMessage   string
		wantPanic     any
		wantRan       bool
		wantFirstCall string
	}{
		{
			name:          "a successful fn is committed",
			fn:            func(pgx.Tx) error { return nil },
			wantRan:       true,
			wantFirstCall: "commit",
		},
		{
			name:        "a failed begin is wrapped with its stack and fn never runs",
			beginErr:    errBegin,
			fn:          func(pgx.Tx) error { return nil },
			wantCause:   errBegin,
			wantMessage: "save order: begin transaction: begin refused",
		},
		{
			name:          "a plain error of fn comes back unchanged, without a stack, and is rolled back",
			fn:            func(pgx.Tx) error { return errWork },
			wantSame:      errWork,
			wantRan:       true,
			wantFirstCall: "rollback",
		},
		{
			name:          "an errstack error of fn comes back unchanged, with its own frames",
			fn:            func(pgx.Tx) error { return stored },
			wantSame:      stored,
			wantFrames:    storedFrames,
			wantRan:       true,
			wantFirstCall: "rollback",
		},
		{
			name:          "a failed rollback after a failed fn is dropped",
			rollbackErr:   errRollback,
			fn:            func(pgx.Tx) error { return errWork },
			wantSame:      errWork,
			wantRan:       true,
			wantFirstCall: "rollback",
		},
		{
			name:          "a failed commit is wrapped with its stack",
			commitErr:     errCommit,
			fn:            func(pgx.Tx) error { return nil },
			wantCause:     errCommit,
			wantMessage:   "save order: commit transaction: commit refused",
			wantRan:       true,
			wantFirstCall: "commit",
		},
		{
			name:          "a panic in fn rolls back and goes on",
			fn:            func(pgx.Tx) error { panic("boom") },
			wantPanic:     "boom",
			wantRan:       true,
			wantFirstCall: "rollback",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			tx := &fakeTx{
				commitErr:   tc.commitErr,
				rollbackErr: tc.rollbackErr,
				calls:       &calls,
			}
			db := &fakeDB{
				beginErr: tc.beginErr,
				tx:       tx,
			}
			ran := false
			fn := func(transaction pgx.Tx) error {
				ran = true
				if transaction != tx {
					t.Errorf("fn's transaction = %v, want the one Begin returned", transaction)
				}
				return tc.fn(transaction)
			}

			panicked, err := inTransaction(t.Context(), db, fn)

			if panicked != tc.wantPanic {
				t.Errorf("recover() = %v, want %v", panicked, tc.wantPanic)
			}
			if ran != tc.wantRan {
				t.Errorf("fn ran = %t, want %t", ran, tc.wantRan)
			}
			firstCall := ""
			if len(calls) > 0 {
				firstCall = calls[0]
			}
			if firstCall != tc.wantFirstCall {
				t.Errorf("calls = %q, want %q first", calls, tc.wantFirstCall)
			}
			if tc.wantFirstCall != "commit" && slices.Contains(calls, "commit") {
				t.Errorf("calls = %q, want no commit", calls)
			}

			if tc.wantCause == nil {
				if err != tc.wantSame {
					t.Fatalf("InTransaction = %v, want %v itself", err, tc.wantSame)
				}
				if frames := errstack.Frames(err); !reflect.DeepEqual(frames, tc.wantFrames) {
					t.Errorf("Frames = %q, want %q", frames, tc.wantFrames)
				}
				return
			}
			if !errors.Is(err, tc.wantCause) {
				t.Fatalf("InTransaction = %v, want one wrapping %v", err, tc.wantCause)
			}
			if err.Error() != tc.wantMessage {
				t.Errorf("Error() = %q, want %q", err.Error(), tc.wantMessage)
			}
			if frames := errstack.Frames(err); len(frames) == 0 ||
				!strings.HasPrefix(frames[0], "internal/platform/database/transaction.go:") {
				t.Errorf("Frames = %q, want the first in internal/platform/database/transaction.go", frames)
			}
		})
	}
}

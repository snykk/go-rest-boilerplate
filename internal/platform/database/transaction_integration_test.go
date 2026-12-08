//go:build integration

package database_test

import (
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const codeUniqueViolation = "23505"

// addNote inserts a note with body through q.
func addNote(t *testing.T, q database.Querier, body string) {
	t.Helper()
	if _, err := q.Exec(t.Context(), "INSERT INTO notes (body) VALUES ($1)", body); err != nil {
		t.Fatalf("insert note %q = %v", body, err)
	}
}

// writeNote returns a fn for InTransaction that inserts a note with body, then returns result.
func writeNote(t *testing.T, body string, result error) func(transaction pgx.Tx) error {
	return func(transaction pgx.Tx) error {
		addNote(t, transaction, body)
		return result
	}
}

// writeNotes returns a fn for InTransaction that inserts a note for each of bodies in order, and returns the
// first insert's error.
func writeNotes(t *testing.T, bodies ...string) func(transaction pgx.Tx) error {
	return func(transaction pgx.Tx) error {
		for _, body := range bodies {
			if _, err := transaction.Exec(t.Context(), "INSERT INTO notes (body) VALUES ($1)", body); err != nil {
				return err
			}
		}
		return nil
	}
}

// inOuterTransaction begins a transaction on pool, inserts the note "outer", runs InTransaction with fn on that
// transaction, inserts the note "after" and commits. It returns InTransaction's error.
func inOuterTransaction(t *testing.T, pool *pgxpool.Pool, fn func(transaction pgx.Tx) error) error {
	t.Helper()
	outer, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin = %v", err)
	}
	defer func() { _ = outer.Rollback(t.Context()) }()

	addNote(t, outer, "outer")
	err = database.InTransaction(t.Context(), outer, "save note", fn)
	addNote(t, outer, "after")

	if commitErr := outer.Commit(t.Context()); commitErr != nil {
		t.Fatalf("Commit = %v", commitErr)
	}
	return err
}

// notes returns the bodies of the notes stored in pool, sorted.
func notes(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), "SELECT body FROM notes ORDER BY body")
	if err != nil {
		t.Fatalf("select notes = %v", err)
	}
	bodies, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("collect notes = %v", err)
	}
	return bodies
}

// InTransaction on a pool commits fn's writes, and keeps none of them when fn fails. On a transaction it is a
// savepoint: a failed fn rolls back only its own writes, also after a failed statement aborted the transaction,
// and the transaction goes on and commits the rest. fn's error comes back unchanged.
func TestInTransactionOnPostgres(t *testing.T) {
	tCases := []struct {
		name      string
		act       func(t *testing.T, pool *pgxpool.Pool) error
		wantSame  error
		wantCode  string
		wantNotes []string
	}{
		{
			name: "a pool commits fn's writes",
			act: func(t *testing.T, pool *pgxpool.Pool) error {
				return database.InTransaction(t.Context(), pool, "save note", writeNote(t, "a", nil))
			},
			wantNotes: []string{"a"},
		},
		{
			name: "a pool keeps nothing of a failed fn",
			act: func(t *testing.T, pool *pgxpool.Pool) error {
				return database.InTransaction(t.Context(), pool, "save note", writeNote(t, "a", errWork))
			},
			wantSame:  errWork,
			wantNotes: []string{},
		},
		{
			name: "a failed fn on a transaction rolls back only its savepoint",
			act: func(t *testing.T, pool *pgxpool.Pool) error {
				return inOuterTransaction(t, pool, writeNote(t, "inner", errWork))
			},
			wantSame:  errWork,
			wantNotes: []string{"after", "outer"},
		},
		{
			name: "a failed statement in fn on a transaction rolls back only its savepoint",
			act: func(t *testing.T, pool *pgxpool.Pool) error {
				return inOuterTransaction(t, pool, writeNotes(t, "inner", "outer"))
			},
			wantCode:  codeUniqueViolation,
			wantNotes: []string{"after", "outer"},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			pool := testenv.Postgres(t, nil)
			if _, err := pool.Exec(t.Context(), "CREATE TABLE notes (body text UNIQUE)"); err != nil {
				t.Fatalf("create table notes = %v", err)
			}

			err := tc.act(t, pool)

			if tc.wantCode == "" {
				if err != tc.wantSame {
					t.Errorf("InTransaction = %v, want %v itself", err, tc.wantSame)
				}
			} else if pgErr, ok := err.(*pgconn.PgError); !ok || pgErr.Code != tc.wantCode {
				t.Errorf("InTransaction = %v, want fn's *pgconn.PgError with code %s itself", err, tc.wantCode)
			}
			if got := notes(t, pool); !reflect.DeepEqual(got, tc.wantNotes) {
				t.Errorf("notes = %q, want %q", got, tc.wantNotes)
			}
		})
	}
}

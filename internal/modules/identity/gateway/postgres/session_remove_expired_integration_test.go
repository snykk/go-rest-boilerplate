//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/identity/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// storedTokens returns the token hashes of every session in pool, oldest expiry first.
func storedTokens(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT token_hash FROM sessions ORDER BY expires_at`)
	if err != nil {
		t.Fatalf("select sessions = %v", err)
	}
	tokens, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("collect sessions = %v", err)
	}
	return tokens
}

// RemoveExpired removes the sessions that expired before the given time, as many as it may and the oldest expiry first,
// whether they were spent, revoked or neither, and also while their sign-in still has a live session.
func TestSessionRepoRemoveExpired(t *testing.T) {
	pool := newPool(t)
	sessions, user := postgres.NewSessionRepo(pool), storeUser(t, pool, "ada@example.com")
	family := id.New()
	storeSession(t, pool, sessionOf(user.ID(), family, "spent", baseTime.Add(-time.Hour)))
	if _, err := sessions.Rotate(t.Context(), "spent", successor("live"), baseTime.Add(-2*time.Hour), grace); err != nil {
		t.Fatalf("Rotate = %v", err)
	}
	storeSession(t, pool, sessionOf(user.ID(), id.New(), "revoked", baseTime.Add(-3*time.Hour)))
	if err := sessions.Revoke(t.Context(), "revoked", baseTime.Add(-4*time.Hour)); err != nil {
		t.Fatalf("Revoke = %v", err)
	}
	storeSession(t, pool, sessionOf(user.ID(), id.New(), "unused", baseTime.Add(-2*time.Hour)))
	storeSession(t, pool, sessionOf(user.ID(), id.New(), "at the time", baseTime))

	for _, step := range []struct {
		name     string
		limit    int
		want     int
		wantLeft []string
	}{
		{name: "one at most", limit: 1, want: 1, wantLeft: []string{"unused", "spent", "at the time", "live"}},
		{name: "all of them", limit: 10, want: 2, wantLeft: []string{"at the time", "live"}},
		{name: "none left", limit: 10, wantLeft: []string{"at the time", "live"}},
	} {
		removed, err := sessions.RemoveExpired(t.Context(), baseTime, step.limit)
		if err != nil || removed != step.want {
			t.Errorf("%s: RemoveExpired = %d, %v; want %d, nil", step.name, removed, err, step.want)
		}
		if left := storedTokens(t, pool); !slices.Equal(left, step.wantLeft) {
			t.Errorf("%s: sessions = %q, want %q", step.name, left, step.wantLeft)
		}
	}
}

// RemoveExpired passes over an expired session that a request is changing, without waiting for it.
func TestSessionRepoRemoveExpiredConcurrently(t *testing.T) {
	pool := newPool(t)
	user := storeUser(t, pool, "ada@example.com")
	storeSession(t, pool, sessionOf(user.ID(), id.New(), "changing", baseTime.Add(-2*time.Hour)))
	storeSession(t, pool, sessionOf(user.ID(), id.New(), "idle", baseTime.Add(-time.Hour)))
	transaction, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("Begin = %v", err)
	}
	defer func() { _ = transaction.Rollback(context.Background()) }()
	if err := postgres.NewSessionRepo(transaction).Revoke(t.Context(), "changing", baseTime); err != nil {
		t.Fatalf("Revoke = %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	removed, err := postgres.NewSessionRepo(pool).RemoveExpired(ctx, baseTime, 10)

	if err != nil || removed != 1 {
		t.Errorf("RemoveExpired = %d, %v; want 1, nil", removed, err)
	}
	if left := storedTokens(t, pool); !slices.Equal(left, []string{"changing"}) {
		t.Errorf("sessions = %q, want the one being changed", left)
	}
}

// A rotation that has found its session when RemoveExpired removes it refuses the token as an unknown one.
func TestSessionRepoRotateDuringRemoveExpired(t *testing.T) {
	pool := newPool(t)
	user := storeUser(t, pool, "ada@example.com")
	storeSession(t, pool, sessionOf(user.ID(), id.New(), "a", baseTime.Add(-time.Hour)))

	removeErr, rotateErr := holdThenWait(t, pool,
		func(ctx context.Context, sessions *postgres.SessionRepo) error {
			if err := sessions.RevokeAll(ctx, user.ID(), baseTime); err != nil { // holds the user's row lock
				return err
			}
			_, err := sessions.RemoveExpired(ctx, baseTime, 10)
			return err
		},
		func(ctx context.Context, sessions *postgres.SessionRepo) error {
			_, err := sessions.Rotate(ctx, "a", successor("b"), baseTime, grace)
			return err
		})

	if removeErr != nil || !errors.Is(rotateErr, domain.ErrInvalidToken) {
		t.Errorf("RemoveExpired = %v, Rotate = %v; want nil, %v", removeErr, rotateErr, domain.ErrInvalidToken)
	}
	if left := storedTokens(t, pool); len(left) != 0 {
		t.Errorf("sessions = %q, want none", left)
	}
}

//go:build integration

package lease_test

import (
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/platform/lease"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const (
	name = "test.sweep"
	// ttl is the TTL of the tests' leases: far longer than one statement, short enough to wait out.
	ttl = time.Second
	// pastTTL is how long a step waits for a lease to expire: the TTL, and a margin for the steps' own time.
	pastTTL = ttl + 300*time.Millisecond
)

// tables returns the migration that creates the table leases with the layout the package documents.
func tables() fstest.MapFS {
	return fstest.MapFS{
		"20261210125934_platform_create_leases.sql": &fstest.MapFile{Data: []byte(`-- +goose Up
CREATE TABLE leases (
    name       text        PRIMARY KEY,
    holder     text        NOT NULL,
    token      bigint      NOT NULL,
    expires_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE leases;
`)},
	}
}

// fixture is a test's database and the Leases of each holder the test names.
type fixture struct {
	pool    *pgxpool.Pool
	holders map[string]*lease.Leases
}

func newFixture(t *testing.T) *fixture {
	return &fixture{
		pool:    testenv.Postgres(t, tables()),
		holders: map[string]*lease.Leases{},
	}
}

// leasesOf returns the Leases of holder, with the TTL ttl.
func (f *fixture) leasesOf(holder string) *lease.Leases {
	if _, ok := f.holders[holder]; !ok {
		f.holders[holder] = lease.New(f.pool, holder, ttl)
	}
	return f.holders[holder]
}

// step is one call of a test's script on the lease name.
type step func(t *testing.T, f *fixture)

// acquires returns a step in which holder acquires the lease and holds it with wantToken.
func acquires(holder string, wantToken int64) step {
	return func(t *testing.T, f *fixture) {
		t.Helper()
		token, held, err := f.leasesOf(holder).Acquire(t.Context(), name)
		if err != nil || !held || token != wantToken {
			t.Fatalf("Acquire by %s = %d, %t, %v; want %d, true, nil", holder, token, held, err, wantToken)
		}
	}
}

// refused returns a step in which holder's Acquire finds the lease held by another holder.
func refused(holder string) step {
	return func(t *testing.T, f *fixture) {
		t.Helper()
		token, held, err := f.leasesOf(holder).Acquire(t.Context(), name)
		if err != nil || held || token != 0 {
			t.Fatalf("Acquire by %s = %d, %t, %v; want 0, false, nil", holder, token, held, err)
		}
	}
}

// releases returns a step in which holder releases the lease with token.
func releases(holder string, token int64) step {
	return func(t *testing.T, f *fixture) {
		t.Helper()
		if err := f.leasesOf(holder).Release(t.Context(), name, token); err != nil {
			t.Fatalf("Release by %s = %v, want nil", holder, err)
		}
	}
}

// waits returns a step that waits d.
func waits(d time.Duration) step {
	return func(*testing.T, *fixture) { time.Sleep(d) }
}

// Acquire takes a lease that is free or expired, renews the caller's own, and refuses one another holder holds
// until it expires. A lease starts with token 1; a takeover by another holder raises the token by one, and a
// renewal keeps it while it extends the lease by the TTL from the renewal. Another holder's Release changes
// nothing.
func TestLeasesAcquire(t *testing.T) {
	tCases := []struct {
		name  string
		steps []step
	}{
		{
			name:  "a free lease is taken with token 1",
			steps: []step{acquires("a", 1)},
		},
		{
			name: "a lease another holder holds is refused before its TTL ends",
			steps: []step{
				acquires("a", 1),
				refused("b"),
				waits(ttl / 2),
				refused("b"),
			},
		},
		{
			name: "an expired lease is taken by another holder with a larger token",
			steps: []step{
				acquires("a", 1),
				refused("b"),
				waits(pastTTL),
				acquires("b", 2),
				refused("a"),
			},
		},
		{
			name: "a renewal keeps the token and extends the lease by the TTL from the renewal",
			steps: []step{
				acquires("a", 1),
				waits(ttl * 6 / 10),
				acquires("a", 1),
				waits(ttl * 6 / 10),
				refused("b"),
				waits(pastTTL),
				acquires("b", 2),
			},
		},
		{
			name: "a holder takes its own expired lease back with its token",
			steps: []step{
				acquires("a", 1),
				waits(pastTTL),
				acquires("a", 1),
				refused("b"),
			},
		},
		{
			name: "another holder's release changes nothing",
			steps: []step{
				acquires("a", 1),
				releases("b", 1),
				refused("b"),
				acquires("a", 1),
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)

			for _, take := range tc.steps {
				take(t, f)
			}
		})
	}
}

// Release lets the caller's lease expire at once, keeping its token, so another holder takes it without waiting
// and with a larger token, and the caller takes it back as a renewal. A release with an older token of the holder,
// or of a lease that does not exist, changes nothing.
func TestLeasesRelease(t *testing.T) {
	tCases := []struct {
		name  string
		steps []step
	}{
		{
			name: "the holder's release lets another holder take the lease at once with a larger token",
			steps: []step{
				acquires("a", 1),
				releases("a", 1),
				acquires("b", 2),
			},
		},
		{
			name: "a released lease is taken back by its holder with its token",
			steps: []step{
				acquires("a", 1),
				releases("a", 1),
				acquires("a", 1),
				refused("b"),
			},
		},
		{
			name: "a release with an older token of the holder changes nothing",
			steps: []step{
				acquires("a", 1),
				waits(pastTTL),
				acquires("b", 2),
				waits(pastTTL),
				acquires("a", 3),
				releases("a", 1),
				refused("b"),
			},
		},
		{
			name: "a release of a lease that does not exist creates none",
			steps: []step{
				releases("a", 1),
				acquires("b", 1),
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)

			for _, take := range tc.steps {
				take(t, f)
			}
		})
	}
}

// Package lease keeps leader leases in Postgres, so work that must run on one replica at a time, such as a
// scheduled job, runs on the replica holding its lease.
//
// A lease is a row of the table leases, named after the work it guards, with its holder, a token and an expiry.
// A holder takes a lease that does not exist or has expired, and keeps it by acquiring it again before it expires.
// Every takeover by another holder raises the token by one, so a later holder always has a larger token. Expiries
// are set and compared on the database's clock, so the replicas' clocks need not agree.
//
// A lease is advisory. A holder that stalls longer than the TTL, such as in a network partition, may still act
// for a moment after another holder has taken its lease, so work under a lease is idempotent and its writes are
// conditional: an overlap then changes nothing twice.
//
// A project that uses leases creates their table in a migration of its own, with this layout:
//
//	CREATE TABLE leases (
//	    name       text        PRIMARY KEY,
//	    holder     text        NOT NULL,
//	    token      bigint      NOT NULL,
//	    expires_at timestamptz NOT NULL
//	);
package lease

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

const (
	// acquireQuery inserts the lease, takes it over when it has expired, or renews it when the caller holds it;
	// it returns no row when another holder holds it.
	acquireQuery = `INSERT INTO leases (name, holder, token, expires_at)
VALUES ($1, $2, 1, now() + make_interval(secs => $3))
ON CONFLICT (name) DO UPDATE SET
    holder = excluded.holder,
    token = CASE WHEN leases.holder = excluded.holder THEN leases.token ELSE leases.token + 1 END,
    expires_at = excluded.expires_at
WHERE leases.holder = excluded.holder OR leases.expires_at <= now()
RETURNING token`
	releaseQuery = `UPDATE leases SET expires_at = least(expires_at, now())
WHERE name = $1 AND holder = $2 AND token = $3`
)

// Leases acquires and releases leases for one holder. It is safe for concurrent use.
type Leases struct {
	pool   *pgxpool.Pool
	holder string
	ttl    time.Duration
}

// New returns the Leases of holder in the table leases on pool, each lasting ttl after its last acquire. holder
// must be unique among the processes that share the table, as NewHolder's names are, and ttl positive, as
// LoadConfig ensures.
func New(pool *pgxpool.Pool, holder string, ttl time.Duration) *Leases {
	return &Leases{
		pool:   pool,
		holder: holder,
		ttl:    ttl,
	}
}

// NewHolder returns a holder name for the process: the host's name, a hyphen and 8 random hexadecimal characters.
// It returns an error when the host's name cannot be read.
func NewHolder() (string, error) {
	hostname, err := os.Hostname()
	if err != nil {
		return "", fmt.Errorf("lease holder: read the host name: %w", err)
	}

	var suffix [4]byte
	_, _ = rand.Read(suffix[:])
	return hostname + "-" + hex.EncodeToString(suffix[:]), nil
}

// TTL returns how long a lease lasts after its holder last acquired it.
func (l *Leases) TTL() time.Duration { return l.ttl }

// Acquire takes the lease name for the holder, or renews it when the holder holds it, in one statement, and
// returns its token with held true; the lease then expires the TTL after the statement ran. A lease that does not
// exist yet starts with token 1. One that another holder let expire or released is taken over with its token plus
// one. A renewal, also of the holder's own lease that expired or was released with no holder in between, keeps
// the token. A lease another holder holds is left as it is, and Acquire returns 0 and false. A failure, such as
// when ctx ends, is returned wrapped with errstack, with 0 and false.
func (l *Leases) Acquire(ctx context.Context, name string) (token int64, held bool, err error) {
	err = l.pool.QueryRow(ctx, acquireQuery, name, l.holder, l.ttl.Seconds()).Scan(&token)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, errstack.Wrap(err, "acquire lease")
	}
	return token, true, nil
}

// Release lets the lease name expire at once when the holder holds it with token, so another holder can take it
// without waiting for the TTL; the lease keeps its token, so the next holder's is larger. A lease another holder
// holds, or the holder's with another token, is left as it is, and so is a name with no lease: Release then returns
// nil. A failure is returned wrapped with errstack.
func (l *Leases) Release(ctx context.Context, name string, token int64) error {
	if _, err := l.pool.Exec(ctx, releaseQuery, name, l.holder, token); err != nil {
		return errstack.Wrap(err, "release lease")
	}
	return nil
}

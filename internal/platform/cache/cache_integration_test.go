//go:build integration

package cache_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cache"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

const (
	prefix = "catalog"
	key    = "product:p-1"
)

// product is a value the tests cache.
type product struct {
	ID    string `json:"id"`
	Price int64  `json:"price"`
}

// productFixture returns the product the tests cache.
func productFixture() product {
	return product{
		ID:    "p-1",
		Price: 1250,
	}
}

// Cache stores a value as JSON under <prefix>:<key> for its TTL. Get finds it until the TTL passes or Delete
// removes it, and reports a miss after that with no error. A TTL under a millisecond, a value that cannot be
// encoded and a stored value that does not decode are errors, and a closed client makes every call return an
// error rather than panic.
func TestCache(t *testing.T) {
	tCases := []struct {
		name           string
		value          any
		ttl            time.Duration
		wait           time.Duration
		corrupt        bool
		deleted        bool
		closed         bool
		wantSetErr     bool
		wantInvalidTTL bool
		wantFound      bool
		wantGetErr     bool
		wantDeleteErr  bool
	}{
		{
			name:      "a set value is found before its TTL",
			value:     productFixture(),
			ttl:       time.Minute,
			wantFound: true,
		},
		{
			name:  "a set value is missed once its TTL has passed",
			value: productFixture(),
			ttl:   50 * time.Millisecond,
			wait:  150 * time.Millisecond,
		},
		{
			name:    "a deleted value is missed",
			value:   productFixture(),
			ttl:     time.Minute,
			deleted: true,
		},
		{
			name:           "a zero TTL is refused and nothing is stored",
			value:          productFixture(),
			wantSetErr:     true,
			wantInvalidTTL: true,
		},
		{
			name:           "a negative TTL is refused and nothing is stored",
			value:          productFixture(),
			ttl:            -time.Second,
			wantSetErr:     true,
			wantInvalidTTL: true,
		},
		{
			name:           "a TTL under a millisecond is refused and nothing is stored",
			value:          productFixture(),
			ttl:            time.Microsecond,
			wantSetErr:     true,
			wantInvalidTTL: true,
		},
		{
			name:       "a value that cannot be encoded is refused and nothing is stored",
			value:      func() {},
			ttl:        time.Minute,
			wantSetErr: true,
		},
		{
			name:       "a stored value that does not decode is an error",
			value:      productFixture(),
			ttl:        time.Minute,
			corrupt:    true,
			wantGetErr: true,
		},
		{
			name:          "a closed client returns errors instead of panicking",
			value:         productFixture(),
			ttl:           time.Minute,
			closed:        true,
			deleted:       true,
			wantSetErr:    true,
			wantGetErr:    true,
			wantDeleteErr: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			client := testenv.Redis(t)
			c := cache.New(client, prefix)
			if tc.closed {
				_ = client.Close()
			}

			err := c.Set(t.Context(), key, tc.value, tc.ttl)

			if (err != nil) != tc.wantSetErr {
				t.Fatalf("Set = %v, want an error %t", err, tc.wantSetErr)
			}
			if tc.wantInvalidTTL && !errors.Is(err, cache.ErrInvalidTTL) {
				t.Errorf("Set = %v, want %v", err, cache.ErrInvalidTTL)
			}
			if tc.closed && !errors.Is(err, goredis.ErrClosed) {
				t.Errorf("Set = %v, want %v", err, goredis.ErrClosed)
			}
			if !tc.closed {
				checkStored(t, client, tc.value, tc.ttl, !tc.wantSetErr)
			}
			if tc.corrupt {
				if err := client.Set(t.Context(), prefix+":"+key, "{not json", time.Minute).Err(); err != nil {
					t.Fatalf("Set the corrupt value = %v", err)
				}
			}
			time.Sleep(tc.wait)
			if tc.deleted {
				err := c.Delete(t.Context(), key, "product:unknown")
				if (err != nil) != tc.wantDeleteErr {
					t.Fatalf("Delete = %v, want an error %t", err, tc.wantDeleteErr)
				}
				if tc.closed && !errors.Is(err, goredis.ErrClosed) {
					t.Errorf("Delete = %v, want %v", err, goredis.ErrClosed)
				}
			}

			var got product
			found, err := c.Get(t.Context(), key, &got)

			if found != tc.wantFound || (err != nil) != tc.wantGetErr {
				t.Fatalf("Get = %t, %v; want %t and an error %t", found, err, tc.wantFound, tc.wantGetErr)
			}
			if tc.closed && !errors.Is(err, goredis.ErrClosed) {
				t.Errorf("Get = %v, want %v", err, goredis.ErrClosed)
			}
			if found && got != productFixture() {
				t.Errorf("Get value = %+v, want %+v", got, productFixture())
			}
		})
	}
}

// Delete with no keys sends nothing to Redis and succeeds.
func TestCacheDelete(t *testing.T) {
	tCases := []struct {
		name   string
		closed bool
	}{
		{name: "no keys on an open client succeed"},
		{name: "no keys on a closed client succeed, since nothing is sent", closed: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			client := testenv.Redis(t)
			c := cache.New(client, prefix)
			if tc.closed {
				_ = client.Close()
			}

			err := c.Delete(t.Context())

			if err != nil {
				t.Errorf("Delete() = %v, want nil", err)
			}
		})
	}
}

// checkStored checks that Redis holds value's JSON under the prefixed key with a TTL of at most ttl when stored
// is true, and nothing under it otherwise.
func checkStored(t *testing.T, client *goredis.Client, value any, ttl time.Duration, stored bool) {
	t.Helper()
	raw, err := client.Get(t.Context(), prefix+":"+key).Bytes()
	if !stored {
		if !errors.Is(err, goredis.Nil) {
			t.Errorf("GET %s:%s = %q, %v; want nothing stored", prefix, key, raw, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("GET %s:%s = %v, want the stored value", prefix, key, err)
	}
	want, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("Marshal = %v", err)
	}
	if string(raw) != string(want) {
		t.Errorf("GET %s:%s = %s, want %s", prefix, key, raw, want)
	}
	left, err := client.PTTL(t.Context(), prefix+":"+key).Result()
	if err != nil || left <= 0 || left > ttl {
		t.Errorf("PTTL %s:%s = %v, %v; want more than 0 and at most %v", prefix, key, left, err, ttl)
	}
}

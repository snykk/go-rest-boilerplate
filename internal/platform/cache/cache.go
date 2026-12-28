// Package cache keeps JSON values in Redis for a time to live, each under the key <prefix>:<key>. A lookup tells
// a miss apart from a failure, and a Redis that is down makes each call return an error, so a caller can serve a
// value from its source instead.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// ErrInvalidTTL reports a time to live under a millisecond, the shortest Redis keeps.
var ErrInvalidTTL = errors.New("cache: TTL must be a millisecond or more")

// Cache stores JSON values under one prefix of a Redis database. It is safe for concurrent use.
type Cache struct {
	client *goredis.Client
	prefix string
}

// New returns a Cache that stores its values through client, each under the key <prefix>:<key>.
func New(client *goredis.Client, prefix string) *Cache {
	return &Cache{
		client: client,
		prefix: prefix,
	}
}

// Get decodes the JSON value stored under key into dest, which must be a non-nil pointer, and returns true. It
// returns false and a nil error when no value is stored under key, or its time to live has passed. It returns
// false and an error, wrapped with errstack, when Redis fails, ctx ends first, or the stored value does not
// decode into dest, in which case dest may hold part of it.
func (c *Cache) Get(ctx context.Context, key string, dest any) (bool, error) {
	raw, err := c.client.Get(ctx, c.key(key)).Bytes()
	if errors.Is(err, goredis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, errstack.Wrap(err, "get cache entry")
	}

	if err := json.Unmarshal(raw, dest); err != nil {
		return false, errstack.Wrap(err, "decode cache entry")
	}
	return true, nil
}

// Set stores value, encoded as JSON, under key for ttl, replacing any value stored there and its time to live.
// It returns ErrInvalidTTL for a ttl under a millisecond, and an error wrapped with errstack when value cannot be
// encoded, Redis fails or ctx ends first; nothing is stored in the first two cases.
func (c *Cache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	if ttl < time.Millisecond {
		return ErrInvalidTTL
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return errstack.Wrap(err, "encode cache entry")
	}

	if err := c.client.Set(ctx, c.key(key), raw, ttl).Err(); err != nil {
		return errstack.Wrap(err, "set cache entry")
	}
	return nil
}

// Delete removes the values stored under keys; a key with no value is skipped. With no keys it does nothing. It
// returns an error, wrapped with errstack, when Redis fails or ctx ends first; the values may have been removed
// even then.
func (c *Cache) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}

	prefixed := make([]string, len(keys))
	for i, key := range keys {
		prefixed[i] = c.key(key)
	}
	if err := c.client.Del(ctx, prefixed...).Err(); err != nil {
		return errstack.Wrap(err, "delete cache entries")
	}
	return nil
}

// key returns the Redis key of the cache's key.
func (c *Cache) key(key string) string {
	return c.prefix + ":" + key
}

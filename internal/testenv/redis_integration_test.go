//go:build integration

package testenv_test

import (
	"errors"
	"testing"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/testenv"
)

// Redis gives each test a database of its own, so a test does not see the keys of another that holds its
// database at the same time, and flushes that database when the test ends without touching the other's.
func TestRedis(t *testing.T) {
	outer := testenv.Redis(t)
	if err := outer.Set(t.Context(), "key", "outer", 0).Err(); err != nil {
		t.Fatalf("Set = %v", err)
	}
	var inner *goredis.Options

	t.Run("a test running meanwhile does not see the key", func(t *testing.T) {
		client := testenv.Redis(t)
		if got, err := client.Get(t.Context(), "key").Result(); !errors.Is(err, goredis.Nil) {
			t.Errorf("Get(key) = %q, %v; want redis.Nil", got, err)
		}
		if err := client.Set(t.Context(), "key", "inner", 0).Err(); err != nil {
			t.Fatalf("Set = %v", err)
		}
		inner = client.Options()
	})
	if inner == nil {
		t.Fatal("the subtest recorded no database")
	}

	client := goredis.NewClient(&goredis.Options{
		Addr: inner.Addr,
		DB:   inner.DB,
	})
	defer func() { _ = client.Close() }()
	if size, err := client.DBSize(t.Context()).Result(); err != nil || size != 0 {
		t.Errorf("DBSize of the ended subtest's database = %d, %v; want 0", size, err)
	}
	if got, err := outer.Get(t.Context(), "key").Result(); err != nil || got != "outer" {
		t.Errorf("Get(key) after the subtest ended = %q, %v; want %q", got, err, "outer")
	}
}

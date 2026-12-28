//go:build integration

package testenv

import (
	"context"
	"log"
	"strconv"
	"sync"
	"testing"

	goredis "github.com/redis/go-redis/v9"
	"github.com/testcontainers/testcontainers-go"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
)

// redisDatabases is the number of databases the Redis container serves, and so the most tests of one binary
// that hold a Redis database at the same time.
const redisDatabases = 1024

var (
	redisOnce      sync.Once
	redisContainer *tcredis.RedisContainer
	redisAddr      string
	redisErr       error
	redisFree      chan int
)

// Redis returns a client on a database of the test's own inside the test binary's shared Redis container, which
// the first call starts. The database is empty when the test gets it; when the test ends, Redis closes the client
// and flushes the database. A test may close the client itself, such as to stand for a Redis that is down. Redis
// fails the test when the container does not start, or when every one of its 1024 databases is held by a test
// still running.
func Redis(t *testing.T) *goredis.Client {
	t.Helper()
	redisOnce.Do(startRedis)
	if redisErr != nil {
		t.Fatalf("testenv: start redis: %v", redisErr)
	}

	var database int
	select {
	case database = <-redisFree:
	default:
		t.Fatalf("testenv: all %d redis databases are held by running tests", redisDatabases)
	}
	t.Cleanup(func() { releaseRedis(t, database) })

	client := goredis.NewClient(&goredis.Options{
		Addr: redisAddr,
		DB:   database,
	})
	t.Cleanup(func() { _ = client.Close() })
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Fatalf("testenv: ping redis database %d: %v", database, err)
	}
	return client
}

func startRedis() {
	ctx := context.Background()
	redisContainer, redisErr = tcredis.Run(ctx, "redis:8-alpine",
		testcontainers.WithCmd("redis-server", "--databases", strconv.Itoa(redisDatabases)))
	if redisErr != nil {
		return
	}
	if redisAddr, redisErr = redisContainer.Endpoint(ctx, ""); redisErr != nil {
		return
	}

	redisFree = make(chan int, redisDatabases)
	for database := range redisDatabases {
		redisFree <- database
	}
}

// releaseRedis flushes database and frees it for another test. A database that cannot be flushed is not freed.
func releaseRedis(t *testing.T, database int) {
	client := goredis.NewClient(&goredis.Options{
		Addr: redisAddr,
		DB:   database,
	})
	defer func() { _ = client.Close() }()

	if err := client.FlushDB(context.Background()).Err(); err != nil {
		t.Errorf("testenv: flush redis database %d: %v", database, err)
		return
	}
	redisFree <- database
}

func stopRedis() {
	if redisContainer == nil {
		return
	}
	if err := testcontainers.TerminateContainer(redisContainer); err != nil {
		log.Printf("testenv: terminate the redis container: %v", err)
	}
}

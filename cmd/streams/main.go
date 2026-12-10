// Command streams runs the operator's tasks on the Redis streams that carry events between modules.
//
// Usage:
//
//	streams replay-dead -stream <name> -id <entry>
//
// replay-dead moves the entry <entry> of the dead letter stream <name>.dead back to the stream <name> as the
// original event: with its fields event_id, type, payload, at and traceparent, and without error, group, consumer,
// deliveries and original_id, which the dead letter added. It deletes the entry from the dead letter stream at the
// same time, and prints the ID of the new entry. Every consumer group of <name> receives it again, so the groups
// that handled its event before ignore it as a duplicate, and the one it failed in handles it again. It reads
// REDIS_* from the environment or ./.env, and exits with status 1, the error on stderr, when it fails.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	metricnoop "go.opentelemetry.io/otel/metric/noop"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/redis"
)

const usage = "usage: streams replay-dead -stream <name> -id <entry>"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run runs the subcommand args[0] with the flags after it, and writes what it did to out.
func run(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] != "replay-dead" {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet("replay-dead", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	name := flags.String("stream", "", "the stream whose dead letter stream holds the entry")
	entryID := flags.String("id", "", "the ID of the entry in the dead letter stream")
	if err := flags.Parse(args[1:]); err != nil || *name == "" || *entryID == "" || flags.NArg() > 0 {
		return errors.New(usage)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	source, err := config.LoadSource()
	if err != nil {
		return err
	}
	settings, err := redis.LoadConfig(source)
	if err != nil {
		return err
	}

	client, err := redis.Open(ctx, settings, slog.New(slog.NewTextHandler(os.Stderr, nil)),
		tracenoop.NewTracerProvider(), metricnoop.NewMeterProvider())
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()

	replayedID, err := replayDead(ctx, client, *name, *entryID)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "replayed %s as %s in %s\n", *entryID, replayedID, *name)
	return err
}

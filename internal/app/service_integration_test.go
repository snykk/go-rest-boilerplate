//go:build integration

package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
)

// run runs component beside the test until the returned stop is called, which waits for it and fails the test when it
// returned an error. The test's end stops it too.
func run(t *testing.T, component lifecycle.Component) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- component.Run(ctx) }()
	stopped := false
	stop = func() {
		t.Helper()
		if stopped {
			return
		}
		stopped = true
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run = %v, want nil", err)
		}
	}
	t.Cleanup(stop)
	return stop
}

// eventually fails the test unless holds becomes true within 10 seconds.
func eventually(t *testing.T, want string, holds func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !holds(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("after 10s, want %s", want)
		}
	}
}

// job returns the scheduled job name.
func (f *fixture) job(t *testing.T, name string) cron.Job {
	t.Helper()
	for _, job := range f.service.Jobs() {
		if job.Name == name {
			return job
		}
	}
	t.Fatalf("no job is named %s", name)
	return cron.Job{}
}

// runJob runs the scheduled job name once.
func (f *fixture) runJob(t *testing.T, name string) {
	t.Helper()
	if err := f.job(t, name).Run(t.Context()); err != nil {
		t.Fatalf("%s = %v, want nil", name, err)
	}
}

// Cron takes the lease of every module's job, and gives them up when it stops, so another replica takes them at once.
func TestServiceCron(t *testing.T) {
	f := newFixture(t)
	leases := func() []string {
		t.Helper()
		rows, err := f.deps.Pool.Query(t.Context(), `SELECT name FROM leases WHERE expires_at > now() ORDER BY name`)
		if err != nil {
			t.Fatalf("select leases = %v, want nil", err)
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatalf("select leases = %v, want nil", err)
		}
		return names
	}
	want := []string{
		"cart.cleanup", "inventory.release-expired", "notification.stock-alerts", "order.expire", "payment.reconcile",
		"voucher.release-expired",
	}

	stop := run(t, f.service.Cron())
	eventually(t, "a lease for every job", func() bool { return slices.Equal(leases(), want) })
	stop()

	if held := leases(); len(held) != 0 {
		t.Errorf("leases after Cron stopped = %v, want none", held)
	}
}

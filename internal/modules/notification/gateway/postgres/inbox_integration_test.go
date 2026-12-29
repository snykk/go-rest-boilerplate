//go:build integration

package postgres_test

import (
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

// An event is handled once it is recorded, which may happen twice, and another event is not.
func TestInbox(t *testing.T) {
	inbox := postgres.NewInbox(testenv.Postgres(t, migrations.FS))
	event, other := id.New(), id.New()
	wantHandled := func(step, eventID string, want bool) {
		t.Helper()
		if handled, err := inbox.Handled(t.Context(), eventID); handled != want || err != nil {
			t.Errorf("%s: Handled = %t, %v, want %t, nil", step, handled, err, want)
		}
	}

	wantHandled("a new event", event, false)
	for range 2 {
		if err := inbox.Record(t.Context(), event); err != nil {
			t.Fatalf("Record = %v, want nil", err)
		}
	}

	wantHandled("a recorded event", event, true)
	wantHandled("another event", other, false)
	if _, err := inbox.Handled(t.Context(), "event-1"); err == nil {
		t.Error("Handled of an ID that is no UUID = nil, want an error")
	}
	if err := inbox.Record(t.Context(), "event-1"); err == nil {
		t.Error("Record of an ID that is no UUID = nil, want an error")
	}
}

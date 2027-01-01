//go:build integration

package postgres_test

import (
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

var baseTime = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC) // whole seconds: Postgres keeps microseconds

// addAlert stores an alert of a new account for the product, created at createdAt, and returns it.
func addAlert(t *testing.T, repo *postgres.AlertRepo, productID string, createdAt time.Time) domain.Alert {
	t.Helper()
	alert := domain.Alert{AccountID: id.New(), ProductID: productID, CreatedAt: createdAt}
	if err := repo.Create(t.Context(), alert); err != nil {
		t.Fatalf("Create = %v, want nil", err)
	}
	return alert
}

// markDue makes the alerts of the product due as of availableAt.
func markDue(t *testing.T, repo *postgres.AlertRepo, productID string, availableAt time.Time) {
	t.Helper()
	if err := repo.MarkDue(t.Context(), productID, availableAt); err != nil {
		t.Fatalf("MarkDue = %v, want nil", err)
	}
}

// An alert is claimed once its product became available after the alert was set, again when its next try has come, and
// no more once it is removed. An event that comes again makes neither it due earlier nor a later alert due.
func TestAlertRepo(t *testing.T) {
	repo := postgres.NewAlertRepo(testenv.Postgres(t, migrations.FS))
	mug, bowl := id.New(), id.New()
	first := addAlert(t, repo, mug, baseTime)
	again := first
	again.CreatedAt = baseTime.Add(3 * time.Hour)
	if err := repo.Create(t.Context(), again); err != nil {
		t.Fatalf("Create again = %v, want nil", err)
	}
	addAlert(t, repo, bowl, baseTime)
	wantClaimed := func(step string, now, retryAt time.Time, want ...domain.Alert) {
		t.Helper()
		if got, err := repo.Claim(t.Context(), now, retryAt, 10); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: Claim = %+v, %v, want %+v", step, got, err, want)
		}
	}
	restocked := baseTime.Add(time.Hour)
	first.AvailableAt = restocked
	retryAt := restocked.Add(5 * time.Minute)

	wantClaimed("before the restock", restocked, retryAt)
	markDue(t, repo, mug, restocked)
	addAlert(t, repo, mug, restocked.Add(time.Second))
	wantClaimed("after the restock", restocked, retryAt, first)
	markDue(t, repo, mug, restocked)
	wantClaimed("after the event came again", retryAt.Add(-time.Second), retryAt)
	wantClaimed("at the next try", retryAt, retryAt.Add(5*time.Minute), first)

	for range 2 {
		if err := repo.Delete(t.Context(), first.AccountID, mug); err != nil {
			t.Errorf("Delete = %v, want nil", err)
		}
	}
	wantClaimed("after the removal", restocked.Add(time.Hour), restocked.Add(2*time.Hour))
}

// A claim returns no more than its limit, the longest due first, and claims made at once share no alert.
func TestAlertRepoClaim(t *testing.T) {
	const claims, limit = 5, 3
	repo := postgres.NewAlertRepo(testenv.Postgres(t, migrations.FS))
	var longest domain.Alert
	for i := range claims*limit + 2 {
		longest = addAlert(t, repo, id.New(), baseTime)
		longest.AvailableAt = baseTime.Add(time.Hour - time.Duration(i)*time.Minute)
		markDue(t, repo, longest.ProductID, longest.AvailableAt)
	}
	now := baseTime.Add(time.Hour)
	if got, err := repo.Claim(t.Context(), now, now.Add(time.Hour), 1); err != nil || !slices.Equal(got, []domain.Alert{longest}) {
		t.Errorf("Claim of one = %+v, %v, want %+v", got, err, longest)
	}

	claimed := make([][]domain.Alert, claims)
	var claiming sync.WaitGroup
	for i := range claimed {
		claiming.Go(func() {
			var err error
			if claimed[i], err = repo.Claim(t.Context(), now, now.Add(time.Hour), limit); err != nil {
				t.Errorf("Claim = %v, want nil", err)
			}
		})
	}
	claiming.Wait()

	accounts := map[string]bool{}
	for _, batch := range claimed {
		if len(batch) != limit {
			t.Errorf("Claim = %d alerts, want %d", len(batch), limit)
		}
		if !slices.IsSortedFunc(batch, func(a, b domain.Alert) int { return a.AvailableAt.Compare(b.AvailableAt) }) {
			t.Errorf("Claim = %+v, want the longest due first", batch)
		}
		for _, alert := range batch {
			accounts[alert.AccountID] = true
		}
	}
	if len(accounts) != claims*limit {
		t.Errorf("claimed alerts of %d accounts, want %d", len(accounts), claims*limit)
	}
	if rest, err := repo.Claim(t.Context(), now, now.Add(time.Hour), limit); err != nil || len(rest) != 1 {
		t.Errorf("Claim of the rest = %+v, %v, want one", rest, err)
	}
}

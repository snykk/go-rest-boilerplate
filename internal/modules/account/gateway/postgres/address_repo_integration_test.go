//go:build integration

package postgres_test

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// newAddress is an address of the user in city, created at createdAt and not stored.
func newAddress(userID, city string, createdAt time.Time) *domain.Address {
	return domain.RestoreAddress(domain.AddressStored{
		ID:     id.New(),
		UserID: userID,
		Details: domain.AddressDetails{
			Recipient:  "Ada Lovelace",
			Phone:      "+62 812 0000 0000",
			Street:     "Jl. Sudirman 1",
			City:       city,
			PostalCode: "10110",
			Note:       "Ring twice",
		},
		CreatedAt: createdAt,
		UpdatedAt: createdAt,
	})
}

// AddressRepo stores a user's addresses and gives them back as they were stored, oldest first, replaces their
// details and removes them. To another user, and under an ID that is unknown or malformed, an address does not
// exist.
func TestAddressRepo(t *testing.T) {
	pool := newPool(t)
	owner, other := storeUser(t, pool, "ada@example.com"), storeUser(t, pool, "bob@example.com")
	repo := postgres.NewAddressRepo(pool)
	second := newAddress(owner.ID(), "Bandung", baseTime.Add(time.Minute))
	first := newAddress(owner.ID(), "Jakarta", baseTime)
	for _, address := range []*domain.Address{second, first} {
		if err := repo.Create(t.Context(), address); err != nil {
			t.Fatalf("Create = %v", err)
		}
	}

	if got, err := repo.ByID(t.Context(), owner.ID(), first.ID()); err != nil || !reflect.DeepEqual(got, first) {
		t.Errorf("ByID = %+v, %v, want %+v", got, err, first)
	}
	if got, err := repo.List(t.Context(), owner.ID()); err != nil ||
		!reflect.DeepEqual(got, []domain.Address{*first, *second}) {
		t.Errorf("List = %+v, %v, want the first and the second", got, err)
	}

	toSurabaya := func(address *domain.Address) error {
		details := address.Details()
		details.City = "Surabaya"
		return address.Change(details, later)
	}
	changed := first.Stored()
	changed.Details.City, changed.UpdatedAt = "Surabaya", later
	if got, err := repo.Update(t.Context(), owner.ID(), first.ID(), toSurabaya); err != nil || got.Stored() != changed {
		t.Errorf("Update = %+v, %v, want %+v", got, err, changed)
	}
	refuse := func(*domain.Address) error { return domain.ErrInvalidCity }
	if _, err := repo.Update(t.Context(), owner.ID(), first.ID(), refuse); !errors.Is(err, domain.ErrInvalidCity) {
		t.Errorf("Update with a refused change = %v, want %v", err, domain.ErrInvalidCity)
	}
	if got, err := repo.ByID(t.Context(), owner.ID(), first.ID()); err != nil || got.Stored() != changed {
		t.Errorf("ByID after the updates = %+v, %v, want %+v", got, err, changed)
	}

	strangers := []struct {
		userID    string
		addressID string
	}{
		{userID: other.ID(), addressID: first.ID()},
		{userID: owner.ID(), addressID: id.New()},
		{userID: owner.ID(), addressID: "not-a-uuid"},
	}
	for _, stranger := range strangers {
		if _, err := repo.ByID(t.Context(), stranger.userID, stranger.addressID); !errors.Is(err, domain.ErrAddressNotFound) {
			t.Errorf("ByID(%+v) = %v, want %v", stranger, err, domain.ErrAddressNotFound)
		}
		_, err := repo.Update(t.Context(), stranger.userID, stranger.addressID, toSurabaya)
		if !errors.Is(err, domain.ErrAddressNotFound) {
			t.Errorf("Update(%+v) = %v, want %v", stranger, err, domain.ErrAddressNotFound)
		}
		if err := repo.Delete(t.Context(), stranger.userID, stranger.addressID); !errors.Is(err, domain.ErrAddressNotFound) {
			t.Errorf("Delete(%+v) = %v, want %v", stranger, err, domain.ErrAddressNotFound)
		}
	}

	if err := repo.Delete(t.Context(), owner.ID(), first.ID()); err != nil {
		t.Errorf("Delete = %v, want nil", err)
	}
	if got, err := repo.List(t.Context(), owner.ID()); err != nil || !reflect.DeepEqual(got, []domain.Address{*second}) {
		t.Errorf("List after Delete = %+v, %v, want the second", got, err)
	}
}

// Of the addresses created for one user at the same time, Create stores domain.MaxAddresses and refuses the rest
// with domain.ErrAddressLimit, which carries no stack. Another user keeps their own count.
func TestAddressRepoCreateLimit(t *testing.T) {
	const creations = domain.MaxAddresses + 5
	pool := newPool(t)
	owner, other := storeUser(t, pool, "ada@example.com"), storeUser(t, pool, "bob@example.com")
	repo := postgres.NewAddressRepo(pool)

	failures := make([]error, creations)
	var creating sync.WaitGroup
	for i := range creations {
		creating.Go(func() { failures[i] = repo.Create(t.Context(), newAddress(owner.ID(), "Jakarta", baseTime)) })
	}
	creating.Wait()

	refused := 0
	for _, err := range failures {
		if err == nil {
			continue
		}
		refused++
		if !errors.Is(err, domain.ErrAddressLimit) || errstack.Frames(err) != nil {
			t.Errorf("Create = %v with stack %v, want %v without one", err, errstack.Frames(err), domain.ErrAddressLimit)
		}
	}
	if want := creations - domain.MaxAddresses; refused != want {
		t.Errorf("refused creations = %d, want %d", refused, want)
	}
	if stored, err := repo.List(t.Context(), owner.ID()); err != nil || len(stored) != domain.MaxAddresses {
		t.Errorf("List = %d addresses, %v, want %d", len(stored), err, domain.MaxAddresses)
	}
	if err := repo.Create(t.Context(), newAddress(other.ID(), "Jakarta", baseTime)); err != nil {
		t.Errorf("Create for another user = %v, want nil", err)
	}
}

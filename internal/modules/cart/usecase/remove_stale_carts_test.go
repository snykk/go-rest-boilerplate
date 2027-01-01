package usecase_test

import (
	"errors"
	"testing"

	"go.uber.org/mock/gomock"
)

// RemoveStaleCarts removes the carts last changed a TTL ago or before, a thousand at most, and returns the store's
// error.
func TestRemoveStaleCarts(t *testing.T) {
	for _, want := range []struct {
		removed int
		err     error
	}{{removed: 3}, {err: errStoreDown}} {
		f := newFixture(t)
		f.carts.EXPECT().RemoveStale(gomock.Any(), baseTime.Add(-ttl), 1000).Return(want.removed, want.err)

		got, err := f.useCases.RemoveStaleCarts(t.Context())

		if got != want.removed || !errors.Is(err, want.err) {
			t.Errorf("RemoveStaleCarts = %d, %v, want %d, %v", got, err, want.removed, want.err)
		}
	}
}

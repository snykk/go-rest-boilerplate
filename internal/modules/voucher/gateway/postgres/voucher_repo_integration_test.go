//go:build integration

package postgres_test

import (
	"errors"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// A voucher reads back as it was stored. A code belongs to one voucher, and an unknown one is not found.
func TestVoucherRepo(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewVoucherRepo(pool)
	stored := addVoucher(t, pool, "WELCOME10", 100, 2, baseTime)

	got, err := repo.ByCode(t.Context(), "WELCOME10")
	if err != nil {
		t.Fatalf("ByCode = %v, want nil", err)
	}
	if got.Stored() != stored.Stored() {
		t.Errorf("ByCode = %+v, want %+v", got.Stored(), stored.Stored())
	}

	again := stored.Stored()
	again.ID = id.New()
	if err := repo.Create(t.Context(), domain.RestoreVoucher(again)); !errors.Is(err, domain.ErrCodeTaken) {
		t.Errorf("Create with a code in use = %v, want %v", err, domain.ErrCodeTaken)
	}
	if _, err := repo.ByCode(t.Context(), "UNKNOWN"); !errors.Is(err, domain.ErrVoucherNotFound) {
		t.Errorf("ByCode of an unknown code = %v, want %v", err, domain.ErrVoucherNotFound)
	}
}

// List returns a page of vouchers, newest first, with the number of all.
func TestVoucherRepoList(t *testing.T) {
	pool := newPool(t)
	repo := postgres.NewVoucherRepo(pool)
	for i, code := range []string{"OLDEST", "MIDDLE", "NEWEST"} {
		addVoucher(t, pool, code, 1, 1, baseTime.Add(time.Duration(i)*time.Hour))
	}

	for _, step := range []struct {
		limit  int
		offset int
		want   []string
	}{
		{limit: 2, want: []string{"NEWEST", "MIDDLE"}},
		{limit: 2, offset: 2, want: []string{"OLDEST"}},
		{limit: 2, offset: 4},
	} {
		vouchers, total, err := repo.List(t.Context(), step.limit, step.offset)
		if err != nil || total != 3 || len(vouchers) != len(step.want) {
			t.Fatalf("List(%d, %d) = %d vouchers of %d, %v, want %d of 3",
				step.limit, step.offset, len(vouchers), total, err, len(step.want))
		}
		for i, voucher := range vouchers {
			if got := voucher.Terms().Code; got != step.want[i] {
				t.Errorf("List(%d, %d)[%d] = %s, want %s", step.limit, step.offset, i, got, step.want[i])
			}
		}
	}
}

//go:build integration

package postgres_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/review/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review/gateway/postgres"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

var baseTime = time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC) // whole seconds: Postgres keeps microseconds

// newReview is a review of the product by an account of its own, written at at.
func newReview(t *testing.T, productID string, at time.Time) *domain.Review {
	t.Helper()
	review, err := domain.NewReview(domain.Draft{
		ID:        id.New(),
		ProductID: productID,
		AccountID: id.New(),
		Author:    "Ada Lovelace",
		Rating:    5,
		Body:      "Holds tea.",
	}, at)
	if err != nil {
		t.Fatalf("NewReview = %v, want nil", err)
	}
	return review
}

// List returns the reviews of the product alone, as they were stored, newest first and page by page.
func TestReviewRepoList(t *testing.T) {
	repo, productID := postgres.NewReviewRepo(testenv.Postgres(t, migrations.FS)), id.New()
	oldest := newReview(t, productID, baseTime)
	middle := newReview(t, productID, baseTime.Add(time.Second))
	newest := newReview(t, productID, baseTime.Add(2*time.Second))
	for _, review := range []*domain.Review{middle, newest, oldest, newReview(t, id.New(), baseTime)} {
		if err := repo.Create(t.Context(), review); err != nil {
			t.Fatalf("Create = %v, want nil", err)
		}
	}

	for _, tc := range []struct {
		name   string
		limit  int
		offset int
		want   []domain.Review
	}{
		{name: "the first page", limit: 2, want: []domain.Review{*newest, *middle}},
		{name: "the last page", limit: 2, offset: 2, want: []domain.Review{*oldest}},
		{name: "past the last page", limit: 2, offset: 4},
	} {
		got, total, err := repo.List(t.Context(), productID, tc.limit, tc.offset)
		if err != nil || total != 3 || !slices.Equal(got, tc.want) {
			t.Errorf("%s: List = %+v of %d, %v, want %+v of 3", tc.name, got, total, err, tc.want)
		}
	}
}

// Of two reviews of a product that an account sends at once, one is stored and the other exists already. The account
// can still review another product.
func TestReviewRepoCreateTwice(t *testing.T) {
	repo := postgres.NewReviewRepo(testenv.Postgres(t, migrations.FS))
	first := newReview(t, id.New(), baseTime)
	second := *first
	second.ID = id.New()
	results := make(chan error, 2)
	for _, review := range []*domain.Review{first, &second} {
		go func() { results <- repo.Create(t.Context(), review) }()
	}

	stored := 0
	for range 2 {
		switch err := <-results; {
		case err == nil:
			stored++
		case !errors.Is(err, domain.ErrReviewExists):
			t.Errorf("Create = %v, want nil or %v", err, domain.ErrReviewExists)
		}
	}
	if stored != 1 {
		t.Errorf("reviews stored = %d, want 1", stored)
	}
	another := *first
	another.ID, another.ProductID = id.New(), id.New()
	if err := repo.Create(t.Context(), &another); err != nil {
		t.Errorf("Create for another product = %v, want nil", err)
	}
}

// Package usecase runs the report use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
)

//go:generate go tool mockgen -source=ports.go -destination=ports_mock_test.go -package=usecase_test

// SalesRepository stores the sales of each day.
type SalesRepository interface {
	// Add adds the orders and the amounts of sales to those of its day and currency, in one step that concurrent
	// additions wait for.
	Add(ctx context.Context, sales domain.DailySales) error
	// Between returns the days of the period that have sales or refunds, by day and then by currency.
	Between(ctx context.Context, period domain.Period) ([]domain.DailySales, error)
}

// Inbox remembers the events the module has handled.
type Inbox interface {
	// Seen records the event with the given ID and reports whether it was recorded before.
	Seen(ctx context.Context, eventID string) (bool, error)
}

// UnitOfWork runs writes that succeed or fail together.
type UnitOfWork interface {
	// Do calls work with repositories that share one transaction. It commits when work returns nil, and rolls back and
	// returns work's error when it does not.
	Do(ctx context.Context, work func(repositories Repositories) error) error
}

// Repositories are the repositories of one unit of work.
type Repositories struct {
	Sales SalesRepository
	Inbox Inbox
}

// Clock tells the current time.
type Clock interface {
	Now() time.Time
}

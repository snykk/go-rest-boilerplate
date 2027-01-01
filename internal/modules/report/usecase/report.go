package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
)

// ReportDeps are the ports a ReportUsecase works with.
type ReportDeps struct {
	Sales SalesRepository
	Unit  UnitOfWork
	Clock Clock
}

// ReportUsecase runs the use cases on the sales report. It is safe for concurrent use when its ports are.
type ReportUsecase struct {
	deps ReportDeps
}

// NewReportUsecase returns a ReportUsecase working with deps.
func NewReportUsecase(deps ReportDeps) *ReportUsecase {
	return &ReportUsecase{deps: deps}
}

// Entry is money that came in or went back, as an event tells of it.
type Entry struct {
	// EventID identifies the event: handled again, it changes nothing.
	EventID string
	// At is when it happened. The report counts it on that day in UTC.
	At time.Time
	// Amount is in the minor unit of Currency.
	Amount   int64
	Currency string
}

// add adds sales to the report unless the event was handled before, and remembers the event, both or neither.
func (u *ReportUsecase) add(ctx context.Context, eventID string, sales domain.DailySales) error {
	return u.deps.Unit.Do(ctx, func(repositories Repositories) error {
		seen, err := repositories.Inbox.Seen(ctx, eventID)
		if err != nil || seen {
			return err
		}
		return repositories.Sales.Add(ctx, sales)
	})
}

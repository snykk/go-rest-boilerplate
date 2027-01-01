package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
)

// SalesReport is what the store sold and gave back in a period. A day without either is not among Days.
type SalesReport struct {
	Period domain.Period
	Days   []domain.DailySales
	Totals []domain.Total
}

// Sales returns the report of the days from from to to, both included. Without to, which is then zero, it ends today;
// without from it has 30 days. It returns domain.ErrInvalidPeriod for a period no report is made for, and the store's
// error when it fails.
func (u *ReportUsecase) Sales(ctx context.Context, from, to time.Time) (SalesReport, error) {
	period, err := domain.NewPeriod(from, to, u.deps.Clock.Now())
	if err != nil {
		return SalesReport{}, err
	}
	days, err := u.deps.Sales.Between(ctx, period)
	if err != nil {
		return SalesReport{}, err
	}
	return SalesReport{Period: period, Days: days, Totals: domain.TotalsOf(days)}, nil
}

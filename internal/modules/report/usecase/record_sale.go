package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
)

// RecordSale counts an order that was paid and adds what it cost to the revenue of its day, once however often the
// event comes. It returns the store's error when it fails.
func (u *ReportUsecase) RecordSale(ctx context.Context, sale Entry) error {
	return u.add(ctx, sale.EventID, domain.DailySales{
		Day:      domain.DayOf(sale.At),
		Currency: sale.Currency,
		Orders:   1,
		Revenue:  sale.Amount,
	})
}

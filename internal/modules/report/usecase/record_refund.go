package usecase

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/domain"
)

// RecordRefund adds what went back to a customer to the refunds of the day it did, whenever the order was paid, once
// however often the event comes. It returns the store's error when it fails.
func (u *ReportUsecase) RecordRefund(ctx context.Context, refund Entry) error {
	return u.add(ctx, refund.EventID, domain.DailySales{
		Day:      domain.DayOf(refund.At),
		Currency: refund.Currency,
		Refunds:  refund.Amount,
	})
}

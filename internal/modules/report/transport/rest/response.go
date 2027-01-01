package rest

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
)

// salesResponse is the sales of a period. Amounts are in the minor unit of their currency.
type salesResponse struct {
	// From and To are the first and the last day of the period.
	From string `json:"from" format:"date" example:"2026-12-01"`
	To   string `json:"to" format:"date" example:"2026-12-30"`
	// Days are the days with a sale or a refund, by day and then by currency.
	Days []dayResponse `json:"days"`
	// Totals add the days up, by currency.
	Totals []totalResponse `json:"totals"`
} // @name SalesReport

type dayResponse struct {
	Day      string `json:"day" format:"date" example:"2026-12-28"`
	Currency string `json:"currency" example:"USD"`
	// Orders is how many orders were paid.
	Orders  int   `json:"orders" example:"12"`
	Revenue int64 `json:"revenue" example:"45000"`
	Refunds int64 `json:"refunds" example:"2250"`
	// Net is the revenue less the refunds; it can be negative.
	Net int64 `json:"net" example:"42750"`
} // @name SalesDay

type totalResponse struct {
	Currency string `json:"currency" example:"USD"`
	Orders   int    `json:"orders" example:"12"`
	Revenue  int64  `json:"revenue" example:"45000"`
	Refunds  int64  `json:"refunds" example:"2250"`
	Net      int64  `json:"net" example:"42750"`
} // @name SalesTotal

func toSalesResponse(report usecase.SalesReport) salesResponse {
	response := salesResponse{
		From:   report.Period.From.Format(time.DateOnly),
		To:     report.Period.To.Format(time.DateOnly),
		Days:   make([]dayResponse, len(report.Days)),
		Totals: make([]totalResponse, len(report.Totals)),
	}
	for i, day := range report.Days {
		response.Days[i] = dayResponse{
			Day:      day.Day.Format(time.DateOnly),
			Currency: day.Currency,
			Orders:   day.Orders,
			Revenue:  day.Revenue,
			Refunds:  day.Refunds,
			Net:      day.Net(),
		}
	}
	for i, total := range report.Totals {
		response.Totals[i] = totalResponse{
			Currency: total.Currency,
			Orders:   total.Orders,
			Revenue:  total.Revenue,
			Refunds:  total.Refunds,
			Net:      total.Net(),
		}
	}
	return response
}

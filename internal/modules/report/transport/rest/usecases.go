// Package rest serves the sales report as a JSON API, with RFC 9457 problems for errors.
package rest

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/report/usecase"
)

//go:generate go tool mockgen -source=usecases.go -destination=usecases_mock_test.go -package=rest_test

// UseCases is what the handlers need from the report use cases; *usecase.ReportUsecase satisfies it, and its methods
// name the domain errors each call returns.
type UseCases interface {
	// Sales returns the report of the days from from to to; either may be zero.
	Sales(ctx context.Context, from, to time.Time) (usecase.SalesReport, error)
}

var _ UseCases = (*usecase.ReportUsecase)(nil)

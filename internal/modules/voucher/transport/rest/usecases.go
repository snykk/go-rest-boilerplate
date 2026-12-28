// Package rest serves the voucher use cases of staff as a JSON API, with RFC 9457 problems for errors.
package rest

import (
	"context"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
)

//go:generate go tool mockgen -source=usecases.go -destination=usecases_mock_test.go -package=rest_test

// UseCases is what the handlers need from the voucher use cases; *usecase.VoucherUsecase satisfies it, and its methods
// name the domain errors each call returns.
type UseCases interface {
	// CreateVoucher stores a new voucher with the given terms.
	CreateVoucher(ctx context.Context, terms domain.Terms) (usecase.VoucherView, error)
	// ListVouchers returns a page of vouchers with their use.
	ListVouchers(ctx context.Context, limit, offset int) (usecase.VoucherPage, error)
}

var _ UseCases = (*usecase.VoucherUsecase)(nil)

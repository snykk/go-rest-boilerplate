package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// voucherSeed is a voucher of the store: a percentage or an amount off, for quota orders in all and one per account.
type voucherSeed struct {
	code  string
	kind  string
	value int64
	quota int
}

// voucherSeeds are a voucher for everyone, and one so scarce that customers compete for it.
var voucherSeeds = []voucherSeed{
	{code: "WELCOME10", kind: "percent", value: 10, quota: 100},
	{code: "LAST3", kind: "fixed", value: 500, quota: 3},
}

// createVouchers creates the vouchers whose code is not taken.
func (s *seeder) createVouchers(ctx context.Context) error {
	for _, voucher := range voucherSeeds {
		err := s.api.do(ctx, s.staff, http.MethodPost, "/v1/vouchers", map[string]any{
			"code":        voucher.code,
			"kind":        voucher.kind,
			"value":       voucher.value,
			"quota":       voucher.quota,
			"valid_from":  time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
			"valid_until": time.Date(2100, time.January, 1, 0, 0, 0, 0, time.UTC),
		}, nil, http.StatusCreated)
		switch {
		case hasProblem(err, "voucher_code_taken"):
			s.log.InfoContext(ctx, "voucher exists", slog.String("code", voucher.code))
		case err != nil:
			return fmt.Errorf("voucher %s: %w", voucher.code, err)
		default:
			s.log.InfoContext(ctx, "voucher created", slog.String("code", voucher.code))
		}
	}
	return nil
}

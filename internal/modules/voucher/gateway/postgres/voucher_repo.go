// Package postgres stores the voucher module's vouchers and holds in the PostgreSQL tables created by the voucher
// migrations.
package postgres

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

const codeUniqueViolation = "23505"

// VoucherRepo stores vouchers in the vouchers table, with at most one voucher per code. Times are read back in UTC.
type VoucherRepo struct {
	db database.Querier
}

var _ usecase.VoucherRepository = (*VoucherRepo)(nil)

// NewVoucherRepo returns a VoucherRepo that runs its queries on querier.
func NewVoucherRepo(querier database.Querier) *VoucherRepo {
	return &VoucherRepo{db: querier}
}

func translateVoucher(err error, operation string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrVoucherNotFound
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok &&
		pgErr.Code == codeUniqueViolation && pgErr.ConstraintName == "vouchers_code_key" {
		return domain.ErrCodeTaken
	}
	return errstack.Wrap(err, operation)
}

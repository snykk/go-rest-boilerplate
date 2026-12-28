package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/database"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

// AddressRepo stores shipping addresses in the addresses table. Times are read back in UTC.
type AddressRepo struct {
	db database.Querier
}

var _ usecase.AddressRepository = (*AddressRepo)(nil)

// NewAddressRepo returns an AddressRepo that runs its queries on querier.
func NewAddressRepo(querier database.Querier) *AddressRepo {
	return &AddressRepo{db: querier}
}

// queryAddress returns the one address that query, run on querier with args, selects. It returns
// domain.ErrAddressNotFound when the query selects none or is given an ID that is not a UUID.
func queryAddress(
	ctx context.Context, querier database.Querier, operation, query string, args ...any,
) (*domain.Address, error) {
	rows, err := querier.Query(ctx, query, args...)
	if err != nil {
		return nil, translateAddress(err, operation)
	}
	row, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[addressRow])
	if err != nil {
		return nil, translateAddress(err, operation)
	}
	return row.toDomain(), nil
}

func translateAddress(err error, operation string) error {
	if errors.Is(err, pgx.ErrNoRows) || malformedID(err) {
		return domain.ErrAddressNotFound
	}
	return errstack.Wrap(err, operation)
}

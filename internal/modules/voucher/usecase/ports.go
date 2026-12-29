// Package usecase runs the voucher use cases and declares the ports they need from the outside world.
package usecase

import (
	"context"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

//go:generate go tool mockgen -source=ports.go -destination=ports_mock_test.go -package=usecase_test

// VoucherRepository stores vouchers.
type VoucherRepository interface {
	// Create stores a new voucher. It returns domain.ErrCodeTaken when another voucher has the code.
	Create(ctx context.Context, voucher *domain.Voucher) error
	// ByCode returns the voucher with the code, which domain.NormalizeCode has written, or
	// domain.ErrVoucherNotFound.
	ByCode(ctx context.Context, code string) (*domain.Voucher, error)
	// List returns the page of vouchers from offset, newest first and limit at most, and the number of all.
	List(ctx context.Context, limit, offset int) (vouchers []domain.Voucher, total int, err error)
}

// HoldRepository stores the uses of vouchers that orders hold and counts them on the vouchers.
type HoldRepository interface {
	// AccountUses returns how many uses of the voucher the account's orders hold or have redeemed.
	AccountUses(ctx context.Context, voucherID, accountID string) (int, error)
	// Create stores the hold that makeHold returns for the voucher with the code, given the voucher and the uses the
	// account has of it, and counts it on the voucher, as one step that concurrent holds of the same voucher wait
	// for. When the order already holds a voucher it returns that hold without calling makeHold. It returns
	// domain.ErrVoucherNotFound, and makeHold's error without storing anything.
	Create(ctx context.Context, code, orderID, accountID string, makeHold MakeHold) (*domain.Hold, error)
	// Update loads the order's hold, applies change to it, and saves it with what the change does to the voucher's
	// uses (see domain.UseChangeBetween), as one step that concurrent updates of the same hold wait for. It returns
	// domain.ErrHoldNotFound when the order holds no voucher, and change's error without saving anything.
	Update(ctx context.Context, orderID string, change func(hold *domain.Hold) error) error
	// Expired returns the orders of at most limit held uses whose expiry is not after now, oldest first.
	Expired(ctx context.Context, now time.Time, limit int) ([]string, error)
}

// MakeHold returns the hold to store on voucher, of which the account has accountUses uses.
type MakeHold func(voucher *domain.Voucher, accountUses int) (*domain.Hold, error)

// Inbox remembers the events the module has handled.
type Inbox interface {
	// Seen records the event with the given ID and reports whether it was recorded before.
	Seen(ctx context.Context, eventID string) (bool, error)
}

// UnitOfWork runs writes that succeed or fail together.
type UnitOfWork interface {
	// Do calls work with repositories that share one transaction. It commits when work returns nil, and rolls
	// back and returns work's error when it does not.
	Do(ctx context.Context, work func(repositories Repositories) error) error
}

// Repositories are the repositories of one unit of work.
type Repositories struct {
	Holds HoldRepository
	Inbox Inbox
}

// Clock provides the current time.
type Clock interface {
	// Now returns the current time in UTC, at the precision the store keeps, so a stored time reads back equal.
	Now() time.Time
}

// IDGenerator provides identifiers for new vouchers.
type IDGenerator interface {
	// NewID returns an identifier no other call returns, in the form the store accepts as an ID.
	NewID() string
}

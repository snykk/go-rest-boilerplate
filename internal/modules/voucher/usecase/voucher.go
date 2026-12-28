package usecase

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher/domain"
)

// VoucherView is a voucher with its use as the use cases return it. Amounts are in the minor unit of the store's
// currency.
type VoucherView struct {
	ID          string
	Code        string
	Kind        domain.Kind
	Value       int64
	MinSubtotal int64
	MaxDiscount int64
	ValidFrom   time.Time
	ValidUntil  time.Time
	Quota       int
	PerAccount  int
	Held        int
	Redeemed    int
	CreatedAt   time.Time
}

// VoucherDeps are the ports and the settings a VoucherUsecase works with.
type VoucherDeps struct {
	Vouchers VoucherRepository
	Clock    Clock
	IDs      IDGenerator
	PageSize PageSize
}

// PageSize bounds the number of vouchers a list returns.
type PageSize struct {
	// Default is used when a list asks for no page size.
	Default int
	// Max is the most vouchers a list returns.
	Max int
}

// VoucherUsecase runs the use cases on vouchers. It is safe for concurrent use when its ports are.
type VoucherUsecase struct {
	vouchers VoucherRepository
	clock    Clock
	ids      IDGenerator
	pageSize PageSize
}

// NewVoucherUsecase returns a VoucherUsecase working with deps.
func NewVoucherUsecase(deps VoucherDeps) *VoucherUsecase {
	return &VoucherUsecase{vouchers: deps.Vouchers, clock: deps.Clock, ids: deps.IDs, pageSize: deps.PageSize}
}

func viewOf(voucher *domain.Voucher) VoucherView {
	terms, use := voucher.Terms(), voucher.Use()
	return VoucherView{
		ID:          voucher.ID(),
		Code:        terms.Code,
		Kind:        terms.Kind,
		Value:       terms.Value,
		MinSubtotal: terms.MinSubtotal,
		MaxDiscount: terms.MaxDiscount,
		ValidFrom:   terms.ValidFrom,
		ValidUntil:  terms.ValidUntil,
		Quota:       terms.Quota,
		PerAccount:  terms.PerAccount,
		Held:        use.Held,
		Redeemed:    use.Redeemed,
		CreatedAt:   voucher.CreatedAt(),
	}
}

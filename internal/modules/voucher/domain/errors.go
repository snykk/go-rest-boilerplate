package domain

import "errors"

// Errors of the voucher rules and of the voucher store. Their messages are written for API clients and are safe to
// return to them.
var (
	ErrVoucherNotFound    = errors.New("no voucher has this code")
	ErrCodeTaken          = errors.New("code is already used by another voucher")
	ErrInvalidCode        = errors.New("code must be 1-32 characters of A-Z, 0-9 and -")
	ErrInvalidKind        = errors.New("kind must be percent or fixed")
	ErrInvalidValue       = errors.New("value must be from 1 to 100 for percent, and from 1 to 1000000000000 for fixed")
	ErrInvalidMinSubtotal = errors.New("min_subtotal must not be below 0")
	ErrInvalidMaxDiscount = errors.New("max_discount must not be below 0, and only a percent voucher has one")
	ErrInvalidWindow      = errors.New("valid_until must be after valid_from")
	ErrInvalidQuota       = errors.New("quota must be from 1 to 1000000")
	ErrInvalidPerAccount  = errors.New("per_account must be from 1 to the quota")
	ErrNotApplicable      = errors.New("the voucher does not apply to this order now")
	ErrExhausted          = errors.New("the voucher has no use left")
	ErrAccountLimit       = errors.New("the account has used the voucher as often as it may")
	ErrHoldNotFound       = errors.New("no voucher is held for this order")
	ErrNotRedeemed        = errors.New("the order's voucher has not been redeemed")
)

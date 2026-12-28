package domain

import "errors"

// Errors of the account rules and of the account store. Their messages are written for API clients and are
// safe to return to them.
var (
	ErrNotFound           = errors.New("user not found")
	ErrEmailTaken         = errors.New("email is already used by another account")
	ErrInvalidEmail       = errors.New("email must be one address of at most 254 bytes with no quote, bracket or space")
	ErrWeakPassword       = errors.New("password must be 8 to 72 bytes")
	ErrInvalidDisplayName = errors.New("display name must be 1-50 characters, none of them a control character")
	ErrInvalidCredentials = errors.New("email or password is wrong")
	ErrEmailNotVerified   = errors.New("email is not verified")
	ErrAccountLocked      = errors.New("account is locked after too many failed sign-ins, try again later")
	ErrInvalidCode        = errors.New("code is wrong")
	ErrCodeExpired        = errors.New("code has expired")
	ErrTooManyAttempts    = errors.New("too many wrong attempts, ask for a new code")
	ErrInvalidToken       = errors.New("token is invalid, expired or already used")
	ErrAddressNotFound    = errors.New("address not found")
	ErrAddressLimit       = errors.New("an account holds at most 10 addresses")
	ErrInvalidRecipient   = errors.New("recipient must be 1-200 characters on one line")
	ErrInvalidPhone       = errors.New("phone must be at most 32 characters on one line")
	ErrInvalidStreet      = errors.New("street must be 1-200 characters on one line")
	ErrInvalidCity        = errors.New("city must be 1-200 characters on one line")
	ErrInvalidPostalCode  = errors.New("postal code must be 1-200 characters on one line")
	ErrInvalidNote        = errors.New("note must be at most 500 characters")
)

// ErrTokenReused reports that a refresh token spent earlier than the reuse grace came back, and that the whole
// family of sessions it belongs to has been revoked. Only SessionRepository.Rotate returns it, and no use case
// does: to a client the token is invalid, as any other refused token is.
var ErrTokenReused = errors.New("refresh token used again after it was spent; its family is revoked")

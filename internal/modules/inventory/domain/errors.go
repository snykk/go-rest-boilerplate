package domain

import "errors"

// Errors of the stock rules and of the stock store. Their messages are written for API clients and are safe to
// return to them.
var (
	ErrProductNotFound     = errors.New("product not found")
	ErrInvalidOnHand       = errors.New("on_hand must be from 0 to 1000000")
	ErrInvalidReservation  = errors.New("a reservation holds one or more units of one or more products")
	ErrReservationNotFound = errors.New("no stock is reserved for this order")
	ErrNotCommitted        = errors.New("the order's units have not left the store")
)

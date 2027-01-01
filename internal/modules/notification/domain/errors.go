package domain

import "errors"

var (
	// ErrCustomerNotFound reports that no account has the given ID.
	ErrCustomerNotFound = errors.New("customer not found")
	// ErrProductNotFound reports that the store sells no product with the given ID now. API clients read it.
	ErrProductNotFound = errors.New("product not found")
)

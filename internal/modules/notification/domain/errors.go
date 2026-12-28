package domain

import "errors"

// ErrCustomerNotFound reports that no account has the given ID.
var ErrCustomerNotFound = errors.New("customer not found")

package domain

import "errors"

// Errors of the catalog rules and of the catalog store. Their messages are written for API clients and are safe to
// return to them.
var (
	ErrProductNotFound     = errors.New("product not found")
	ErrSKUTaken            = errors.New("sku is already used by another product")
	ErrInvalidSKU          = errors.New("sku must be 1-64 characters of A-Z, 0-9 and -")
	ErrInvalidName         = errors.New("name must be 1-200 characters on one line")
	ErrInvalidDescription  = errors.New("description must be at most 5000 characters")
	ErrInvalidPrice        = errors.New("price must be from 1 to 1000000000000")
	ErrUnknownCategory     = errors.New("no category has this ID")
	ErrCategoryNotFound    = errors.New("category not found")
	ErrCategoryNameTaken   = errors.New("another category beside this one has the same name")
	ErrInvalidCategoryName = errors.New("name must be 1-100 characters on one line")
	ErrInvalidParent       = errors.New("parent must be a category with no parent, of a category with no children")
	ErrCategoryNotEmpty    = errors.New("category still has products or children")
)

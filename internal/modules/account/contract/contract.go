// Package contract is what other modules may know of the account module: the views of a user and of a shipping
// address its API returns, the error it reports for one that does not exist, and the roles a user holds. It uses
// the standard library only, so depending on it ties no module to this one's insides.
package contract

import "errors"

// The roles a user may hold, as the access tokens of the account module carry them.
const (
	// RoleCustomer is the role of every user who registers.
	RoleCustomer = "customer"
	// RoleStaff is the role of the users who run the store. No endpoint grants it: the development seed data
	// provisions a staff account, and in production an operator grants it with SQL.
	RoleStaff = "staff"
)

// ErrNotFound reports that no user has the given ID, or that the user holds no address with the given ID.
var ErrNotFound = errors.New("user or address not found")

// User is a user as other modules see it.
type User struct {
	ID          string
	DisplayName string
	Email       string
}

// Address is a shipping address of a user as other modules see it. Phone and Note may be empty.
type Address struct {
	ID         string
	Recipient  string
	Phone      string
	Street     string
	City       string
	PostalCode string
	Note       string
}

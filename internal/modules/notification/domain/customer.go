// Package domain holds what the store tells its customers about their orders and the products they wait for, whatever
// carries it to them.
package domain

// Customer is who an email goes to.
type Customer struct {
	Name  string
	Email string
}

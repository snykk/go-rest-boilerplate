//go:build integration

package app_test

import "testing"

// The cleanup removes a cart its customer left for longer than CART_TTL, and no other. The customer can fill a new one.
func TestServiceRemovesStaleCarts(t *testing.T) {
	s := newShop(t)
	grace := s.addCustomer(t, "grace")
	mug := s.addProduct(t, "MUG-01", 1250, 7, s.staff)
	s.setItem(t, mug, 2, s.ada.token)
	s.setItem(t, mug, 1, grace.token)
	_, err := s.deps.Pool.Exec(t.Context(),
		`UPDATE carts SET updated_at = now() - $1::interval - interval '1 second'
		  WHERE account_id = (SELECT id FROM users WHERE email = 'ada@example.com')`, s.config.Cart.TTL)
	if err != nil {
		t.Fatalf("age the cart = %v, want nil", err)
	}

	s.runJob(t, "cart.cleanup")

	s.wantCart(t, s.ada.token, "after the cleanup", 0, 0)
	s.wantCart(t, grace.token, "after the cleanup", 1, 1250)
	s.setItem(t, mug, 3, s.ada.token)
	s.wantCart(t, s.ada.token, "after a new item", 1, 3750)
}

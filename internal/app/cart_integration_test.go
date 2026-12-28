//go:build integration

package app_test

import (
	"fmt"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// setItem puts quantity units of the product in the cart of the customer whose token it is given.
func (f *fixture) setItem(t *testing.T, productID string, quantity int, customer string) {
	t.Helper()
	recorder := f.do("PUT", "/v1/cart/items/"+productID, fmt.Sprintf(`{"quantity":%d}`, quantity), customer)
	wantStatus(t, recorder, 200, "set a cart item")
}

// wantCart fails the test unless the customer's cart holds items products worth subtotal.
func (f *fixture) wantCart(t *testing.T, customer, step string, items int, subtotal float64) {
	t.Helper()
	recorder := f.do("GET", "/v1/cart", "", customer)
	wantStatus(t, recorder, 200, step)
	held, _ := field(t, recorder, "items").([]any)
	if got := field(t, recorder, "subtotal"); len(held) != items || got != subtotal {
		t.Errorf("%s: cart holds %d products for %v, want %d for %v", step, len(held), got, items, subtotal)
	}
}

// A customer fills a cart from the catalog and sees it priced as the catalog is now: with a new price once staff change
// it, and without a product once staff take it out. Nobody sees another customer's cart, and staff have none.
func TestNewServiceCart(t *testing.T) {
	f := newFixture(t)
	f.provision(t, "staff@example.com", "password-1", contract.RoleStaff)
	f.provision(t, "ada@example.com", "password-2", contract.RoleCustomer)
	f.provision(t, "grace@example.com", "password-3", contract.RoleCustomer)
	staff := f.signIn(t, "staff@example.com", "password-1").access
	ada := f.signIn(t, "ada@example.com", "password-2").access
	grace := f.signIn(t, "grace@example.com", "password-3").access
	mug, bowl := f.addProduct(t, "MUG-01", 1250, 7, staff), f.addProduct(t, "BOWL-01", 900, 7, staff)
	kitchen := f.create(t, "/v1/categories", `{"name":"Kitchen"}`, staff)

	f.wantCart(t, ada, "an empty cart", 0, 0)
	f.setItem(t, mug, 2, ada)
	f.setItem(t, bowl, 1, ada)
	f.wantCart(t, ada, "a filled cart", 2, 3400)
	f.wantCart(t, grace, "another customer's cart", 0, 0)

	wantStatus(t, f.do("PUT", "/v1/products/"+mug, productBody("MUG-01", kitchen, 1000), staff), 200, "change a price")
	f.wantCart(t, ada, "a cart after a price change", 2, 2900)
	wantStatus(t, f.do("DELETE", "/v1/products/"+bowl, "", staff), 204, "deactivate a product")
	f.wantCart(t, ada, "a cart with a product no longer sold", 2, 2000)
	f.setItem(t, bowl, 0, ada)
	f.wantCart(t, ada, "a cart after a product is removed", 1, 2000)

	add := func(productID, token string) (method, target, body, bearer string) {
		return "PUT", "/v1/cart/items/" + productID, `{"quantity":1}`, token
	}
	wantProblem(t, f.do(add(bowl, ada)), 404, "not_found", "add a product no longer sold")
	wantProblem(t, f.do(add(id.New(), ada)), 404, "not_found", "add an unknown product")
	wantProblem(t, f.do(add(mug, staff)), 403, "forbidden", "add as staff")
	wantProblem(t, f.do(add(mug, "")), 401, "unauthenticated", "add as a visitor")

	wantStatus(t, f.do("DELETE", "/v1/cart", "", ada), 204, "empty the cart")
	f.wantCart(t, ada, "an emptied cart", 0, 0)
}

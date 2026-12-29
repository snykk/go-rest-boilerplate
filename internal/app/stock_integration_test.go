//go:build integration

package app_test

import (
	"fmt"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// addProduct adds a product with onHand units in stock, in a category of its own, and returns its ID.
func (f *fixture) addProduct(t *testing.T, sku string, price, onHand int, staff string) string {
	t.Helper()
	categoryID := f.create(t, "/v1/categories", `{"name":"Category of `+sku+`"}`, staff)
	productID := f.create(t, "/v1/products", productBody(sku, categoryID, price), staff)
	recorder := f.do("PUT", "/v1/products/"+productID+"/stock", fmt.Sprintf(`{"on_hand":%d}`, onHand), staff)
	wantStatus(t, recorder, 200, "stock "+sku)
	return productID
}

// Staff count the units of a product and anyone sees how many can be ordered; a product never counted has none. A
// customer cannot count, and an unknown product is not found.
func TestNewServiceStock(t *testing.T) {
	f := newFixture(t)
	f.provision(t, "staff@example.com", "password-1", contract.RoleStaff)
	f.provision(t, "ada@example.com", "password-2", contract.RoleCustomer)
	staff := f.signIn(t, "staff@example.com", "password-1").access
	customer := f.signIn(t, "ada@example.com", "password-2").access
	target := "/v1/products/" + f.addProduct(t, "MUG-01", 1250, 7, staff) + "/stock"
	kitchen := f.create(t, "/v1/categories", `{"name":"Kitchen"}`, staff)
	uncounted := "/v1/products/" + f.create(t, "/v1/products", productBody("MUG-02", kitchen, 1), staff) + "/stock"
	unknown := "/v1/products/" + id.New() + "/stock"

	for product, want := range map[string]float64{target: 7, uncounted: 0} {
		recorder := f.do("GET", product, "", "")
		wantStatus(t, recorder, 200, "get the stock")
		if available := field(t, recorder, "available"); available != want {
			t.Errorf("GET %s: available = %v, want %v", product, available, want)
		}
	}

	wantProblem(t, f.do("PUT", target, `{"on_hand":1}`, customer), 403, "forbidden", "count as a customer")
	wantProblem(t, f.do("GET", unknown, "", ""), 404, "not_found", "get the stock of an unknown product")
	wantProblem(t, f.do("PUT", unknown, `{"on_hand":1}`, staff), 404, "not_found", "count an unknown product")
}

//go:build integration

package app_test

import (
	"fmt"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
)

func productBody(sku, categoryID string, price int) string {
	return fmt.Sprintf(`{"sku":%q,"name":"Mug %s","category_id":%q,"price":%d}`, sku, sku, categoryID, price)
}

// create sends body to target with token and returns the ID of what it created.
func (f *fixture) create(t *testing.T, target, body, token string) string {
	t.Helper()
	recorder := f.do("POST", target, body, token)
	wantStatus(t, recorder, 201, "POST "+target)
	id, _ := field(t, recorder, "id").(string)
	return id
}

// Staff manage the catalog and anyone reads it: a visitor browses the categories, the products of one and a product,
// and sees a new price on the next read, however warm the cache. A customer cannot change anything, and a
// deactivated product is gone until staff bring it back.
func TestNewHandlerCatalog(t *testing.T) {
	f := newFixture(t)
	f.provision(t, "staff@example.com", "password-1", contract.RoleStaff)
	f.provision(t, "ada@example.com", "password-2", contract.RoleCustomer)
	staff := f.signIn(t, "staff@example.com", "password-1").access
	customer := f.signIn(t, "ada@example.com", "password-2").access

	kitchen := f.create(t, "/v1/categories", `{"name":"Kitchen"}`, staff)
	mugs := f.create(t, "/v1/categories", `{"name":"Mugs","parent_id":"`+kitchen+`"}`, staff)
	mug := f.create(t, "/v1/products", productBody("MUG-01", mugs, 1250), staff)
	f.create(t, "/v1/products", productBody("MUG-02", mugs, 1500), staff)
	target, listing := "/v1/products/"+mug, "/v1/products?category="+mugs

	browse := func(step string, wantPrice float64, wantTotal float64) {
		t.Helper()
		recorder := f.do("GET", target, "", "")
		wantStatus(t, recorder, 200, step+": get the product")
		if price := field(t, recorder, "price"); price != wantPrice {
			t.Errorf("%s: price = %v, want %v", step, price, wantPrice)
		}
		recorder = f.do("GET", listing, "", "")
		wantStatus(t, recorder, 200, step+": list the products")
		if total := field(t, recorder, "total"); total != wantTotal {
			t.Errorf("%s: total = %v, want %v", step, total, wantTotal)
		}
	}
	browse("a first read", 1250, 2)
	browse("a cached read", 1250, 2)
	wantStatus(t, f.do("PUT", target, productBody("MUG-01", mugs, 990), staff), 200, "change the price")
	browse("a read after the change", 990, 2)
	recorder := f.do("GET", "/v1/categories", "", "")
	wantStatus(t, recorder, 200, "list the categories")
	if items, _ := field(t, recorder, "items").([]any); len(items) != 1 {
		t.Errorf("categories at the top = %v, want one", items)
	}

	wantProblem(t, f.do("POST", "/v1/products", productBody("MUG-03", mugs, 1), customer), 403, "forbidden",
		"create as a customer")
	wantProblem(t, f.do("DELETE", target, "", ""), 401, "unauthenticated", "deactivate with no token")
	wantProblem(t, f.do("POST", "/v1/products", productBody("MUG-01", mugs, 1), staff), 409, "sku_taken",
		"create a SKU in use")
	wantProblem(t, f.do("DELETE", "/v1/categories/"+mugs, "", staff), 409, "category_not_empty",
		"delete a category with products")

	wantStatus(t, f.do("DELETE", target, "", staff), 204, "deactivate the product")
	wantProblem(t, f.do("GET", target, "", ""), 404, "not_found", "get a deactivated product")
	back := `{"active":true,` + productBody("MUG-01", mugs, 990)[1:]
	wantStatus(t, f.do("PUT", target, back, staff), 200, "bring the product back")
	browse("a read once it is back", 990, 2)
}

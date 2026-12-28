//go:build integration

package app_test

import (
	"fmt"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
)

func addressBody(city string) string {
	return `{"recipient":"Ada Lovelace","phone":"+62 812 0000 0000","street":"Jl. Sudirman 1","city":"` + city +
		`","postal_code":"10110"}`
}

// addAddress adds an address in city through POST /v1/account/addresses and returns its ID.
func (f *fixture) addAddress(t *testing.T, token, city string) string {
	t.Helper()
	recorder := f.do("POST", "/v1/account/addresses", addressBody(city), token)
	wantStatus(t, recorder, 201, "add an address in "+city)
	addressID, _ := field(t, recorder, "id").(string)
	return addressID
}

// A customer adds, lists, replaces and deletes shipping addresses, up to ten of them. Another customer's address is
// not found, and a caller with no token is unauthenticated.
func TestNewHandlerAddresses(t *testing.T) {
	f := newFixture(t)
	f.provision(t, "ada@example.com", "password-1", contract.RoleCustomer)
	f.provision(t, "bob@example.com", "password-2", contract.RoleCustomer)
	ada, bob := f.signIn(t, "ada@example.com", "password-1"), f.signIn(t, "bob@example.com", "password-2")

	addressID := f.addAddress(t, ada.access, "Jakarta")
	target := "/v1/account/addresses/" + addressID

	recorder := f.do("PUT", target, addressBody("Bandung"), ada.access)
	wantStatus(t, recorder, 200, "replace the address")
	if city := field(t, recorder, "city"); city != "Bandung" {
		t.Errorf("city = %v, want Bandung", city)
	}
	recorder = f.do("GET", "/v1/account/addresses", "", ada.access)
	wantStatus(t, recorder, 200, "list the addresses")
	if items, _ := field(t, recorder, "items").([]any); len(items) != 1 {
		t.Errorf("addresses = %v, want one", items)
	}

	wantProblem(t, f.do("PUT", target, addressBody("Surabaya"), bob.access), 404, "not_found", "replace another's")
	wantProblem(t, f.do("DELETE", target, "", bob.access), 404, "not_found", "delete another's")
	wantProblem(t, f.do("GET", "/v1/account/addresses", "", ""), 401, "unauthenticated", "list with no token")

	for i := range domain.MaxAddresses - 1 {
		f.addAddress(t, ada.access, fmt.Sprintf("City %d", i))
	}
	wantProblem(t, f.do("POST", "/v1/account/addresses", addressBody("Jakarta"), ada.access), 409,
		"address_limit_reached", "add an eleventh address")
	wantStatus(t, f.do("DELETE", target, "", ada.access), 204, "delete the address")
	f.addAddress(t, ada.access, "Jakarta")
}

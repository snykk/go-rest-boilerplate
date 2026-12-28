//go:build integration

package app_test

import (
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
)

// voucherBody is a voucher with the code, of 10% off for the whole of the tests' time, one use per account.
func voucherBody(code string) string {
	return `{"code":"` + code + `","kind":"percent","value":10,"valid_from":"2020-01-01T00:00:00Z",` +
		`"valid_until":"2100-01-01T00:00:00Z","quota":100}`
}

// Staff create vouchers and list them with their use. A code in use is refused in any case, and a customer can neither
// create nor list them.
func TestNewServiceVouchers(t *testing.T) {
	f := newFixture(t)
	f.provision(t, "staff@example.com", "password-1", contract.RoleStaff)
	f.provision(t, "ada@example.com", "password-2", contract.RoleCustomer)
	staff := f.signIn(t, "staff@example.com", "password-1").access
	customer := f.signIn(t, "ada@example.com", "password-2").access

	f.create(t, "/v1/vouchers", voucherBody("WELCOME10"), staff)
	recorder := f.do("GET", "/v1/vouchers", "", staff)
	wantStatus(t, recorder, 200, "list the vouchers")
	if total := field(t, recorder, "total"); total != 1.0 {
		t.Errorf("total = %v, want 1", total)
	}

	again := f.do("POST", "/v1/vouchers", voucherBody("welcome10"), staff)
	wantProblem(t, again, 409, "voucher_code_taken", "create a code in use")
	wantProblem(t, f.do("POST", "/v1/vouchers", voucherBody("MINE"), customer), 403, "forbidden", "create as a customer")
	wantProblem(t, f.do("GET", "/v1/vouchers", "", customer), 403, "forbidden", "list as a customer")
	wantProblem(t, f.do("GET", "/v1/vouchers", "", ""), 401, "unauthenticated", "list as a visitor")
}

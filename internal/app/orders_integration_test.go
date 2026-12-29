//go:build integration

package app_test

import (
	"fmt"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	accountcontract "github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// customer is a customer signed in, with an address to order to.
type customer struct {
	token     string
	addressID string
}

// shop is the fixture with a member of staff, whose token it holds, and the customer ada.
type shop struct {
	*fixture
	staff string
	ada   customer
}

func newShop(t *testing.T) *shop {
	t.Helper()
	s := &shop{fixture: newFixture(t)}
	s.provision(t, "staff@example.com", "password-1", accountcontract.RoleStaff)
	s.staff = s.signIn(t, "staff@example.com", "password-1").access
	s.ada = s.addCustomer(t, "ada")
	return s
}

// addCustomer adds a customer of that name with an address and signs them in.
func (s *shop) addCustomer(t *testing.T, name string) customer {
	t.Helper()
	s.provision(t, name+"@example.com", "password-2", accountcontract.RoleCustomer)
	token := s.signIn(t, name+"@example.com", "password-2").access
	return customer{token: token, addressID: s.addAddress(t, token, "Jakarta")}
}

// addCustomers adds count customers, each with a unit of the product in the cart.
func (s *shop) addCustomers(t *testing.T, count int, productID string) []customer {
	t.Helper()
	customers := make([]customer, count)
	t.Run("customers", func(t *testing.T) {
		for n := range customers {
			t.Run(strconv.Itoa(n), func(t *testing.T) {
				t.Parallel()
				customers[n] = s.addCustomer(t, "customer-"+strconv.Itoa(n))
				s.setItem(t, productID, 1, customers[n].token)
			})
		}
	})
	return customers
}

// checkout checks the customer's cart out with an idempotency key and a voucher, none when it is empty.
func (s *shop) checkout(by customer, key, voucher string) *httptest.ResponseRecorder {
	body := fmt.Sprintf(`{"address_id":%q,"voucher_code":%q}`, by.addressID, voucher)
	return send(s.handler, "POST", "/v1/checkout", body, map[string]string{
		"Authorization":   "Bearer " + by.token,
		"Idempotency-Key": key,
	})
}

// order checks the customer's cart out and returns the order's ID.
func (s *shop) order(t *testing.T, by customer) string {
	t.Helper()
	recorder := s.checkout(by, id.New(), "")
	wantStatus(t, recorder, 201, "check out")
	orderID, _ := field(t, recorder, "id").(string)
	return orderID
}

// wantAvailable fails the test unless want units of the product can be ordered.
func (s *shop) wantAvailable(t *testing.T, productID, step string, want float64) {
	t.Helper()
	recorder := s.do("GET", "/v1/products/"+productID+"/stock", "", "")
	wantStatus(t, recorder, 200, step)
	if available := field(t, recorder, "available"); available != want {
		t.Errorf("%s: available = %v, want %v", step, available, want)
	}
}

// wantVoucherUse fails the test unless the store's one voucher counts held uses.
func (s *shop) wantVoucherUse(t *testing.T, step string, held float64) {
	t.Helper()
	recorder := s.do("GET", "/v1/vouchers", "", s.staff)
	wantStatus(t, recorder, 200, step)
	items, _ := field(t, recorder, "items").([]any)
	if len(items) != 1 {
		t.Fatalf("%s: vouchers = %d, want 1", step, len(items))
	}
	if use, _ := items[0].(map[string]any); use["held"] != held {
		t.Errorf("%s: voucher = %v, want %v uses held", step, items[0], held)
	}
}

// wantOrders fails the test unless the caller whose token it is given sees want orders.
func (s *shop) wantOrders(t *testing.T, token, step string, want float64) {
	t.Helper()
	recorder := s.do("GET", "/v1/orders", "", token)
	wantStatus(t, recorder, 200, step)
	if total := field(t, recorder, "total"); total != want {
		t.Errorf("%s: orders = %v, want %v", step, total, want)
	}
}

// A customer previews a cart and checks it out at the prices of now: the stock is reserved, the voucher held, and the
// order is there for the customer and for staff, but for nobody else. Sent again with its key, the checkout gives the
// same order.
func TestNewServiceCheckout(t *testing.T) {
	s := newShop(t)
	grace := s.addCustomer(t, "grace")
	mug := s.addProduct(t, "MUG-01", 1500, 7, s.staff)
	kitchen := s.create(t, "/v1/categories", `{"name":"Kitchen"}`, s.staff)
	s.create(t, "/v1/vouchers", voucherBody("WELCOME10"), s.staff)
	wantProblem(t, s.checkout(s.ada, "empty", ""), 409, "cart_empty", "check out an empty cart")

	s.setItem(t, mug, 2, s.ada.token)
	wantStatus(t, s.do("GET", "/v1/products/"+mug, "", ""), 200, "read the product into the cache")
	cheaper := s.do("PUT", "/v1/products/"+mug, productBody("MUG-01", kitchen, 1250), s.staff)
	wantStatus(t, cheaper, 200, "change the price")
	preview := s.do("POST", "/v1/checkout/preview", `{"voucher_code":"welcome10"}`, s.ada.token)
	wantStatus(t, preview, 200, "preview")
	if total := field(t, preview, "total"); total != 2250.0 {
		t.Errorf("preview: total = %v, want 2250", total)
	}
	s.wantAvailable(t, mug, "after a preview", 7)
	s.wantVoucherUse(t, "after a preview", 0)

	placed := s.checkout(s.ada, "first", "welcome10")
	wantStatus(t, placed, 201, "check out")
	if state, total := field(t, placed, "state"), field(t, placed, "total"); state != "pending" || total != 2250.0 {
		t.Errorf("order = %v for %v, want pending for 2250", state, total)
	}
	s.wantAvailable(t, mug, "after a checkout", 5)
	s.wantVoucherUse(t, "after a checkout", 1)
	replayed := s.checkout(s.ada, "first", "welcome10")
	wantStatus(t, replayed, 201, "check out again")
	if replayed.Body.String() != placed.Body.String() || replayed.Header().Get("Idempotency-Replayed") != "true" {
		t.Errorf("repeat = %s, want the first answer %s replayed", replayed.Body, placed.Body)
	}
	wantProblem(t, s.checkout(s.ada, "first", ""), 422, "idempotency_key_reused", "reuse the key")
	wantProblem(t, s.checkout(s.ada, "", ""), 400, "idempotency_key_required", "check out without a key")
	wantProblem(t, s.checkout(s.ada, "second", "welcome10"), 409, "voucher_already_used", "use the voucher again")
	elsewhere := customer{token: s.ada.token, addressID: grace.addressID}
	wantProblem(t, s.checkout(elsewhere, "third", ""), 422, "validation_failed", "check out to another's address")
	s.wantAvailable(t, mug, "after the refused checkouts", 5)

	target := "/v1/orders/" + field(t, placed, "id").(string)
	for caller, token := range map[string]string{"the customer": s.ada.token, "staff": s.staff} {
		if got := s.do("GET", target, "", token); got.Body.String() != placed.Body.String() {
			t.Errorf("order for %s = %s, want %s", caller, got.Body, placed.Body)
		}
		s.wantOrders(t, token, "the orders for "+caller, 1)
	}
	s.wantOrders(t, grace.token, "the orders of another customer", 0)
	wantProblem(t, s.do("GET", target, "", grace.token), 404, "not_found", "read another's order")
	wantProblem(t, s.do("POST", target+"/cancel", "", grace.token), 404, "not_found", "cancel another's order")
	wantProblem(t, s.do("GET", target, "", ""), 401, "unauthenticated", "read an order as a visitor")
	wantProblem(t, s.checkout(customer{token: s.staff}, "staff", ""), 403, "forbidden", "check out as staff")
}

// checkoutsAtOnce sends a checkout of each customer at once, with the key and the voucher, and counts the answers by
// their status and problem code, such as "409 out_of_stock".
func (s *shop) checkoutsAtOnce(t *testing.T, customers []customer, key, voucher string) map[string]int {
	t.Helper()
	recorders := make(chan *httptest.ResponseRecorder, len(customers))
	for _, by := range customers {
		go func() { recorders <- s.checkout(by, key, voucher) }()
	}

	answers := map[string]int{}
	for range customers {
		recorder := <-recorders
		answer := strconv.Itoa(recorder.Code)
		if code, ok := field(t, recorder, "code").(string); ok {
			answer += " " + code
		}
		answers[answer]++
	}
	return answers
}

// Of one checkout sent many times at once with one key, a single order comes: the others get its answer or are told
// that it is still running.
func TestNewServiceCheckoutSameKey(t *testing.T) {
	s := newShop(t)
	s.setItem(t, s.addProduct(t, "MUG-01", 1250, 100, s.staff), 1, s.ada.token)

	answers := s.checkoutsAtOnce(t, slices.Repeat([]customer{s.ada}, 20), "one-key", "")

	if answers["201"] == 0 || answers["201"]+answers["409 idempotency_key_in_use"] != 20 {
		t.Errorf("answers = %v, want 201 or 409 idempotency_key_in_use", answers)
	}
	s.wantOrders(t, s.ada.token, "after the repeats", 1)
}

// Twenty customers at once can neither buy the last unit twice nor use a voucher more often than its quota, and a
// refused checkout holds nothing: no voucher for want of stock, and no stock for want of a voucher.
func TestNewServiceCheckoutContention(t *testing.T) {
	const customers = 20
	tCases := []struct {
		name          string
		onHand        int
		quota         int
		wantPlaced    int
		wantRefused   string
		wantAvailable float64
	}{
		{name: "for the last unit", onHand: 1, quota: 100, wantPlaced: 1, wantRefused: "409 out_of_stock"},
		{
			name:          "with a voucher of three uses",
			onHand:        50,
			quota:         3,
			wantPlaced:    3,
			wantRefused:   "409 voucher_exhausted",
			wantAvailable: 47,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			s := newShop(t)
			mug := s.addProduct(t, "MUG-01", 1250, tc.onHand, s.staff)
			s.create(t, "/v1/vouchers", fmt.Sprintf(`{"code":"LAST","kind":"fixed","value":100,"quota":%d,`+
				`"valid_from":"2020-01-01T00:00:00Z","valid_until":"2100-01-01T00:00:00Z"}`, tc.quota), s.staff)

			answers := s.checkoutsAtOnce(t, s.addCustomers(t, customers, mug), "once", "LAST")

			if answers["201"] != tc.wantPlaced || answers[tc.wantRefused] != customers-tc.wantPlaced {
				t.Errorf("answers = %v, want %d of 201 and the rest %s", answers, tc.wantPlaced, tc.wantRefused)
			}
			s.wantOrders(t, s.staff, "after the checkouts", float64(tc.wantPlaced))
			s.wantAvailable(t, mug, "after the checkouts", tc.wantAvailable)
			s.wantVoucherUse(t, "after the checkouts", float64(tc.wantPlaced))
		})
	}
}

// Previews and checkouts share a limit per customer, whatever their answers: the eleventh in a minute is refused, and
// another customer's is not.
func TestNewServiceCheckoutLimit(t *testing.T) {
	s := newShop(t)
	grace := s.addCustomer(t, "grace")
	s.config.RateLimit.Checkout = parseLimit(t, "10/min")
	s.handler = newService(t, s.config, s.deps).Handler()

	for range 5 {
		wantProblem(t, s.do("POST", "/v1/checkout/preview", `{}`, s.ada.token), 409, "cart_empty", "preview")
		wantProblem(t, s.checkout(s.ada, id.New(), ""), 409, "cart_empty", "check out")
	}

	limited := s.checkout(s.ada, id.New(), "")
	wantProblem(t, limited, 429, "rate_limited", "the eleventh checkout")
	if limited.Header().Get("Retry-After") == "" {
		t.Error("Retry-After is missing")
	}
	wantProblem(t, s.checkout(grace, id.New(), ""), 409, "cart_empty", "another customer's checkout")
}

// A pending order is cancelled once, by its customer, by staff, or by the job that runs when its time is over.
func TestNewServiceCancelOrder(t *testing.T) {
	s := newShop(t)
	s.setItem(t, s.addProduct(t, "MUG-01", 1250, 7, s.staff), 1, s.ada.token)
	wantCancelled := func(orderID, reason string) {
		t.Helper()
		recorder := s.do("GET", "/v1/orders/"+orderID, "", s.ada.token)
		wantStatus(t, recorder, 200, "read the order")
		if body := recorder.Body.String(); field(t, recorder, "state") != "cancelled" ||
			!strings.Contains(body, `"note":"`+reason+`"`) {
			t.Errorf("order = %s, want it cancelled for %s", body, reason)
		}
	}

	for reason, token := range map[string]string{"customer": s.ada.token, "staff": s.staff} {
		orderID := s.order(t, s.ada)
		wantStatus(t, s.do("POST", "/v1/orders/"+orderID+"/cancel", "", token), 200, "cancel as "+reason)
		wantCancelled(orderID, reason)
		again := s.do("POST", "/v1/orders/"+orderID+"/cancel", "", token)
		wantProblem(t, again, 409, "invalid_transition", "cancel again")
	}

	expired, inTime := s.order(t, s.ada), s.order(t, s.ada)
	_, err := s.deps.Pool.Exec(t.Context(),
		`UPDATE orders SET expires_at = now() - interval '1 second' WHERE id = $1`, expired)
	if err != nil {
		t.Fatalf("let the order's time run out = %v, want nil", err)
	}
	s.runJob(t, "order.expire")
	wantCancelled(expired, contract.ReasonExpired)
	if state := field(t, s.do("GET", "/v1/orders/"+inTime, "", s.ada.token), "state"); state != "pending" {
		t.Errorf("an order in its time = %v, want pending", state)
	}
}

// The relay puts the event of a checkout on the order module's stream, in the trace of the request that made it.
func TestServiceRelays(t *testing.T) {
	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	s := newShop(t)
	s.setItem(t, s.addProduct(t, "MUG-01", 1250, 7, s.staff), 1, s.ada.token)
	body := fmt.Sprintf(`{"address_id":%q}`, s.ada.addressID)
	placed := send(s.handler, "POST", "/v1/checkout", body, map[string]string{
		"Authorization":   "Bearer " + s.ada.token,
		"Idempotency-Key": "traced",
		"Traceparent":     "00-" + traceID + "-00f067aa0ba902b7-01",
	})
	wantStatus(t, placed, 201, "check out")
	length := func() int64 { return s.deps.Redis.XLen(t.Context(), contract.Stream).Val() }
	if length() != 0 {
		t.Fatalf("events before the relay runs = %d, want 0", length())
	}

	stop := run(t, s.service.Relays())
	eventually(t, "the event on "+contract.Stream, func() bool { return length() == 1 })
	stop()

	entries, err := s.deps.Redis.XRange(t.Context(), contract.Stream, "-", "+").Result()
	if err != nil {
		t.Fatalf("XRANGE = %v, want nil", err)
	}
	event := entries[0].Values
	payload, traceparent := fmt.Sprint(event["payload"]), fmt.Sprint(event["traceparent"])
	if event["type"] != contract.TypeOrderPlaced || !strings.Contains(payload, field(t, placed, "id").(string)) {
		t.Errorf("event = %v %s, want %s of the order", event["type"], payload, contract.TypeOrderPlaced)
	}
	if !strings.HasPrefix(traceparent, "00-"+traceID+"-") {
		t.Errorf("traceparent = %s, want the trace %s", traceparent, traceID)
	}
}

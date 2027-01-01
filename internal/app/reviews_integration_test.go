//go:build integration

package app_test

import (
	"strings"
	"testing"
)

// A customer reviews a product once, from the moment an order with it was delivered to them, and anyone reads the
// review with its author's name. A customer who never received it cannot review it.
func TestServiceReviews(t *testing.T) {
	s := newShop(t)
	provider := s.startProvider(t)
	s.startWorkers(t)
	mug, orderID := s.payOrder(t, provider)
	target, review := "/v1/products/"+mug+"/reviews", `{"rating":5,"body":"Keeps the tea warm."}`
	fulfil := func(step, body string) {
		t.Helper()
		wantStatus(t, s.do("POST", "/v1/orders/"+orderID+"/"+step, body, s.staff), 200, step)
	}

	fulfil("ship", `{"tracking":"JNE 0042"}`)
	wantProblem(t, s.do("POST", target, review, s.ada.token), 403, "review_not_allowed", "review before the delivery")
	fulfil("deliver", "")
	wantStatus(t, s.do("POST", target, review, s.ada.token), 201, "review")
	wantProblem(t, s.do("POST", target, review, s.ada.token), 409, "review_exists", "review again")
	grace := s.addCustomer(t, "grace")
	wantProblem(t, s.do("POST", target, review, grace.token), 403, "review_not_allowed", "review as another customer")
	wantProblem(t, s.do("POST", target, review, ""), 401, "unauthenticated", "review signed out")

	reviews := s.do("GET", target, "", "")
	wantStatus(t, reviews, 200, "read the reviews")
	items, _ := field(t, reviews, "items").([]any)
	if len(items) != 1 {
		t.Fatalf("reviews = %s, want one", reviews.Body)
	}
	got, _ := items[0].(map[string]any)
	if got["author"] != "Test user" || got["rating"] != 5.0 || got["body"] != "Keeps the tea warm." {
		t.Errorf("review = %v, want ada's under the name of the account", got)
	}
	if _, named := got["account_id"]; named {
		t.Errorf("review = %v, want no account ID", got)
	}
	s.settle(t)
	email := s.mailed(t, "ada@example.com", "notification.order_delivery")
	if !strings.Contains(email, "review") {
		t.Errorf("email = %s, want it to ask for a review", email)
	}
}

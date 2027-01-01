//go:build integration

package app_test

import (
	"slices"
	"strings"
	"testing"

	goredis "github.com/redis/go-redis/v9"

	inventorycontract "github.com/snykk/go-rest-boilerplate/internal/modules/inventory/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
	paymentcontract "github.com/snykk/go-rest-boilerplate/internal/modules/payment/contract"
)

// startWorkers runs the relays and the consumers beside the test.
func (s *shop) startWorkers(t *testing.T) {
	t.Helper()
	run(t, s.service.Consumers())
	run(t, s.service.Relays())
}

// settle waits until every event stored so far, and those that come of them, are published and handled by the groups
// that read them. It looks at the payments' and the orders' events twice, since those of each cause some of the
// other's, and at the stock's last, since the orders' cause them.
func (s *shop) settle(t *testing.T) {
	t.Helper()
	eventually(t, "no event waiting and no group behind", func() bool {
		payments := func() bool { return s.sent(t, "payment_outbox") && s.caughtUp(t, paymentcontract.Stream, 1) }
		orders := func() bool { return s.sent(t, "order_outbox") && s.caughtUp(t, contract.Stream, 6) }
		stock := func() bool { return s.sent(t, "inventory_outbox") && s.caughtUp(t, inventorycontract.Stream, 1) }
		return payments() && orders() && payments() && orders() && stock()
	})
}

// sent reports whether the outbox table holds no event that is not published yet.
func (s *shop) sent(t *testing.T, table string) bool {
	t.Helper()
	var waiting int
	err := s.deps.Pool.QueryRow(t.Context(), `SELECT count(*) FROM `+table+` WHERE sent_at IS NULL`).Scan(&waiting)
	if err != nil {
		t.Fatalf("count waiting events = %v, want nil", err)
	}
	return waiting == 0
}

// caughtUp reports whether the stream has count groups and each has handled all of it.
func (s *shop) caughtUp(t *testing.T, stream string, count int) bool {
	t.Helper()
	groups, err := s.deps.Redis.XInfoGroups(t.Context(), stream).Result()
	behind := func(group goredis.XInfoGroup) bool { return group.Lag != 0 || group.Pending != 0 }
	return err == nil && len(groups) == count && !slices.ContainsFunc(groups, behind)
}

// publishAgain puts the last event on the orders' stream there once more, as a relay that stopped halfway does.
func (s *shop) publishAgain(t *testing.T) {
	t.Helper()
	s.publishLast(t, contract.Stream)
}

// publishLast puts the last event on the stream there once more.
func (s *shop) publishLast(t *testing.T, stream string) {
	t.Helper()
	entries, err := s.deps.Redis.XRevRangeN(t.Context(), stream, "+", "-", 1).Result()
	if err != nil || len(entries) != 1 {
		t.Fatalf("XREVRANGE = %d entries, %v, want 1", len(entries), err)
	}
	again := &goredis.XAddArgs{Stream: stream, Values: entries[0].Values}
	if err := s.deps.Redis.XAdd(t.Context(), again).Err(); err != nil {
		t.Fatalf("XADD = %v, want nil", err)
	}
}

// publishAllAgain puts every event on the orders' stream there once more, in their order.
func (s *shop) publishAllAgain(t *testing.T) {
	t.Helper()
	entries, err := s.deps.Redis.XRange(t.Context(), contract.Stream, "-", "+").Result()
	if err != nil {
		t.Fatalf("XRANGE = %v, want nil", err)
	}
	for _, entry := range entries {
		again := &goredis.XAddArgs{Stream: contract.Stream, Values: entry.Values}
		if err := s.deps.Redis.XAdd(t.Context(), again).Err(); err != nil {
			t.Fatalf("XADD = %v, want nil", err)
		}
	}
}

// wantHeld fails the test unless the order's stock and its voucher are in these states.
func (s *shop) wantHeld(t *testing.T, orderID, step, stock, voucher string) {
	t.Helper()
	var reservation, hold string
	err := s.deps.Pool.QueryRow(t.Context(),
		`SELECT (SELECT state FROM reservations WHERE order_id = $1), (SELECT state FROM voucher_holds WHERE order_id = $1)`,
		orderID).Scan(&reservation, &hold)
	if err != nil {
		t.Fatalf("%s: select states = %v, want nil", step, err)
	}
	if reservation != stock || hold != voucher {
		t.Errorf("%s: reservation %s, voucher %s, want %s and %s", step, reservation, hold, stock, voucher)
	}
}

// letExpire lets the time of everything the table holds run out.
func (s *shop) letExpire(t *testing.T, tables ...string) {
	t.Helper()
	for _, table := range tables {
		statement := `UPDATE ` + table + ` SET expires_at = now() - interval '1 second'`
		if _, err := s.deps.Pool.Exec(t.Context(), statement); err != nil {
			t.Fatalf("let %s expire = %v, want nil", table, err)
		}
	}
}

// orderMugs puts two of the seven mugs in ada's cart and checks them out with a voucher. It returns the IDs of the
// product and the order.
func (s *shop) orderMugs(t *testing.T) (mug, orderID string) {
	t.Helper()
	mug = s.addProduct(t, "MUG-01", 1250, 7, s.staff)
	s.create(t, "/v1/vouchers", voucherBody("WELCOME10"), s.staff)
	s.setItem(t, mug, 2, s.ada.token)
	placed := s.checkout(s.ada, "mugs", "WELCOME10")
	wantStatus(t, placed, 201, "check out")
	return mug, field(t, placed, "id").(string)
}

// A placed order keeps its stock and its voucher past the time the checkout held them for, and takes its units, once,
// out of the cart, where what the customer added meanwhile stays. Cancelled, it gives the stock and the voucher back.
func TestServiceConsumers(t *testing.T) {
	s := newShop(t)
	mug, orderID := s.orderMugs(t)
	s.setItem(t, mug, 5, s.ada.token)
	s.wantHeld(t, orderID, "before the event", "held", "held")

	s.startWorkers(t)
	s.settle(t)
	s.wantHeld(t, orderID, "after the event", "ordered", "ordered")
	s.wantCart(t, s.ada.token, "after the event", 1, 3750)

	s.publishAgain(t)
	s.settle(t)
	s.wantCart(t, s.ada.token, "after the event came again", 1, 3750)

	s.letExpire(t, "reservations", "voucher_holds")
	s.runJob(t, "inventory.release-expired")
	s.runJob(t, "voucher.release-expired")
	s.wantHeld(t, orderID, "after the jobs", "ordered", "ordered")
	s.wantAvailable(t, mug, "after the jobs", 5)

	wantStatus(t, s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.ada.token), 200, "cancel")
	s.settle(t)
	s.wantHeld(t, orderID, "after the cancel", "released", "released")
	s.wantAvailable(t, mug, "after the cancel", 7)
	s.wantVoucherUse(t, "after the cancel", 0)
}

// An order nobody pays is cancelled once its time is over, its stock and its voucher are given back, and its customer
// is told why.
func TestServiceExpiresOrders(t *testing.T) {
	s := newShop(t)
	mug, orderID := s.orderMugs(t)
	s.startWorkers(t)
	s.settle(t)

	s.letExpire(t, "orders")
	s.runJob(t, "order.expire")
	s.settle(t)

	if state := field(t, s.do("GET", "/v1/orders/"+orderID, "", s.ada.token), "state"); state != "cancelled" {
		t.Errorf("order = %v, want cancelled", state)
	}
	s.wantHeld(t, orderID, "after the expiry", "released", "released")
	s.wantAvailable(t, mug, "after the expiry", 7)
	s.wantVoucherUse(t, "after the expiry", 0)
	s.wantMailed(t, "ada@example.com", "notification.order_cancellation", "after the expiry", 1)
	email := s.mailed(t, "ada@example.com", "notification.order_cancellation")
	if !strings.Contains(email, orderID+" was cancelled because it was not paid in time") {
		t.Errorf("email = %s, want it to say which order was cancelled and why", email)
	}
}

// What a checkout held before it died, with no order to show for it, is released once its time is over, not before.
func TestServiceReleasesDeadCheckouts(t *testing.T) {
	s := newShop(t)
	mug, orderID := s.orderMugs(t)
	for _, table := range []string{"order_outbox", "orders"} {
		if _, err := s.deps.Pool.Exec(t.Context(), `DELETE FROM `+table); err != nil {
			t.Fatalf("delete from %s = %v, want nil", table, err)
		}
	}
	sweep := func() {
		t.Helper()
		s.runJob(t, "inventory.release-expired")
		s.runJob(t, "voucher.release-expired")
	}

	sweep()
	s.wantHeld(t, orderID, "in its time", "held", "held")

	s.letExpire(t, "reservations", "voucher_holds")
	sweep()
	s.wantHeld(t, orderID, "after its time", "released", "released")
	s.wantAvailable(t, mug, "after its time", 7)
	s.wantVoucherUse(t, "after its time", 0)
}

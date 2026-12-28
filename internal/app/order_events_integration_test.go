//go:build integration

package app_test

import (
	"testing"

	goredis "github.com/redis/go-redis/v9"

	"github.com/snykk/go-rest-boilerplate/internal/modules/order/contract"
)

// startWorkers runs the relays and the consumers beside the test.
func (s *shop) startWorkers(t *testing.T) {
	t.Helper()
	run(t, s.service.Consumers())
	run(t, s.service.Relays())
}

// settle waits until every event stored so far is published and handled by the groups that read the orders' stream.
func (s *shop) settle(t *testing.T) {
	t.Helper()
	eventually(t, "no event waiting and no group behind", func() bool {
		var waiting int
		err := s.deps.Pool.QueryRow(t.Context(), `SELECT count(*) FROM order_outbox WHERE sent_at IS NULL`).Scan(&waiting)
		if err != nil {
			t.Fatalf("count waiting events = %v, want nil", err)
		}
		groups, err := s.deps.Redis.XInfoGroups(t.Context(), contract.Stream).Result()
		if err != nil || waiting > 0 || len(groups) != 3 {
			return false
		}
		for _, group := range groups {
			if group.Lag != 0 || group.Pending != 0 {
				return false
			}
		}
		return true
	})
}

// wantHeld fails the test unless the order's stock and its voucher are in state.
func (s *shop) wantHeld(t *testing.T, orderID, step, state string) {
	t.Helper()
	var reservation, hold string
	err := s.deps.Pool.QueryRow(t.Context(),
		`SELECT (SELECT state FROM reservations WHERE order_id = $1), (SELECT state FROM voucher_holds WHERE order_id = $1)`,
		orderID).Scan(&reservation, &hold)
	if err != nil {
		t.Fatalf("%s: select states = %v, want nil", step, err)
	}
	if reservation != state || hold != state {
		t.Errorf("%s: reservation %s, voucher %s, want both %s", step, reservation, hold, state)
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
	s.wantHeld(t, orderID, "before the event", "held")

	s.startWorkers(t)
	s.settle(t)
	s.wantHeld(t, orderID, "after the event", "ordered")
	s.wantCart(t, s.ada.token, "after the event", 1, 3750)

	entries, err := s.deps.Redis.XRange(t.Context(), contract.Stream, "-", "+").Result()
	if err != nil || len(entries) != 1 {
		t.Fatalf("XRANGE = %d entries, %v, want 1", len(entries), err)
	}
	again := &goredis.XAddArgs{Stream: contract.Stream, Values: entries[0].Values}
	if err := s.deps.Redis.XAdd(t.Context(), again).Err(); err != nil {
		t.Fatalf("XADD = %v, want nil", err)
	}
	s.settle(t)
	s.wantCart(t, s.ada.token, "after the event came again", 1, 3750)

	s.letExpire(t, "reservations", "voucher_holds")
	s.runJob(t, "inventory.release-expired")
	s.runJob(t, "voucher.release-expired")
	s.wantHeld(t, orderID, "after the jobs", "ordered")
	s.wantAvailable(t, mug, "after the jobs", 5)

	wantStatus(t, s.do("POST", "/v1/orders/"+orderID+"/cancel", "", s.ada.token), 200, "cancel")
	s.settle(t)
	s.wantHeld(t, orderID, "after the cancel", "released")
	s.wantAvailable(t, mug, "after the cancel", 7)
	s.wantVoucherUse(t, "after the cancel", 0)
}

// An order nobody pays is cancelled once its time is over, and its stock and its voucher are given back.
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
	s.wantHeld(t, orderID, "after the expiry", "released")
	s.wantAvailable(t, mug, "after the expiry", 7)
	s.wantVoucherUse(t, "after the expiry", 0)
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
	s.wantHeld(t, orderID, "in its time", "held")

	s.letExpire(t, "reservations", "voucher_holds")
	sweep()
	s.wantHeld(t, orderID, "after its time", "released")
	s.wantAvailable(t, mug, "after its time", 7)
	s.wantVoucherUse(t, "after its time", 0)
}

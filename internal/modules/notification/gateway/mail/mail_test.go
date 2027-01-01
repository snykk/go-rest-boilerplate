package mail_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/gateway/mail"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
)

const service = "Advanced Store"

var ada = domain.Customer{Name: "Ada <3", Email: "ada@example.com"}

// OrderConfirmation sends one email whose text and HTML both list the products with what they cost, and the total. The
// discount is there only when the order has one, and markup in a name is escaped in the HTML.
func TestMailOrderConfirmation(t *testing.T) {
	order := domain.PaidOrder{
		ID: "order-1",
		Lines: []domain.Line{
			{Product: "Mug & saucer", Quantity: 2, UnitPrice: 1250},
			{Product: "Bowl", Quantity: 1, UnitPrice: 500},
		},
		Subtotal: 3000,
		Total:    3000,
		Currency: "USD",
	}
	discounted := order
	discounted.Discount, discounted.Total = 305, 2695
	tCases := []struct {
		name         string
		order        domain.PaidOrder
		want         []string
		wantDiscount bool
	}{
		{name: "an order", order: order, want: []string{"USD 30.00"}},
		{
			name:         "an order with a discount",
			order:        discounted,
			want:         []string{"USD 30.00", "-USD 3.05", "USD 26.95"},
			wantDiscount: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var sender mailer.Recorder

			if err := newMail(t, &sender).OrderConfirmation(t.Context(), ada, tc.order); err != nil {
				t.Fatalf("OrderConfirmation = %v, want nil", err)
			}

			got := oneMessage(t, sender.Messages(), "notification.order_confirmation")
			wants := append([]string{"order-1", "USD 25.00", "1 x Bowl", "USD 5.00"}, tc.want...)
			wantContains(t, "text", got.Text, append(wants, "Hello Ada <3", "2 x Mug & saucer")...)
			wantContains(t, "HTML", got.HTML, append(wants, "Hello Ada &lt;3", "2 x Mug &amp; saucer", service)...)
			for part, body := range map[string]string{"text": got.Text, "HTML": got.HTML} {
				if strings.Contains(body, "Discount") != tc.wantDiscount {
					t.Errorf("message %s = %q, want a discount: %t", part, body, tc.wantDiscount)
				}
			}
		})
	}
}

// OrderCancellation sends one email whose text and HTML both say why the order was cancelled, or only that it was when
// the reason has no words.
func TestMailOrderCancellation(t *testing.T) {
	tCases := []struct {
		name   string
		reason domain.Reason
		want   string
	}{
		{name: "not paid in time", reason: domain.ReasonNotPaid, want: "was cancelled because it was not paid in time."},
		{name: "by the customer", reason: domain.ReasonCustomer, want: "was cancelled as you asked."},
		{name: "by staff", reason: domain.ReasonStaff, want: "was cancelled by our staff."},
		{name: "for an unknown reason", reason: domain.ReasonUnknown, want: "was cancelled."},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var sender mailer.Recorder
			order := domain.CancelledOrder{ID: "order-1", Reason: tc.reason}

			if err := newMail(t, &sender).OrderCancellation(t.Context(), ada, order); err != nil {
				t.Fatalf("OrderCancellation = %v, want nil", err)
			}

			got := oneMessage(t, sender.Messages(), "notification.order_cancellation")
			wantContains(t, "text", got.Text, "Hello Ada <3", "Your order order-1 "+tc.want)
			wantContains(t, "HTML", got.HTML, "Hello Ada &lt;3", "Your order order-1 "+tc.want, service)
		})
	}
}

// OrderShipment sends one email whose text and HTML both say how to follow the order. Markup in the tracking is escaped
// in the HTML.
func TestMailOrderShipment(t *testing.T) {
	var sender mailer.Recorder
	order := domain.ShippedOrder{ID: "order-1", Tracking: "JNE <0042>"}

	if err := newMail(t, &sender).OrderShipment(t.Context(), ada, order); err != nil {
		t.Fatalf("OrderShipment = %v, want nil", err)
	}

	got := oneMessage(t, sender.Messages(), "notification.order_shipment")
	wantContains(t, "text", got.Text, "Hello Ada <3", "Your order order-1 is on its way", "JNE <0042>")
	wantContains(t, "HTML", got.HTML, "Hello Ada &lt;3", "Your order order-1 is on its way", "JNE &lt;0042&gt;",
		"because of an order you placed with "+service+".")
}

// OrderDelivery sends one email whose text and HTML both name the products that were delivered, and say that they can
// be reviewed.
func TestMailOrderDelivery(t *testing.T) {
	var sender mailer.Recorder
	order := domain.DeliveredOrder{ID: "order-1", Products: []string{"Mug & saucer", "Bowl"}}

	if err := newMail(t, &sender).OrderDelivery(t.Context(), ada, order); err != nil {
		t.Fatalf("OrderDelivery = %v, want nil", err)
	}

	got := oneMessage(t, sender.Messages(), "notification.order_delivery")
	wantContains(t, "text", got.Text, "Hello Ada <3", "Your order order-1 was delivered", "- Mug & saucer\n- Bowl\n",
		"You can now review what you received.")
	wantContains(t, "HTML", got.HTML, "Hello Ada &lt;3", "Your order order-1 was delivered",
		"<li>Mug &amp; saucer</li>", "<li>Bowl</li>", "You can now review what you received.", service)
}

// OrderRefund sends one email whose text and HTML both say which order was cancelled and what went back.
func TestMailOrderRefund(t *testing.T) {
	var sender mailer.Recorder
	order := domain.RefundedOrder{ID: "order-1", Amount: 2250, Currency: "USD"}

	if err := newMail(t, &sender).OrderRefund(t.Context(), ada, order); err != nil {
		t.Fatalf("OrderRefund = %v, want nil", err)
	}

	got := oneMessage(t, sender.Messages(), "notification.order_refund")
	wantContains(t, "text", got.Text, "Hello Ada <3", "Your order order-1 was cancelled", "USD 22.50 back to you")
	wantContains(t, "HTML", got.HTML, "Hello Ada &lt;3", "Your order order-1 was cancelled", "USD 22.50", service)
}

// BackInStock sends one email whose text and HTML both name the product. The HTML says why it came, which is no
// order.
func TestMailBackInStock(t *testing.T) {
	var sender mailer.Recorder

	if err := newMail(t, &sender).BackInStock(t.Context(), ada, "Mug & saucer"); err != nil {
		t.Fatalf("BackInStock = %v, want nil", err)
	}

	got := oneMessage(t, sender.Messages(), "notification.back_in_stock")
	wantContains(t, "text", got.Text, "Hello Ada <3", "Mug & saucer is back in stock.")
	wantContains(t, "HTML", got.HTML, "Hello Ada &lt;3", "Mug &amp; saucer</strong> is back in stock.",
		"because you asked "+service+" to tell you about a product.")
}

// refusing is a mail server that takes nothing.
type refusing struct{ err error }

func (r refusing) Send(context.Context, mailer.Message) error { return r.err }

// An email the mail server refuses is an error, which names the kind of email and not its customer.
func TestMailSendFails(t *testing.T) {
	errDown := errors.New("dial tcp: connection refused")

	err := newMail(t, refusing{err: errDown}).OrderCancellation(t.Context(), ada, domain.CancelledOrder{ID: "order-1"})

	if !errors.Is(err, errDown) || !strings.Contains(err.Error(), "notification.order_cancellation") {
		t.Errorf("OrderCancellation = %v, want %v with the kind of the email", err, errDown)
	}
	if strings.Contains(err.Error(), ada.Email) || strings.Contains(err.Error(), ada.Name) {
		t.Errorf("OrderCancellation = %v, want neither the name nor the address", err)
	}
}

// newMail returns a Mail in the name of service that sends with sender.
func newMail(t *testing.T, sender mailer.Sender) *mail.Mail {
	t.Helper()
	got, err := mail.NewMail(sender, service)
	if err != nil {
		t.Fatalf("NewMail = %v, want nil", err)
	}
	return got
}

// oneMessage fails the test unless messages hold one message, of kind and to ada, with a subject, and returns it.
func oneMessage(t *testing.T, messages []mailer.Message, kind string) mailer.Message {
	t.Helper()
	if len(messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(messages))
	}
	got := messages[0]
	if got.Kind != kind || got.To != ada.Email || got.Subject == "" {
		t.Errorf("message = %s to %s with subject %q, want %s to %s with a subject",
			got.Kind, got.To, got.Subject, kind, ada.Email)
	}
	return got
}

// wantContains fails the test unless body, the part of a message named part, contains each of wants.
func wantContains(t *testing.T, part, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("message %s = %q, want it to contain %q", part, body, want)
		}
	}
}

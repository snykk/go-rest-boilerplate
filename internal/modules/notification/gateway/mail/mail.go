// Package mail writes the notification module's emails, as plain text with an HTML version, from the templates in
// templates/, and sends them with the platform mailer.
package mail

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	htmltemplate "html/template"
	"io/fs"
	"strings"
	texttemplate "text/template"

	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification/usecase"
	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
)

//go:embed templates
var templateFiles embed.FS

// What the emails are about when the templates are tried.
const (
	sampleOrder   = "sample-order-0042"
	sampleProduct = "sample-product-0042"
)

// reasons is how an email says why an order was cancelled, after "was cancelled". A reason that is not in it is left
// out of the email.
var reasons = map[domain.Reason]string{
	domain.ReasonNotPaid:  "because it was not paid in time",
	domain.ReasonCustomer: "as you asked",
	domain.ReasonStaff:    "by our staff",
}

// Mail sends the emails, each with a plain subject, a plain-text body and an HTML version in a shared layout. It logs
// nothing, and its errors never repeat a name, an address or a body. It is safe for concurrent use when its sender is.
type Mail struct {
	sender       mailer.Sender
	service      string
	confirmation message
	cancellation message
	shipment     message
	delivery     message
	refund       message
	backInStock  message
}

var _ usecase.Mail = (*Mail)(nil)

// message is one kind of email: the kind its log records name, its subject and its two templates.
type message struct {
	kind    string
	subject string
	html    *htmltemplate.Template
	text    *texttemplate.Template
}

// content is what the templates of an email are executed with. Amounts are as amount writes them.
type content struct {
	Service  string
	Name     string
	OrderID  string
	Lines    []line
	Subtotal string
	// Discount is empty for an order without one.
	Discount string
	Total    string
	// Reason is empty for a reason without words.
	Reason   string
	Tracking string
	// Products are names alone, for an email that tells no amounts.
	Products []string
	// Refund is what went back to the customer.
	Refund string
	// Product is the name of the product an email is about that is not about an order.
	Product string
}

type line struct {
	Product  string
	Quantity int
	Total    string
}

// NewMail returns a Mail that sends with sender, in the name of service, which every email shows. It parses the
// templates once and tries each of them, and returns an error when one is missing, does not parse, names a value an
// email does not have, or leaves the order or the product it is about out of a part.
func NewMail(sender mailer.Sender, service string) (*Mail, error) {
	return newMail(sender, service, templateFiles)
}

func newMail(sender mailer.Sender, service string, files fs.FS) (*Mail, error) {
	confirmation, err := parseMessage(files, "order_confirmation", "Your order is confirmed", sampleOrder)
	if err != nil {
		return nil, err
	}
	cancellation, err := parseMessage(files, "order_cancellation", "Your order was cancelled", sampleOrder)
	if err != nil {
		return nil, err
	}
	shipment, err := parseMessage(files, "order_shipment", "Your order is on its way", sampleOrder)
	if err != nil {
		return nil, err
	}
	delivery, err := parseMessage(files, "order_delivery", "Your order was delivered", sampleOrder)
	if err != nil {
		return nil, err
	}
	refund, err := parseMessage(files, "order_refund", "Your money is on its way back", sampleOrder)
	if err != nil {
		return nil, err
	}
	backInStock, err := parseMessage(files, "back_in_stock", "A product you asked about is back in stock", sampleProduct)
	if err != nil {
		return nil, err
	}
	return &Mail{
		sender:       sender,
		service:      service,
		confirmation: confirmation,
		cancellation: cancellation,
		shipment:     shipment,
		delivery:     delivery,
		refund:       refund,
		backInStock:  backInStock,
	}, nil
}

// parseMessage parses the templates of the email named name, templates/<name>.txt and templates/<name>.html inside
// templates/layout.html, and tries them with sample content. about is the sample that both parts must show: sampleOrder
// or sampleProduct.
func parseMessage(files fs.FS, name, subject, about string) (message, error) {
	html, err := htmltemplate.ParseFS(files, "templates/layout.html", "templates/"+name+".html")
	if err != nil {
		return message{}, fmt.Errorf("mail: parse the HTML templates of %s: %w", name, err)
	}
	text, err := texttemplate.ParseFS(files, "templates/"+name+".txt")
	if err != nil {
		return message{}, fmt.Errorf("mail: parse the text template of %s: %w", name, err)
	}

	parsed := message{
		kind:    "notification." + name,
		subject: subject,
		html:    html,
		text:    text,
	}
	if err := parsed.try(about); err != nil {
		return message{}, fmt.Errorf("mail: try the templates of %s: %w", name, err)
	}
	return parsed, nil
}

// try renders the email with sample content and reports an error unless both parts show about.
func (m message) try(about string) error {
	text, html, err := m.render(content{
		OrderID:  sampleOrder,
		Lines:    []line{{}},
		Discount: "USD 1.00",
		Reason:   "as you asked",
		Products: []string{"Mug"},
		Product:  sampleProduct,
	})
	if err != nil {
		return err
	}
	if !strings.Contains(text, about) || !strings.Contains(html, about) {
		return errors.New("a part leaves out what the email is about")
	}
	return nil
}

func (m message) render(data content) (text, html string, err error) {
	var textBody, htmlBody bytes.Buffer
	if err := m.text.Execute(&textBody, data); err != nil {
		return "", "", err
	}
	if err := m.html.Execute(&htmlBody, data); err != nil {
		return "", "", err
	}
	return textBody.String(), htmlBody.String(), nil
}

// OrderConfirmation sends an email of kind notification.order_confirmation: what the customer bought and what it cost.
func (m *Mail) OrderConfirmation(ctx context.Context, customer domain.Customer, order domain.PaidOrder) error {
	data := content{
		OrderID:  order.ID,
		Lines:    make([]line, len(order.Lines)),
		Subtotal: amount(order.Subtotal, order.Currency),
		Total:    amount(order.Total, order.Currency),
	}
	for i, ordered := range order.Lines {
		data.Lines[i] = line{
			Product:  ordered.Product,
			Quantity: ordered.Quantity,
			Total:    amount(ordered.Total(), order.Currency),
		}
	}
	if order.Discount > 0 {
		data.Discount = amount(order.Discount, order.Currency)
	}
	return m.send(ctx, customer, m.confirmation, data)
}

// OrderCancellation sends an email of kind notification.order_cancellation: which order was cancelled, and why.
func (m *Mail) OrderCancellation(ctx context.Context, customer domain.Customer, order domain.CancelledOrder) error {
	return m.send(ctx, customer, m.cancellation, content{OrderID: order.ID, Reason: reasons[order.Reason]})
}

// OrderShipment sends an email of kind notification.order_shipment: which order is on its way, and how to follow it.
func (m *Mail) OrderShipment(ctx context.Context, customer domain.Customer, order domain.ShippedOrder) error {
	return m.send(ctx, customer, m.shipment, content{OrderID: order.ID, Tracking: order.Tracking})
}

// OrderDelivery sends an email of kind notification.order_delivery: which order was delivered, and what was in it.
func (m *Mail) OrderDelivery(ctx context.Context, customer domain.Customer, order domain.DeliveredOrder) error {
	return m.send(ctx, customer, m.delivery, content{OrderID: order.ID, Products: order.Products})
}

// OrderRefund sends an email of kind notification.order_refund: which order was cancelled, and what went back.
func (m *Mail) OrderRefund(ctx context.Context, customer domain.Customer, order domain.RefundedOrder) error {
	return m.send(ctx, customer, m.refund, content{OrderID: order.ID, Refund: amount(order.Amount, order.Currency)})
}

// BackInStock sends an email of kind notification.back_in_stock: the product the customer asked about is available.
func (m *Mail) BackInStock(ctx context.Context, customer domain.Customer, product string) error {
	return m.send(ctx, customer, m.backInStock, content{Product: product})
}

// send sends outgoing to the customer, written with data, and waits until the mail server took it.
func (m *Mail) send(ctx context.Context, customer domain.Customer, outgoing message, data content) error {
	data.Service, data.Name = m.service, customer.Name
	text, html, err := outgoing.render(data)
	if err != nil {
		return errstack.Wrap(err, "render "+outgoing.kind)
	}
	return errstack.Wrap(m.sender.Send(ctx, mailer.Message{
		To:      customer.Email,
		Subject: outgoing.subject,
		Text:    text,
		HTML:    html,
		Kind:    outgoing.kind,
	}), "send "+outgoing.kind)
}

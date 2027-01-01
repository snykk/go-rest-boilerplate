package mail

import (
	"os"
	"testing"
	"testing/fstest"

	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
)

// newMail refuses a set of templates in which one is missing, does not parse, names a value an email does not have, or
// leaves out the order or the product it is about.
func TestNewMail(t *testing.T) {
	replace := func(path, text string) func(files fstest.MapFS) {
		return func(files fstest.MapFS) { files[path] = &fstest.MapFile{Data: []byte(text)} }
	}
	tCases := []struct {
		name    string
		change  func(files fstest.MapFS)
		wantErr bool
	}{
		{name: "the embedded templates", change: func(fstest.MapFS) {}},
		{
			name:    "a missing template",
			change:  func(files fstest.MapFS) { delete(files, "templates/order_confirmation.html") },
			wantErr: true,
		},
		{
			name:    "a template that does not parse",
			change:  replace("templates/order_cancellation.txt", "{{.OrderID"),
			wantErr: true,
		},
		{
			name:    "a template that names a missing value",
			change:  replace("templates/order_cancellation.txt", "{{.OrderID}} {{.City}}"),
			wantErr: true,
		},
		{
			name:    "a missing template of another email",
			change:  func(files fstest.MapFS) { delete(files, "templates/order_delivery.txt") },
			wantErr: true,
		},
		{
			name:    "a template that leaves out the order",
			change:  replace("templates/order_confirmation.txt", "Thank you."),
			wantErr: true,
		},
		{
			name:    "a template that leaves out the product",
			change:  replace("templates/back_in_stock.txt", "{{.OrderID}} is back."),
			wantErr: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			files := fstest.MapFS{}
			for _, name := range []string{
				"layout.html", "order_confirmation.html", "order_confirmation.txt", "order_cancellation.html",
				"order_cancellation.txt", "order_shipment.html", "order_shipment.txt", "order_delivery.html",
				"order_delivery.txt", "order_refund.html", "order_refund.txt", "back_in_stock.html", "back_in_stock.txt",
			} {
				data, err := os.ReadFile("templates/" + name)
				if err != nil {
					t.Fatalf("ReadFile = %v, want nil", err)
				}
				files["templates/"+name] = &fstest.MapFile{Data: data}
			}
			tc.change(files)

			_, err := newMail(&mailer.Recorder{}, "Store", files)

			if (err != nil) != tc.wantErr {
				t.Errorf("newMail = %v, want an error: %t", err, tc.wantErr)
			}
		})
	}
}

// amount writes as many decimals as the currency has.
func TestAmount(t *testing.T) {
	tCases := []struct {
		name  string
		minor int64
		code  string
		want  string
	}{
		{name: "two decimals", minor: 2250, code: "USD", want: "USD 22.50"},
		{name: "less than one unit", minor: 5, code: "USD", want: "USD 0.05"},
		{name: "nothing", minor: 0, code: "USD", want: "USD 0.00"},
		{name: "no decimals", minor: 2250, code: "JPY", want: "JPY 2250"},
		{name: "three decimals", minor: 2250, code: "KWD", want: "KWD 2.250"},
		{name: "an unknown currency", minor: 2250, code: "ZZZ", want: "ZZZ 22.50"},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := amount(tc.minor, tc.code); got != tc.want {
				t.Errorf("amount = %q, want %q", got, tc.want)
			}
		})
	}
}

//go:build integration

package main

import (
	"log/slog"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/snykk/go-rest-boilerplate/internal/app"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
	"github.com/snykk/go-rest-boilerplate/internal/platform/telemetry"
	"github.com/snykk/go-rest-boilerplate/internal/testenv"
	"github.com/snykk/go-rest-boilerplate/migrations"
)

// content is what the seed leaves in the database.
type content struct {
	Staff      int
	Customers  int
	Addresses  int
	Categories int
	Children   int // the categories with a parent
	Products   int
	Stocked    int // the products with units available
	Units      int // the units on hand of all products
	Vouchers   int
}

type fixture struct {
	config   app.Config
	deps     app.Deps
	accounts Accounts
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	config, err := app.LoadConfig(mapSource(map[string]string{
		"DATABASE_URL":             "postgres://unused", // the pool comes from testenv
		"REDIS_URL":                "redis://unused",    // the client comes from testenv
		"ACCOUNT_JWT_SECRET":       "0123456789abcdef0123456789abcdef",
		"ACCOUNT_BCRYPT_COST":      "10",
		"PAYMENT_PROVIDER_API_KEY": "provider-key",
		"PAYMENT_WEBHOOK_SECRET":   "webhook-secret",
	}))
	if err != nil {
		t.Fatalf("LoadConfig = %v, want nil", err)
	}
	config.Account.BcryptCost = bcrypt.MinCost
	providers, err := telemetry.New(t.Context(), telemetry.Config{Service: "test"})
	if err != nil {
		t.Fatalf("telemetry.New = %v, want nil", err)
	}

	mail := &mailer.Recorder{}
	return &fixture{
		config: config,
		deps: app.Deps{
			Log:       slog.New(slog.DiscardHandler),
			Level:     new(slog.LevelVar),
			Pool:      testenv.Postgres(t, migrations.FS),
			Redis:     testenv.Redis(t),
			Telemetry: providers,
			Mail:      mail,
			Sender:    mail,
		},
		accounts: loadAccounts(mapSource(nil)),
	}
}

// content reads what the seed left, with SQL.
func (f *fixture) content(t *testing.T) content {
	t.Helper()
	var got content
	err := f.deps.Pool.QueryRow(t.Context(), `
		SELECT
			(SELECT count(*) FROM users WHERE verified_at IS NOT NULL AND roles = '{staff}'),
			(SELECT count(*) FROM users WHERE verified_at IS NOT NULL AND roles = '{customer}'),
			(SELECT count(*) FROM addresses),
			(SELECT count(*) FROM categories),
			(SELECT count(*) FROM categories WHERE parent_id IS NOT NULL),
			(SELECT count(*) FROM products WHERE active),
			(SELECT count(*) FROM stock WHERE on_hand > reserved),
			(SELECT coalesce(sum(on_hand), 0) FROM stock),
			(SELECT count(*) FROM vouchers)`,
	).Scan(&got.Staff, &got.Customers, &got.Addresses, &got.Categories, &got.Children, &got.Products, &got.Stocked,
		&got.Units, &got.Vouchers)
	if err != nil {
		t.Fatalf("count the seeded content = %v, want nil", err)
	}
	return got
}

// Seed creates the accounts, the address, the categories, the products with their stock and the vouchers. A second run
// finds all of it in place, creates nothing and returns nil. A run after an interrupted one, which stopped at any of
// its steps, adds what is missing, and the content is the same as after an uninterrupted run. A case's interrupt is the
// SQL that turns the content of a finished run into what an interrupted one leaves; a case without one has the second
// run follow the first at once.
func TestSeed(t *testing.T) {
	want := content{
		Staff:      1,
		Customers:  1,
		Addresses:  1,
		Categories: 3,
		Children:   1,
		Products:   12,
		Stocked:    11,
		Units:      333,
		Vouchers:   2,
	}
	tCases := []struct {
		name      string
		interrupt string
	}{
		{name: "a second run creates nothing"},
		{
			name: "a run that stopped after the staff account creates the rest",
			interrupt: `
				DELETE FROM vouchers; DELETE FROM stock; DELETE FROM products;
				DELETE FROM categories WHERE parent_id IS NOT NULL; DELETE FROM categories;
				DELETE FROM addresses; DELETE FROM users WHERE roles = '{customer}'`,
		},
		{
			name: "a run that stopped between the categories creates the others",
			interrupt: `
				DELETE FROM vouchers; DELETE FROM stock; DELETE FROM products;
				DELETE FROM categories WHERE name <> 'Kitchen'`,
		},
		{
			name: "a product that was not stocked yet is stocked",
			interrupt: `
				DELETE FROM vouchers; DELETE FROM products WHERE sku LIKE 'STA-%' OR sku LIKE 'KIT-%';
				DELETE FROM stock WHERE product_id NOT IN (SELECT id FROM products WHERE sku <> 'MUG-04')`,
		},
		{name: "a product that is sold out is stocked again", interrupt: `UPDATE stock SET on_hand = 0`},
		{name: "a voucher that is missing is created", interrupt: `DELETE FROM vouchers WHERE code = 'LAST3'`},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if err := Seed(t.Context(), f.config, f.deps, f.accounts); err != nil {
				t.Fatalf("Seed = %v, want nil", err)
			}
			if got := f.content(t); got != want {
				t.Fatalf("content after the first run = %+v, want %+v", got, want)
			}
			if tc.interrupt != "" {
				if _, err := f.deps.Pool.Exec(t.Context(), tc.interrupt); err != nil {
					t.Fatalf("interrupt the run = %v, want nil", err)
				}
				if err := f.deps.Redis.FlushDB(t.Context()).Err(); err != nil {
					t.Fatalf("FLUSHDB = %v, want nil", err)
				}
				if got := f.content(t); got == want {
					t.Fatalf("content after the interruption = %+v, want it to differ", got)
				}
			}

			if err := Seed(t.Context(), f.config, f.deps, f.accounts); err != nil {
				t.Fatalf("Seed again = %v, want nil", err)
			}

			if got := f.content(t); got != want {
				t.Errorf("content after the second run = %+v, want %+v", got, want)
			}
		})
	}
}

// A product that staff took out of sale stays out of it when the seed runs again.
func TestSeedDeactivatedProduct(t *testing.T) {
	f := newFixture(t)
	if err := Seed(t.Context(), f.config, f.deps, f.accounts); err != nil {
		t.Fatalf("Seed = %v, want nil", err)
	}
	if _, err := f.deps.Pool.Exec(t.Context(), `UPDATE products SET active = false WHERE sku = 'MUG-01'`); err != nil {
		t.Fatalf("deactivate a product = %v, want nil", err)
	}

	if err := Seed(t.Context(), f.config, f.deps, f.accounts); err != nil {
		t.Fatalf("Seed again = %v, want nil", err)
	}

	if got := f.content(t); got.Products != 11 {
		t.Errorf("active products = %d, want 11", got.Products)
	}
}

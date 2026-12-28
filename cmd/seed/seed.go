package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/snykk/go-rest-boilerplate/internal/app"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account"
)

// seeder holds what the steps of Seed share.
type seeder struct {
	log      *slog.Logger
	accounts *account.Module
	api      client
	// staff and customer are the access tokens of the two accounts.
	staff    string
	customer string
}

// Seed fills the database with a small store for local development: a member of staff and a customer, both verified, an
// address for the customer, three categories, twelve products with their stock, and the vouchers WELCOME10 and LAST3.
// The accounts come from the account module's Provision. Everything else goes through the application's handler in
// process, signed in as those accounts, so every rule of the API applies.
//
// Seed skips what already exists, so it can run again: an account by its email, a category by its name, a product by
// its SKU, a voucher by its code, and the address of a customer who has one. It finishes what an interrupted run left.
// A product with nothing available gets its stock again, so another run also refills what was sold out. Seed returns
// the first error that stops it, such as a password the account module refuses, an account that exists with another
// password, or a database that cannot be reached.
func Seed(ctx context.Context, config app.Config, deps app.Deps, accounts Accounts) error {
	module, err := app.NewAccount(config, deps)
	if err != nil {
		return fmt.Errorf("build the account module: %w", err)
	}
	service, err := app.NewService(config, deps)
	if err != nil {
		return fmt.Errorf("build the application: %w", err)
	}
	s := &seeder{log: deps.Log, accounts: module, api: client{handler: service.Handler()}}

	for _, step := range []func(ctx context.Context) error{
		func(ctx context.Context) error { return s.createAccounts(ctx, accounts) },
		s.createAddress,
		s.createCatalog,
		s.createVouchers,
	} {
		if err := step(ctx); err != nil {
			return err
		}
	}
	return nil
}

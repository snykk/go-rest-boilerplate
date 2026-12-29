package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account/contract"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/domain"
	"github.com/snykk/go-rest-boilerplate/internal/modules/account/usecase"
)

// Accounts are the credentials of the two accounts Seed creates: a member of staff and a customer.
type Accounts struct {
	StaffEmail       string
	StaffPassword    string
	CustomerEmail    string
	CustomerPassword string
}

// createAccounts creates the accounts that do not exist and signs in as both.
func (s *seeder) createAccounts(ctx context.Context, accounts Accounts) error {
	var err error
	s.staff, err = s.createAccount(ctx, usecase.ProvisionInput{
		Email:       accounts.StaffEmail,
		Password:    accounts.StaffPassword,
		DisplayName: "Sam Staff",
		Roles:       []string{contract.RoleStaff},
	})
	if err != nil {
		return fmt.Errorf("the staff account: %w", err)
	}
	s.customer, err = s.createAccount(ctx, usecase.ProvisionInput{
		Email:       accounts.CustomerEmail,
		Password:    accounts.CustomerPassword,
		DisplayName: "Cleo Customer",
		Roles:       []string{contract.RoleCustomer},
	})
	if err != nil {
		return fmt.Errorf("the customer account: %w", err)
	}
	return nil
}

// createAccount creates the account unless its email is taken, and returns an access token of it.
func (s *seeder) createAccount(ctx context.Context, account usecase.ProvisionInput) (string, error) {
	_, err := s.accounts.Provision(ctx, account)
	switch {
	case errors.Is(err, domain.ErrEmailTaken):
		s.log.InfoContext(ctx, "account exists", slog.Any("roles", account.Roles))
	case err != nil:
		return "", fmt.Errorf("provision: %w", err)
	default:
		s.log.InfoContext(ctx, "account created", slog.Any("roles", account.Roles))
	}

	token, err := s.api.signIn(ctx, account.Email, account.Password)
	if err != nil {
		return "", fmt.Errorf("sign in: %w", err)
	}
	return token, nil
}

// createAddress gives the customer an address unless they have one.
func (s *seeder) createAddress(ctx context.Context) error {
	const target = "/v1/account/addresses"
	var addresses struct {
		Items []struct{} `json:"items"`
	}
	if err := s.api.do(ctx, s.customer, http.MethodGet, target, nil, &addresses, http.StatusOK); err != nil {
		return fmt.Errorf("list the customer's addresses: %w", err)
	}
	if len(addresses.Items) > 0 {
		s.log.InfoContext(ctx, "address exists")
		return nil
	}

	address := map[string]string{
		"recipient":   "Cleo Customer",
		"street":      "1 Example Street",
		"city":        "Jakarta",
		"postal_code": "10110",
	}
	if err := s.api.do(ctx, s.customer, http.MethodPost, target, address, nil, http.StatusCreated); err != nil {
		return fmt.Errorf("create the customer's address: %w", err)
	}
	s.log.InfoContext(ctx, "address created")
	return nil
}

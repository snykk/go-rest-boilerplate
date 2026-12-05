package identity_test

import (
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/modules/identity"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// New builds the module over valid settings. It returns the error of JWT settings the access tokens' issuer or
// verifier refuses, an error that never names the secret.
func TestNew(t *testing.T) {
	tCases := []struct {
		name    string
		change  func(c *identity.Config)
		wantErr bool
	}{
		{name: "valid settings build the module", change: func(*identity.Config) {}},
		{
			name:    "a secret shorter than 32 bytes is refused without being named",
			change:  func(c *identity.Config) { c.JWTSecret = config.NewSecret(secret[:31]) },
			wantErr: true,
		},
		{
			name:    "an empty issuer is refused",
			change:  func(c *identity.Config) { c.JWTIssuer = "" },
			wantErr: true,
		},
		{
			name:    "an access token lifetime that is not positive is refused",
			change:  func(c *identity.Config) { c.AccessTTL = 0 },
			wantErr: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			settings := configWith(func(c *identity.Config) {
				// The lowest cost keeps the dummy hash New makes quick.
				c.BcryptCost = 10
				tc.change(c)
			})

			module, err := identity.New(identity.Deps{
				Log:     slog.New(slog.DiscardHandler),
				Service: "Blog",
				Config:  settings,
			})

			if !tc.wantErr {
				if err != nil || module == nil {
					t.Fatalf("New = %p, %v; want a module, nil", module, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("New = nil, want an error")
			}
			if used := settings.JWTSecret.Reveal(); strings.Contains(err.Error(), used) {
				t.Errorf("New = %v, want the secret %q kept out", err, used)
			}
		})
	}
}

// RedactKeys returns the key of the verification code, code, in a new slice on each call, so a change to one
// result leaves the next as it was.
func TestModuleRedactKeys(t *testing.T) {
	module, err := identity.New(identity.Deps{
		Log:     slog.New(slog.DiscardHandler),
		Service: "Blog",
		// The lowest cost keeps the dummy hash New makes quick.
		Config: configWith(func(c *identity.Config) { c.BcryptCost = 10 }),
	})
	if err != nil {
		t.Fatalf("New = %v", err)
	}

	want := []string{"code"}
	first := module.RedactKeys()
	if !slices.Equal(first, want) {
		t.Fatalf("RedactKeys = %v, want %v", first, want)
	}

	first[0] = "email"

	if got := module.RedactKeys(); !slices.Equal(got, want) {
		t.Errorf("RedactKeys after a change to an earlier result = %v, want %v", got, want)
	}
}

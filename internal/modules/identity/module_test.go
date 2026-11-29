package identity_test

import (
	"log/slog"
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

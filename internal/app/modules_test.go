package app_test

import (
	"log/slog"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/app"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
)

// NewIdentity builds the identity module with the configuration's identity settings, and returns the error of
// settings the module refuses.
func TestNewIdentity(t *testing.T) {
	tCases := []struct {
		name    string
		change  func(config *app.Config)
		wantErr bool
	}{
		{name: "a valid configuration builds the module", change: func(*app.Config) {}},
		{
			name:    "an empty JWT issuer is refused",
			change:  func(config *app.Config) { config.Identity.JWTIssuer = "" },
			wantErr: true,
		},
		{
			name:    "a bcrypt cost out of range is refused",
			change:  func(config *app.Config) { config.Identity.BcryptCost = 32 },
			wantErr: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			config, err := app.LoadConfig(env(map[string]string{
				"DATABASE_URL":         "postgres://unused",
				"IDENTITY_JWT_SECRET":  jwtSecret,
				"IDENTITY_BCRYPT_COST": "10",
			}))
			if err != nil {
				t.Fatalf("LoadConfig = %v", err)
			}
			tc.change(&config)

			module, err := app.NewIdentity(config, app.Deps{Log: slog.New(slog.DiscardHandler), Mail: &mailer.Recorder{}})

			if (err != nil) != tc.wantErr {
				t.Fatalf("NewIdentity = %v, want an error: %t", err, tc.wantErr)
			}
			if !tc.wantErr && module == nil {
				t.Error("NewIdentity = nil module, want the identity module")
			}
		})
	}
}

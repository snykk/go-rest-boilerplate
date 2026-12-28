package app_test

import (
	"log/slog"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/app"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
)

// NewAccount builds the account module with the configuration's account settings, and returns the error of
// settings the module refuses.
func TestNewAccount(t *testing.T) {
	tCases := []struct {
		name    string
		change  func(config *app.Config)
		wantErr bool
	}{
		{name: "a valid configuration builds the module", change: func(*app.Config) {}},
		{
			name:    "an empty JWT issuer is refused",
			change:  func(config *app.Config) { config.Account.JWTIssuer = "" },
			wantErr: true,
		},
		{
			name:    "a bcrypt cost out of range is refused",
			change:  func(config *app.Config) { config.Account.BcryptCost = 32 },
			wantErr: true,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			config, err := app.LoadConfig(env(map[string]string{
				"DATABASE_URL":             "postgres://unused",
				"REDIS_URL":                "redis://unused",
				"ACCOUNT_JWT_SECRET":       jwtSecret,
				"ACCOUNT_BCRYPT_COST":      "10",
				"PAYMENT_PROVIDER_API_KEY": providerKey,
				"PAYMENT_WEBHOOK_SECRET":   webhookSecret,
			}))
			if err != nil {
				t.Fatalf("LoadConfig = %v", err)
			}
			tc.change(&config)

			module, err := app.NewAccount(config, app.Deps{Log: slog.New(slog.DiscardHandler), Mail: &mailer.Recorder{}})

			if (err != nil) != tc.wantErr {
				t.Fatalf("NewAccount = %v, want an error: %t", err, tc.wantErr)
			}
			if !tc.wantErr && module == nil {
				t.Error("NewAccount = nil module, want the account module")
			}
		})
	}
}

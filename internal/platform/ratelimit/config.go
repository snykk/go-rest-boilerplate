package ratelimit

import (
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// Config holds the limits of the API's route groups, read from RATE_LIMIT_* variables.
type Config struct {
	// Public limits each client address on the public routes.
	Public Limit
	// Login limits each client address on sign-in.
	Login Limit
	// Checkout limits each account on checkout.
	Checkout Limit
	// Payment limits each account on paying for an order.
	Payment Limit
}

// LoadConfig reads RATE_LIMIT_PUBLIC (default 120/min), RATE_LIMIT_LOGIN (10/min), RATE_LIMIT_CHECKOUT (10/min)
// and RATE_LIMIT_PAYMENT (10/min) from source, each written as ParseLimit reads it. It reports every invalid
// setting in one error.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		Public:   limit(reader, "RATE_LIMIT_PUBLIC", "120/min"),
		Login:    limit(reader, "RATE_LIMIT_LOGIN", "10/min"),
		Checkout: limit(reader, "RATE_LIMIT_CHECKOUT", "10/min"),
		Payment:  limit(reader, "RATE_LIMIT_PAYMENT", "10/min"),
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

// limit returns the setting key, or fallback, as ParseLimit reads it, recording a problem in reader when it is
// not a limit.
func limit(reader *config.Reader, key, fallback string) Limit {
	parsed, err := ParseLimit(reader.String(key, fallback))
	if err != nil {
		reader.Fail(key, "must be a rate such as 10/min: a positive integer per s, min or h")
	}
	return parsed
}

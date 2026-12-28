package order

import (
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// Config holds the order module's own settings, read from ORDER_* variables.
type Config struct {
	// PaymentWindow is how long a customer has to pay an order before it is cancelled.
	PaymentWindow time.Duration
	// DefaultPageSize is the number of orders a list returns when the request asks for none.
	DefaultPageSize int
	// MaxPageSize is the most orders a list returns.
	MaxPageSize int
}

// LoadConfig reads ORDER_PAYMENT_WINDOW (default 15m), ORDER_DEFAULT_PAGE_SIZE (default 20) and ORDER_MAX_PAGE_SIZE
// (default 100) from source. It reports a payment window under a minute, a page size that is not a positive integer,
// and a default page size above the maximum, all in one error.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		PaymentWindow:   reader.Duration("ORDER_PAYMENT_WINDOW", 15*time.Minute),
		DefaultPageSize: int(reader.PositiveInt("ORDER_DEFAULT_PAGE_SIZE", 20)),
		MaxPageSize:     int(reader.PositiveInt("ORDER_MAX_PAGE_SIZE", 100)),
	}
	if settings.PaymentWindow > 0 && settings.PaymentWindow < time.Minute {
		reader.Fail("ORDER_PAYMENT_WINDOW", "must be at least 1m")
	}
	if settings.DefaultPageSize > settings.MaxPageSize {
		reader.Fail("ORDER_DEFAULT_PAGE_SIZE", "must not exceed ORDER_MAX_PAGE_SIZE")
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

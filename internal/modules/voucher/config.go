package voucher

import "github.com/snykk/go-rest-boilerplate/internal/platform/config"

// Config holds the voucher module's own settings, read from VOUCHER_* variables.
type Config struct {
	// DefaultPageSize is the number of vouchers a list returns when the request asks for none.
	DefaultPageSize int
	// MaxPageSize is the most vouchers a list returns.
	MaxPageSize int
}

// LoadConfig reads VOUCHER_DEFAULT_PAGE_SIZE (default 20) and VOUCHER_MAX_PAGE_SIZE (default 100) from source. It
// reports a page size that is not a positive integer and a default page size above the maximum, all in one error.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		DefaultPageSize: int(reader.PositiveInt("VOUCHER_DEFAULT_PAGE_SIZE", 20)),
		MaxPageSize:     int(reader.PositiveInt("VOUCHER_MAX_PAGE_SIZE", 100)),
	}
	if settings.DefaultPageSize > settings.MaxPageSize {
		reader.Fail("VOUCHER_DEFAULT_PAGE_SIZE", "must not exceed VOUCHER_MAX_PAGE_SIZE")
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

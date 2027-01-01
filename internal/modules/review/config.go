package review

import "github.com/snykk/go-rest-boilerplate/internal/platform/config"

// Config holds the review module's own settings, read from REVIEW_* variables.
type Config struct {
	// DefaultPageSize is the number of reviews a list returns when the request asks for none.
	DefaultPageSize int
	// MaxPageSize is the most reviews a list returns.
	MaxPageSize int
}

// LoadConfig reads REVIEW_DEFAULT_PAGE_SIZE (default 20) and REVIEW_MAX_PAGE_SIZE (default 100) from source. It
// reports a page size that is not a positive integer and a default page size above the maximum, all in one error.
func LoadConfig(source config.Source) (Config, error) {
	reader := config.NewReader(source)
	settings := Config{
		DefaultPageSize: int(reader.PositiveInt("REVIEW_DEFAULT_PAGE_SIZE", 20)),
		MaxPageSize:     int(reader.PositiveInt("REVIEW_MAX_PAGE_SIZE", 100)),
	}
	if settings.DefaultPageSize > settings.MaxPageSize {
		reader.Fail("REVIEW_DEFAULT_PAGE_SIZE", "must not exceed REVIEW_MAX_PAGE_SIZE")
	}

	if err := reader.Err(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

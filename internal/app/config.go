package app

import (
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/article"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/redis"
)

// Config is the configuration of the whole application: the platform's settings, those of each platform package
// that reads its own, and each module's.
type Config struct {
	Platform config.Config
	Redis    redis.Config
	Article  article.Config
}

// LoadConfig reads every setting from source, the platform's (see config.FromEnv), each platform package's and
// each module's, and reports every invalid or missing one in one error.
func LoadConfig(source config.Source) (Config, error) {
	platform, platformErr := config.FromEnv(source)
	redisConfig, redisErr := redis.LoadConfig(source)
	articles, articlesErr := article.LoadConfig(source)
	if err := errors.Join(platformErr, redisErr, articlesErr); err != nil {
		return Config{}, err
	}
	return Config{
		Platform: platform,
		Redis:    redisConfig,
		Article:  articles,
	}, nil
}

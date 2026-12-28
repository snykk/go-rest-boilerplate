package app

import (
	"crypto/subtle"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account"
	"github.com/snykk/go-rest-boilerplate/internal/modules/article"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/idempotency"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lease"
	"github.com/snykk/go-rest-boilerplate/internal/platform/mailer"
	"github.com/snykk/go-rest-boilerplate/internal/platform/outbox"
	"github.com/snykk/go-rest-boilerplate/internal/platform/ratelimit"
	"github.com/snykk/go-rest-boilerplate/internal/platform/redis"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// developmentJWTSecret is the JWT secret that .env.example and deployment/compose.yml publish for local
// development; anyone who reads the repository can sign access tokens with it.
const developmentJWTSecret = "development-secret-32-bytes-long"

// Config is the configuration of the whole application: the platform's settings, those of each platform package
// that reads its own, and each module's.
type Config struct {
	Platform    config.Config
	Redis       redis.Config
	Outbox      outbox.Config
	Stream      stream.Config
	Lease       lease.Config
	RateLimit   ratelimit.Config
	Idempotency idempotency.Config
	Mail        mailer.Config
	Article     article.Config
	Account     account.Config
	Catalog     catalog.Config
	Voucher     voucher.Config
	Order       order.Config
}

// LoadConfig reads every setting from source, the platform's (see config.FromEnv), each platform package's and
// each module's, and reports every invalid or missing one in one error. That error also names
// ACCOUNT_JWT_SECRET when APP_ENV is production and the secret is the published development value.
func LoadConfig(source config.Source) (Config, error) {
	platform, platformErr := config.FromEnv(source)
	redisConfig, redisErr := redis.LoadConfig(source)
	outboxConfig, outboxErr := outbox.LoadConfig(source)
	streams, streamsErr := stream.LoadConfig(source)
	leases, leasesErr := lease.LoadConfig(source)
	limits, limitsErr := ratelimit.LoadConfig(source)
	idempotencyConfig, idempotencyErr := idempotency.LoadConfig(source)
	mail, mailErr := mailer.LoadConfig(source)
	articles, articlesErr := article.LoadConfig(source)
	accounts, accountsErr := account.LoadConfig(source)
	products, productsErr := catalog.LoadConfig(source)
	vouchers, vouchersErr := voucher.LoadConfig(source)
	orders, ordersErr := order.LoadConfig(source)
	secretErr := refuseDevelopmentSecret(source)
	err := errors.Join(platformErr, redisErr, outboxErr, streamsErr, leasesErr, limitsErr, idempotencyErr, mailErr,
		articlesErr, accountsErr, productsErr, vouchersErr, ordersErr, secretErr)
	if err != nil {
		return Config{}, err
	}
	return Config{
		Platform:    platform,
		Redis:       redisConfig,
		Outbox:      outboxConfig,
		Stream:      streams,
		Lease:       leases,
		RateLimit:   limits,
		Idempotency: idempotencyConfig,
		Mail:        mail,
		Article:     articles,
		Account:     accounts,
		Catalog:     products,
		Voucher:     vouchers,
		Order:       orders,
	}, nil
}

// refuseDevelopmentSecret reports ACCOUNT_JWT_SECRET when APP_ENV is production and the secret is
// developmentJWTSecret. It reads both settings from source itself, because the platform's and the account
// module's configurations are empty when they have problems of their own, and this one must be reported with
// them.
func refuseDevelopmentSecret(source config.Source) error {
	reader := config.NewReader(source)
	secret := reader.String("ACCOUNT_JWT_SECRET", "")
	if reader.String("APP_ENV", "") == "production" &&
		subtle.ConstantTimeCompare([]byte(secret), []byte(developmentJWTSecret)) == 1 {
		reader.Fail("ACCOUNT_JWT_SECRET", "must not be the development value in production")
	}
	return reader.Err()
}

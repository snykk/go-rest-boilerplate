package app

import (
	"crypto/subtle"
	"errors"

	"github.com/snykk/go-rest-boilerplate/internal/modules/account"
	"github.com/snykk/go-rest-boilerplate/internal/modules/article"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review"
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

// developmentSecrets are the secrets that .env.example and deployment/compose.yml publish for local development, by
// their setting; anyone who reads the repository can sign access tokens or payment webhooks with them.
var developmentSecrets = []struct {
	key   string
	value string
}{
	{key: "ACCOUNT_JWT_SECRET", value: "development-secret-32-bytes-long"},
	{key: "PAYMENT_PROVIDER_API_KEY", value: "development-payment-api-key"},
	{key: "PAYMENT_WEBHOOK_SECRET", value: "development-payment-webhook-secret"},
}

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
	Cart        cart.Config
	Voucher     voucher.Config
	Order       order.Config
	Payment     payment.Config
	Review      review.Config
}

// LoadConfig reads every setting from source, the platform's (see config.FromEnv), each platform package's and
// each module's, and reports every invalid or missing one in one error. That error also names each secret
// that is the published development value when APP_ENV is production.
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
	carts, cartsErr := cart.LoadConfig(source)
	vouchers, vouchersErr := voucher.LoadConfig(source)
	orders, ordersErr := order.LoadConfig(source)
	payments, paymentsErr := payment.LoadConfig(source)
	reviews, reviewsErr := review.LoadConfig(source)
	secretsErr := refuseDevelopmentSecrets(source)
	err := errors.Join(platformErr, redisErr, outboxErr, streamsErr, leasesErr, limitsErr, idempotencyErr, mailErr,
		articlesErr, accountsErr, productsErr, cartsErr, vouchersErr, ordersErr, paymentsErr, reviewsErr, secretsErr)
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
		Cart:        carts,
		Voucher:     vouchers,
		Order:       orders,
		Payment:     payments,
		Review:      reviews,
	}, nil
}

// refuseDevelopmentSecrets reports each setting of developmentSecrets that has its published value when APP_ENV is
// production. It reads the settings from source itself, because the platform's and the modules' configurations are
// empty when they have problems of their own, and these must be reported with them.
func refuseDevelopmentSecrets(source config.Source) error {
	reader := config.NewReader(source)
	if reader.String("APP_ENV", "") != "production" {
		return nil
	}
	for _, secret := range developmentSecrets {
		if subtle.ConstantTimeCompare([]byte(reader.String(secret.key, "")), []byte(secret.value)) == 1 {
			reader.Fail(secret.key, "must not be the development value in production")
		}
	}
	return reader.Err()
}

package app

import (
	"github.com/snykk/go-rest-boilerplate/internal/modules/account"
	"github.com/snykk/go-rest-boilerplate/internal/modules/article"
	"github.com/snykk/go-rest-boilerplate/internal/modules/cart"
	"github.com/snykk/go-rest-boilerplate/internal/modules/catalog"
	"github.com/snykk/go-rest-boilerplate/internal/modules/inventory"
	"github.com/snykk/go-rest-boilerplate/internal/modules/notification"
	"github.com/snykk/go-rest-boilerplate/internal/modules/order"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment"
	"github.com/snykk/go-rest-boilerplate/internal/modules/report"
	"github.com/snykk/go-rest-boilerplate/internal/modules/review"
	"github.com/snykk/go-rest-boilerplate/internal/modules/voucher"
	"github.com/snykk/go-rest-boilerplate/internal/platform/events"
	"github.com/snykk/go-rest-boilerplate/internal/platform/stream"
)

// modules holds every feature module of the application.
type modules struct {
	article      *article.Module
	account      *account.Module
	catalog      *catalog.Module
	inventory    *inventory.Module
	cart         *cart.Module
	voucher      *voucher.Module
	order        *order.Module
	payment      *payment.Module
	report       *report.Module
	review       *review.Module
	notification *notification.Module
}

// newModules builds every module on the shared resources, one event bus, one stream publisher and its own settings. A
// module that needs another one receives that module's API here, and a module that reacts to another's events on the
// bus subscribes here, so the dependencies between modules are all visible in one place. The reactions to events on a
// stream are the modules' consumers, which Service.Consumers lists. It returns an error when a module cannot be built.
func newModules(config Config, deps Deps) (modules, error) {
	bus := events.NewBus(deps.Log, deps.Telemetry.TracerProvider)
	publisher := stream.NewPublisher(deps.Redis, config.Stream.MaxLen)
	accounts, err := NewAccount(config, deps)
	if err != nil {
		return modules{}, err
	}
	articles := article.New(article.Deps{
		Pool:   deps.Pool,
		Log:    deps.Log,
		Events: bus,
		Config: config.Article,
	})
	products := catalog.New(catalog.Deps{
		Pool:   deps.Pool,
		Redis:  deps.Redis,
		Log:    deps.Log,
		Config: config.Catalog,
	})
	stock := inventory.New(inventory.Deps{
		Pool:      deps.Pool,
		Redis:     deps.Redis,
		Streams:   config.Stream,
		Log:       deps.Log,
		Tracers:   deps.Telemetry.TracerProvider,
		Meters:    deps.Telemetry.MeterProvider,
		Publisher: publisher,
		Outbox:    config.Outbox,
		Catalog:   products.API(),
	})
	carts := cart.New(cart.Deps{
		Pool:    deps.Pool,
		Redis:   deps.Redis,
		Streams: config.Stream,
		Log:     deps.Log,
		Tracers: deps.Telemetry.TracerProvider,
		Meters:  deps.Telemetry.MeterProvider,
		Catalog: products.API(),
		Config:  config.Cart,
	})
	vouchers := voucher.New(voucher.Deps{
		Pool:    deps.Pool,
		Redis:   deps.Redis,
		Streams: config.Stream,
		Log:     deps.Log,
		Tracers: deps.Telemetry.TracerProvider,
		Meters:  deps.Telemetry.MeterProvider,
		Config:  config.Voucher,
	})
	orders := order.New(order.Deps{
		Pool:      deps.Pool,
		Redis:     deps.Redis,
		Streams:   config.Stream,
		Log:       deps.Log,
		Tracers:   deps.Telemetry.TracerProvider,
		Meters:    deps.Telemetry.MeterProvider,
		Publisher: publisher,
		Outbox:    config.Outbox,
		Account:   accounts.API(),
		Cart:      carts.API(),
		Catalog:   products.API(),
		Inventory: stock.API(),
		Voucher:   vouchers.API(),
		Config:    config.Order,
	})
	payments := payment.New(payment.Deps{
		Pool:       deps.Pool,
		Redis:      deps.Redis,
		Streams:    config.Stream,
		Log:        deps.Log,
		Tracers:    deps.Telemetry.TracerProvider,
		Meters:     deps.Telemetry.MeterProvider,
		Propagator: deps.Telemetry.Propagator,
		Publisher:  publisher,
		Outbox:     config.Outbox,
		Order:      orders.API(),
		Config:     config.Payment,
	})
	reports := report.New(report.Deps{
		Pool:    deps.Pool,
		Redis:   deps.Redis,
		Streams: config.Stream,
		Log:     deps.Log,
		Tracers: deps.Telemetry.TracerProvider,
		Meters:  deps.Telemetry.MeterProvider,
	})
	reviews := review.New(review.Deps{
		Pool:    deps.Pool,
		Log:     deps.Log,
		Account: accounts.API(),
		Catalog: products.API(),
		Order:   orders.API(),
		Config:  config.Review,
	})
	notifications, err := notification.New(notification.Deps{
		Pool:    deps.Pool,
		Redis:   deps.Redis,
		Streams: config.Stream,
		Log:     deps.Log,
		Tracers: deps.Telemetry.TracerProvider,
		Meters:  deps.Telemetry.MeterProvider,
		Mail:    deps.Sender,
		Service: config.Platform.Service,
		Account: accounts.API(),
		Catalog: products.API(),
	})
	if err != nil {
		return modules{}, err
	}

	return modules{
		article:      articles,
		account:      accounts,
		catalog:      products,
		inventory:    stock,
		cart:         carts,
		voucher:      vouchers,
		order:        orders,
		payment:      payments,
		report:       reports,
		review:       reviews,
		notification: notifications,
	}, nil
}

// NewAccount builds the account module as NewService builds the one it serves: on deps' pool, logger and mail
// queue, with config's service name and account settings. It returns the error of account.New, such as for
// JWT settings or a bcrypt cost the module refuses.
func NewAccount(config Config, deps Deps) (*account.Module, error) {
	return account.New(account.Deps{
		Pool:    deps.Pool,
		Log:     deps.Log,
		Mail:    deps.Mail,
		Service: config.Platform.Service,
		Config:  config.Account,
	})
}

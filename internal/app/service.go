package app

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lease"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
)

// Service is the application built on its shared resources: the handler that serves its requests, and the components
// that do the modules' work beside it. The components of several replicas share that work.
type Service struct {
	handler     http.Handler
	modules     modules
	jobs        []cron.Job
	cron        *cron.Runner
	stopTimeout time.Duration
}

// NewService builds every module on deps, and the handler, the relays and the cron runner over them. It returns an
// error when a module cannot be built or the host has no name to hold the leases of the scheduled jobs under.
func NewService(config Config, deps Deps) (*Service, error) {
	featureModules, err := newModules(config, deps)
	if err != nil {
		return nil, err
	}
	holder, err := lease.NewHolder()
	if err != nil {
		return nil, err
	}

	jobs := slices.Concat(featureModules.inventory.Jobs(), featureModules.cart.Jobs(), featureModules.voucher.Jobs(),
		featureModules.order.Jobs(), featureModules.payment.Jobs(), featureModules.notification.Jobs())
	return &Service{
		handler: newHandler(config, deps, featureModules),
		modules: featureModules,
		jobs:    jobs,
		cron: cron.NewRunner(lease.New(deps.Pool, holder, config.Lease.TTL), deps.Log, deps.Telemetry.TracerProvider,
			deps.Telemetry.MeterProvider, jobs...),
		stopTimeout: config.Platform.HTTP.ShutdownTimeout,
	}, nil
}

// Handler returns the application's HTTP handler, as newHandler describes it.
func (s *Service) Handler() http.Handler {
	return s.handler
}

// Relays returns the component that publishes the events the modules stored, until its context ends.
func (s *Service) Relays() lifecycle.ComponentFunc {
	return s.together(s.modules.order.Relay(), s.modules.payment.Relay(), s.modules.inventory.Relay())
}

// Consumers returns the component that applies the events on the streams to the modules that react to them, until its
// context ends: what becomes of a payment to its order, what happens to an order to its stock, its voucher, the cart it
// came from, its payment, the sales report and the inbox of its customer, and the stock that is available again to the
// customers who wait for it.
func (s *Service) Consumers() lifecycle.ComponentFunc {
	return s.together(append([]lifecycle.Component{
		s.modules.order.Consumer(), s.modules.payment.Consumer(), s.modules.inventory.Consumer(),
		s.modules.voucher.Consumer(), s.modules.cart.Consumer(), s.modules.report.Consumer(),
	}, s.modules.notification.Consumers()...)...)
}

// Jobs returns the modules' scheduled jobs, which Cron runs.
func (s *Service) Jobs() []cron.Job {
	return s.jobs
}

// Cron returns the component that runs the modules' scheduled jobs until its context ends, each on the one replica that
// holds its lease. It releases the leases when it stops, so the database must stay open until it has.
func (s *Service) Cron() lifecycle.ComponentFunc {
	return s.cron.Run
}

// together returns components as one that runs them all, stops them all when one returns, and gives them the shutdown
// timeout to stop.
func (s *Service) together(components ...lifecycle.Component) lifecycle.ComponentFunc {
	return func(ctx context.Context) error { return lifecycle.Run(ctx, s.stopTimeout, components...) }
}

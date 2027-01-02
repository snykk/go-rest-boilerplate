package app

import (
	"net/http"

	"github.com/snykk/go-rest-boilerplate/internal/platform/cron"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lease"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
)

// Service is the application built on its shared resources: the handler that serves its requests, and the scheduled
// jobs that run beside it. Several replicas share the jobs.
type Service struct {
	handler http.Handler
	jobs    []cron.Job
	cron    *cron.Runner
}

// NewService builds every module on deps, and the handler and the cron runner over them. It returns an error when a
// module cannot be built or the host has no name to hold the leases of the scheduled jobs under.
func NewService(config Config, deps Deps) (*Service, error) {
	featureModules, err := newModules(config, deps)
	if err != nil {
		return nil, err
	}
	holder, err := lease.NewHolder()
	if err != nil {
		return nil, err
	}

	jobs := featureModules.identity.Jobs()
	return &Service{
		handler: newHandler(config, deps, featureModules),
		jobs:    jobs,
		cron: cron.NewRunner(lease.New(deps.Pool, holder, config.Lease.TTL), deps.Log, deps.Telemetry.TracerProvider,
			deps.Telemetry.MeterProvider, jobs...),
	}, nil
}

// Handler returns the application's HTTP handler, as newHandler describes it.
func (s *Service) Handler() http.Handler {
	return s.handler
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

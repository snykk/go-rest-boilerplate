package app

import "net/http"

// Service is the application built on its shared resources: the handler that serves its requests.
type Service struct {
	handler http.Handler
}

// NewService builds every module on deps, and the handler over them. It returns an error when a module cannot be
// built.
func NewService(config Config, deps Deps) (*Service, error) {
	featureModules, err := newModules(config, deps)
	if err != nil {
		return nil, err
	}
	return &Service{
		handler: newHandler(config, deps, featureModules),
	}, nil
}

// Handler returns the application's HTTP handler, as newHandler describes it.
func (s *Service) Handler() http.Handler {
	return s.handler
}

package rest

import "log/slog"

// Handler serves the report endpoints.
type Handler struct {
	useCases UseCases
	log      *slog.Logger
}

// NewHandler returns a Handler over useCases. It records an unexpected error with httpserver.RecordError, in the
// request's access record or, without one, through log.
func NewHandler(useCases UseCases, log *slog.Logger) *Handler {
	return &Handler{useCases: useCases, log: log}
}

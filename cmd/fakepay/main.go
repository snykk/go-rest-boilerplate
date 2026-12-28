// Command fakepay serves the fake payment provider of package fakepay, for development, until it receives SIGINT or
// SIGTERM. Configuration comes from the FAKEPAY_* environment variables and an optional ./.env file.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/lifecycle"
)

const (
	requestTimeout  = 15 * time.Second
	shutdownTimeout = 5 * time.Second
	bodyLimit       = 64 << 10
	loggedBody      = 4096
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	source, err := config.LoadSource()
	if err != nil {
		return err
	}
	settings, err := fakepay.LoadConfig(source)
	if err != nil {
		return err
	}

	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	provider := fakepay.New(settings, fakepay.NewHTTPSender(), log)
	server := httpserver.Config{
		Addr:              settings.Addr,
		ReadHeaderTimeout: requestTimeout,
		ReadTimeout:       requestTimeout,
		WriteTimeout:      requestTimeout,
		IdleTimeout:       time.Minute,
		ShutdownTimeout:   shutdownTimeout,
	}
	handler := httpserver.Chain(provider.Handler(),
		httpserver.RequestID(),
		httpserver.AccessLog(log, nil, httpserver.RequestData{MaxBytes: loggedBody}, "/health"),
		httpserver.Recover(log),
		httpserver.BodyLimit(bodyLimit),
	)
	return lifecycle.Run(ctx, shutdownTimeout+time.Second, provider, lifecycle.ComponentFunc(
		func(ctx context.Context) error { return httpserver.Run(ctx, server, handler, log) }))
}

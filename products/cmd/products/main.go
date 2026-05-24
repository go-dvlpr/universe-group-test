// Package main starts the products service.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/godvlpr/universe-group-test/products/internal/app"
	"github.com/rs/zerolog"
)

const serviceName = "products"

// @title Products Service API
// @version 1.0
// @description Products microservice API.
// @BasePath /
func main() {
	logger := zerolog.New(os.Stdout).With().
		Timestamp().
		Caller().
		Str("service", serviceName).
		Logger()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	err := app.Run(ctx, logger)
	if err != nil {
		logger.Error().Err(err).Msg("run products service")
	}
}

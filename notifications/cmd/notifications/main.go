// Package main starts the notifications service.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/godvlpr/universe-group-test/notifications/internal/app"
	"github.com/rs/zerolog"
)

const serviceName = "notifications"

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
		logger.Error().Err(err).Msg("run notifications service")
	}
}

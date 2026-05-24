// Package app wires and runs the notifications service.
package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/config"
	"github.com/godvlpr/universe-group-test/notifications/internal/database"
	natsconsumer "github.com/godvlpr/universe-group-test/notifications/internal/messaging/nats"
	notificationmetrics "github.com/godvlpr/universe-group-test/notifications/internal/metrics"
	clickhouserepository "github.com/godvlpr/universe-group-test/notifications/internal/repository/clickhouse"
	clickhouseschema "github.com/godvlpr/universe-group-test/notifications/internal/schema/clickhouse"
	"github.com/godvlpr/universe-group-test/notifications/internal/service"
	"github.com/rs/zerolog"
)

const (
	listenMetricsMessage   = "listen metrics server"
	shutdownMetricsMessage = "shutdown metrics server"
	shutdownTimeout        = 15 * time.Second
)

// Run starts the notifications service and blocks until shutdown.
func Run(ctx context.Context, logger zerolog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	metricsRecorder := notificationmetrics.NewRecorder()

	consumer, closeConsumer, err := newConsumer(runCtx, cfg, logger, metricsRecorder)
	if err != nil {
		return err
	}
	defer closeConsumer()

	metricsServer := notificationmetrics.NewServer(cfg.Metrics.Addr, metricsRecorder.Handler())
	metricsErrors := metricsServer.Listen()

	logger.Info().Str("address", cfg.Metrics.Addr).Msg(listenMetricsMessage)
	logger.Info().Msg("notifications consumer started")

	consumerErrors := listenConsumer(runCtx, consumer)

	return runUntilStopped(ctx, runCtx, cancelRun, logger, metricsServer, metricsErrors, consumerErrors)
}

func newConsumer(
	ctx context.Context,
	cfg config.Config,
	logger zerolog.Logger,
	metricsRecorder *notificationmetrics.Recorder,
) (*natsconsumer.Consumer, func(), error) {
	clickHouseConnection, err := database.NewClickHouseConnection(ctx, cfg.ClickHouse)
	if err != nil {
		return nil, nil, fmt.Errorf("create clickhouse connection: %w", err)
	}

	closeClickHouseConnection := func() {
		closeClickHouse(logger, clickHouseConnection)
	}

	clickHouseMigrator := clickhouseschema.NewMigrator(clickHouseConnection, cfg.ClickHouse)

	err = clickHouseMigrator.Ensure(ctx)
	if err != nil {
		closeClickHouseConnection()

		return nil, nil, fmt.Errorf("ensure clickhouse schema: %w", err)
	}

	clickHouseRepository := clickhouserepository.New(clickHouseConnection, cfg.ClickHouse)
	notificationService := service.New(logger, clickHouseRepository, metricsRecorder)

	consumer, err := natsconsumer.NewConsumer(ctx, cfg.NATS, notificationService, logger, metricsRecorder)
	if err != nil {
		closeClickHouseConnection()

		return nil, nil, fmt.Errorf("create nats consumer: %w", err)
	}

	cleanup := func() {
		consumer.Close()
		closeClickHouseConnection()
	}

	return consumer, cleanup, nil
}

func closeClickHouse(logger zerolog.Logger, connection interface{ Close() error }) {
	err := connection.Close()
	if err != nil {
		logger.Error().Err(err).Msg("close clickhouse connection")
	}
}

func runUntilStopped(
	ctx context.Context,
	runCtx context.Context,
	cancelRun func(),
	logger zerolog.Logger,
	metricsServer *notificationmetrics.Server,
	metricsErrors <-chan error,
	consumerErrors <-chan error,
) error {
	select {
	case <-ctx.Done():
		cancelRun()
		logger.Info().Msg("shutdown signal received")
	case err := <-consumerErrors:
		metricsErr := shutdownMetrics(runCtx, logger, metricsServer, metricsErrors)

		return errors.Join(wrapRunError("run nats consumer", err), metricsErr)
	case err := <-metricsErrors:
		cancelRun()

		return errors.Join(wrapRunError("listen metrics server", err), waitConsumerStopped(runCtx, consumerErrors))
	}

	err := errors.Join(
		waitConsumerStopped(runCtx, consumerErrors),
		shutdownMetrics(runCtx, logger, metricsServer, metricsErrors),
	)
	if err == nil {
		logger.Info().Msg("notifications consumer stopped")
	}

	return err
}

func listenConsumer(ctx context.Context, consumer *natsconsumer.Consumer) <-chan error {
	consumerErrors := make(chan error, 1)

	go func() {
		consumerErrors <- consumer.Run(ctx)
	}()

	return consumerErrors
}

func wrapRunError(operation string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", operation, err)
}

func shutdownMetrics(
	ctx context.Context,
	logger zerolog.Logger,
	metricsServer *notificationmetrics.Server,
	serverErrors <-chan error,
) error {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	logger.Info().Dur("timeout", shutdownTimeout).Msg(shutdownMetricsMessage)

	shutdownErr := metricsServer.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		logger.Error().Err(shutdownErr).Msg(shutdownMetricsMessage)
	}

	waitErr := waitMetricsStopped(shutdownCtx, serverErrors)
	if waitErr != nil {
		logger.Error().Err(waitErr).Msg("wait metrics server")
	}

	if shutdownErr == nil && waitErr == nil {
		logger.Info().Msg("metrics server stopped")
	}

	return errors.Join(shutdownErr, waitErr)
}

func waitMetricsStopped(ctx context.Context, serverErrors <-chan error) error {
	select {
	case err := <-serverErrors:
		if err != nil {
			return fmt.Errorf("metrics server stopped: %w", err)
		}

		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait metrics server stopped: %w", ctx.Err())
	}
}

func waitConsumerStopped(ctx context.Context, consumerErrors <-chan error) error {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	select {
	case err := <-consumerErrors:
		if err != nil {
			return fmt.Errorf("notifications consumer stopped: %w", err)
		}

		return nil
	case <-shutdownCtx.Done():
		return fmt.Errorf("wait notifications consumer stopped: %w", shutdownCtx.Err())
	}
}

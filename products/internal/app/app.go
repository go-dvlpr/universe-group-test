// Package app wires and runs the products service.
package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	rediscache "github.com/godvlpr/universe-group-test/products/internal/cache/redis"
	"github.com/godvlpr/universe-group-test/products/internal/config"
	"github.com/godvlpr/universe-group-test/products/internal/database"
	"github.com/godvlpr/universe-group-test/products/internal/handler"
	natspublisher "github.com/godvlpr/universe-group-test/products/internal/messaging/nats"
	productmetrics "github.com/godvlpr/universe-group-test/products/internal/metrics"
	cacherepository "github.com/godvlpr/universe-group-test/products/internal/repository/cache"
	"github.com/godvlpr/universe-group-test/products/internal/repository/postgres"
	"github.com/godvlpr/universe-group-test/products/internal/server"
	"github.com/godvlpr/universe-group-test/products/internal/service"
	"github.com/godvlpr/universe-group-test/products/internal/uuidv7"
	"github.com/gofiber/fiber/v2"
	fiberredis "github.com/gofiber/storage/redis/v3"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
)

const (
	addressField                 = "address"
	closeRateLimitStorageMessage = "close rate limit storage"
	closeRedisCacheMessage       = "close redis cache"
	listenHTTPMessage            = "listen http server"
	listenMetricsMessage         = "listen metrics server"
	shutdownHTTPMessage          = "shutdown http server"
	shutdownMetricsMessage       = "shutdown metrics server"
	shutdownTimeout              = 15 * time.Second
	timeoutField                 = "timeout"
)

type dependencies struct {
	eventPublisher *natspublisher.Publisher
	idGenerator    service.IDGenerator
	pool           *pgxpool.Pool
	productCache   *rediscache.ProductCache
	rateLimitStore *fiberredis.Storage
	repository     service.Repository
}

// Run starts the products service and blocks until shutdown.
func Run(ctx context.Context, logger zerolog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	metricsRecorder := productmetrics.NewRecorder()

	deps, err := newDependencies(ctx, cfg, logger, metricsRecorder)
	if err != nil {
		return fmt.Errorf("wire products service: %w", err)
	}

	//nolint:contextcheck // Fiber app construction installs request-scoped middleware; startup ctx is unrelated.
	httpApp := newHTTPApp(
		deps.repository,
		deps.idGenerator,
		deps.eventPublisher,
		deps.rateLimitStore,
		logger,
		cfg.HTTP,
		metricsRecorder,
	)
	metricsServer := productmetrics.NewServer(cfg.Metrics.Addr, metricsRecorder.Handler())

	runErr := run(ctx, logger, cfg.HTTP.Addr, httpApp, cfg.Metrics.Addr, metricsServer)

	deps.close(logger)

	return runErr
}

func newDependencies(
	ctx context.Context,
	cfg config.Config,
	logger zerolog.Logger,
	metricsRecorder *productmetrics.Recorder,
) (*dependencies, error) {
	pool, err := database.NewPostgresPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}

	repository := postgres.NewRepository(pool)

	productCache, err := rediscache.NewProductCache(ctx, cfg.Redis)
	if err != nil {
		pool.Close()

		return nil, fmt.Errorf("connect redis: %w", err)
	}

	cachedRepository := cacherepository.NewRepository(repository, productCache, logger)
	rateLimitStore := newRateLimitStorage(cfg.Redis)

	eventPublisher, err := natspublisher.NewPublisher(ctx, cfg.NATS, logger, metricsRecorder)
	if err != nil {
		closeRateLimitStorage(logger, rateLimitStore)
		closeRedis(logger, productCache)
		pool.Close()

		return nil, fmt.Errorf("connect nats: %w", err)
	}

	idGenerator := uuidv7.NewGenerator()

	return &dependencies{
		eventPublisher: eventPublisher,
		idGenerator:    idGenerator,
		pool:           pool,
		productCache:   productCache,
		rateLimitStore: rateLimitStore,
		repository:     cachedRepository,
	}, nil
}

func newHTTPApp(
	repository service.Repository,
	idGenerator service.IDGenerator,
	eventPublisher *natspublisher.Publisher,
	rateLimitStorage fiber.Storage,
	logger zerolog.Logger,
	httpConfig config.HTTPConfig,
	metricsRecorder *productmetrics.Recorder,
) *fiber.App {
	productService := service.New(repository, idGenerator, eventPublisher, metricsRecorder)
	productHandler := handler.New(productService)

	return server.New(productHandler, logger, idGenerator, eventPublisher, server.SecurityConfig{
		BodyLimitBytes:   httpConfig.BodyLimitBytes,
		HeaderLimitBytes: httpConfig.HeaderLimitBytes,
		ConcurrencyLimit: httpConfig.ConcurrencyLimit,
		Metrics:          metricsRecorder,
		RateLimitMax:     httpConfig.RateLimitMax,
		RateLimitWindow:  httpConfig.RateLimitWindow,
		RateLimitStorage: rateLimitStorage,
	})
}

func (d *dependencies) close(logger zerolog.Logger) {
	logger.Info().Msg("close nats publisher")
	d.eventPublisher.Close()
	logger.Info().Msg("nats publisher closed")

	closeRateLimitStorage(logger, d.rateLimitStore)
	closeRedis(logger, d.productCache)

	logger.Info().Msg("close postgres pool")
	d.pool.Close()
	logger.Info().Msg("postgres pool closed")
}

func newRateLimitStorage(redisConfig config.RedisConfig) *fiberredis.Storage {
	var storageConfig fiberredis.Config

	storageConfig.Addrs = []string{redisConfig.Addr}
	storageConfig.Password = redisConfig.Password
	storageConfig.Database = redisConfig.DB

	return fiberredis.New(storageConfig)
}

func closeRateLimitStorage(logger zerolog.Logger, storage *fiberredis.Storage) {
	logger.Info().Msg(closeRateLimitStorageMessage)

	err := storage.Close()
	if err != nil {
		logger.Error().Err(err).Msg(closeRateLimitStorageMessage)

		return
	}

	logger.Info().Msg("rate limit storage closed")
}

func closeRedis(logger zerolog.Logger, productCache *rediscache.ProductCache) {
	logger.Info().Msg(closeRedisCacheMessage)

	err := productCache.Close()
	if err != nil {
		logger.Error().Err(err).Msg(closeRedisCacheMessage)

		return
	}

	logger.Info().Msg("redis cache closed")
}

func run(
	ctx context.Context,
	logger zerolog.Logger,
	httpAddr string,
	httpApp *fiber.App,
	metricsAddr string,
	metricsServer *productmetrics.Server,
) error {
	serverErrors := listenHTTP(httpApp, httpAddr)
	logger.Info().Str(addressField, httpAddr).Msg(listenHTTPMessage)

	metricsErrors := metricsServer.Listen()

	logger.Info().Str(addressField, metricsAddr).Msg(listenMetricsMessage)

	select {
	case <-ctx.Done():
		logger.Info().Msg("shutdown signal received")
	case err := <-serverErrors:
		metricsErr := shutdownMetrics(ctx, logger, metricsServer, metricsErrors)

		return errors.Join(wrapServerError("listen http server", err), metricsErr)
	case err := <-metricsErrors:
		httpErr := shutdownHTTPOnSignal(ctx, logger, httpApp, serverErrors)

		return errors.Join(wrapServerError("listen metrics server", err), httpErr)
	}

	return errors.Join(
		shutdownHTTPOnSignal(ctx, logger, httpApp, serverErrors),
		shutdownMetrics(ctx, logger, metricsServer, metricsErrors),
	)
}

func wrapServerError(operation string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", operation, err)
}

func shutdownHTTPOnSignal(
	ctx context.Context,
	logger zerolog.Logger,
	httpApp *fiber.App,
	serverErrors <-chan error,
) error {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	return shutdownHTTP(shutdownCtx, logger, httpApp, serverErrors)
}

func listenHTTP(httpApp *fiber.App, httpAddr string) <-chan error {
	serverErrors := make(chan error, 1)

	go func() {
		serverErrors <- httpApp.Listen(httpAddr)
	}()

	return serverErrors
}

func shutdownHTTP(
	ctx context.Context,
	logger zerolog.Logger,
	httpApp *fiber.App,
	serverErrors <-chan error,
) error {
	logger.Info().Dur(timeoutField, shutdownTimeout).Msg(shutdownHTTPMessage)

	shutdownErr := httpApp.ShutdownWithContext(ctx)
	if shutdownErr != nil {
		logger.Error().Err(shutdownErr).Msg(shutdownHTTPMessage)
	}

	waitErr := waitHTTPStopped(ctx, serverErrors)
	if waitErr != nil {
		logger.Error().Err(waitErr).Msg("wait http server")
	}

	if shutdownErr == nil && waitErr == nil {
		logger.Info().Msg("http server stopped")
	}

	return errors.Join(shutdownErr, waitErr)
}

func shutdownMetrics(
	ctx context.Context,
	logger zerolog.Logger,
	metricsServer *productmetrics.Server,
	serverErrors <-chan error,
) error {
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	logger.Info().Dur(timeoutField, shutdownTimeout).Msg(shutdownMetricsMessage)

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

func waitHTTPStopped(ctx context.Context, serverErrors <-chan error) error {
	select {
	case err := <-serverErrors:
		if err != nil {
			return fmt.Errorf("http server stopped: %w", err)
		}

		return nil
	case <-ctx.Done():
		return fmt.Errorf("wait http server stopped: %w", ctx.Err())
	}
}

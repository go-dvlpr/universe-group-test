// Package server contains Fiber server wiring and route registration.
package server

import (
	"errors"
	"fmt"
	"time"

	_ "github.com/godvlpr/universe-group-test/products/docs" // Register generated Swagger docs.
	"github.com/godvlpr/universe-group-test/products/internal/clienterror"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/rs/zerolog"
	fiberSwagger "github.com/swaggo/fiber-swagger"
)

const (
	apiV1Path    = "/api/v1"
	healthPath   = "/health"
	healthStatus = "ok"
	swaggerPath  = "/swagger/*"

	idleTimeout    = 30 * time.Second
	requestTimeout = 10 * time.Second
)

// ProductHandler describes product route registration behavior.
type ProductHandler interface {
	RegisterRoutes(router fiber.Router)
}

// HealthResponse is returned by the health endpoint.
type HealthResponse struct {
	Status string `json:"status"`
}

// SecurityConfig contains HTTP server security limits.
type SecurityConfig struct {
	BodyLimitBytes   int
	HeaderLimitBytes int
	ConcurrencyLimit int
	Metrics          HTTPMetrics
	RateLimitMax     int
	RateLimitWindow  time.Duration
	RateLimitStorage fiber.Storage
}

// New creates and configures the HTTP server.
func New(
	productHandler ProductHandler,
	logger zerolog.Logger,
	traceIDGenerator TraceIDGenerator,
	eventPublisher HTTPRequestCompletedPublisher,
	securityConfig SecurityConfig,
) *fiber.App {
	var config fiber.Config

	config.BodyLimit = securityConfig.BodyLimitBytes
	config.Concurrency = securityConfig.ConcurrencyLimit
	config.DisableStartupMessage = true
	config.ErrorHandler = errorHandler
	config.IdleTimeout = idleTimeout
	config.ReadBufferSize = securityConfig.HeaderLimitBytes
	config.ReadTimeout = requestTimeout
	config.WriteTimeout = requestTimeout

	app := fiber.New(config)
	app.Use(recover.New())
	app.Use(requestLoggingMiddleware(logger, traceIDGenerator, eventPublisher, securityConfig.Metrics))

	var limiterConfig limiter.Config

	limiterConfig.Max = securityConfig.RateLimitMax
	limiterConfig.Expiration = securityConfig.RateLimitWindow
	limiterConfig.LimitReached = rateLimitReached
	limiterConfig.Storage = securityConfig.RateLimitStorage

	app.Use(limiter.New(limiterConfig))

	app.Get(healthPath, health)
	app.Get(swaggerPath, fiberSwagger.WrapHandler)

	productHandler.RegisterRoutes(app.Group(apiV1Path))

	return app
}

func rateLimitReached(ctx *fiber.Ctx) error {
	return writeClientError(ctx, clienterror.RateLimited())
}

func errorHandler(ctx *fiber.Ctx, err error) error {
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		switch fiberErr.Code {
		case fiber.StatusRequestEntityTooLarge:
			return writeClientError(ctx, clienterror.RequestBodyTooLarge())
		case fiber.StatusRequestHeaderFieldsTooLarge:
			return writeClientError(ctx, clienterror.RequestHeadersTooLarge())
		case fiber.StatusRequestTimeout:
			return writeClientError(ctx, clienterror.RequestTimeout())
		}
	}

	defaultErr := fiber.DefaultErrorHandler(ctx, err)
	if defaultErr != nil {
		return fmt.Errorf("default error handler: %w", defaultErr)
	}

	return nil
}

func writeClientError(ctx *fiber.Ctx, clientErr clienterror.Error) error {
	response := clientErr.Response()

	err := ctx.Status(clientErr.Status()).JSON(response)
	if err != nil {
		return fmt.Errorf("write client error response: %w", err)
	}

	return nil
}

func health(ctx *fiber.Ctx) error {
	err := ctx.JSON(HealthResponse{Status: healthStatus})
	if err != nil {
		return fmt.Errorf("write health response: %w", err)
	}

	return nil
}

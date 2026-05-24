package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/events"
	"github.com/godvlpr/universe-group-test/products/internal/logging"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

const (
	durationField    = "duration"
	generateTraceMsg = "generate trace id"
	httpRequestMsg   = "http request completed"
	ipField          = "ip"
	methodField      = "method"
	pathField        = "path"
	routeField       = "route"
	serviceName      = "products"
	statusField      = "status"
	traceIDHeader    = "X-Trace-Id"
	userAgentField   = "user_agent"

	maxTraceIDLength = 128
)

// TraceIDGenerator creates trace identifiers.
type TraceIDGenerator interface {
	New() (uuid.UUID, error)
}

// HTTPRequestCompletedPublisher publishes HTTP request completed events.
type HTTPRequestCompletedPublisher interface {
	PublishHTTPRequestCompleted(ctx context.Context, event events.HTTPRequestCompleted) error
}

// HTTPMetrics records completed HTTP request metrics.
type HTTPMetrics interface {
	ObserveHTTPRequest(method string, route string, status int, success bool, duration time.Duration)
}

func requestLoggingMiddleware(
	logger zerolog.Logger,
	traceIDGenerator TraceIDGenerator,
	eventPublisher HTTPRequestCompletedPublisher,
	metrics HTTPMetrics,
) fiber.Handler {
	return func(ctx *fiber.Ctx) error {
		startedAt := time.Now()
		traceID, traceErr := traceIDFromRequest(ctx, traceIDGenerator)
		requestLogger := logger.With().Str(logging.TraceIDField, traceID).Logger()

		if traceErr != nil {
			requestLogger.Error().Err(traceErr).Msg(generateTraceMsg)
		}

		userContext := logging.ContextWithTraceID(ctx.UserContext(), traceID)
		userContext = logging.ContextWithLogger(userContext, requestLogger)
		ctx.SetUserContext(userContext)
		ctx.Set(traceIDHeader, traceID)

		err := ctx.Next()
		if err != nil {
			handleErr := ctx.App().Config().ErrorHandler(ctx, err)
			if handleErr != nil {
				joinedErr := errors.Join(err, handleErr)

				logHTTPRequest(requestLogger, ctx, startedAt, joinedErr)
				publishHTTPRequestCompleted(requestLogger, traceIDGenerator, eventPublisher, ctx, startedAt, joinedErr)
				recordHTTPRequest(metrics, ctx, startedAt)

				return fmt.Errorf("handle request error: %w", joinedErr)
			}
		}

		logHTTPRequest(requestLogger, ctx, startedAt, err)
		publishHTTPRequestCompleted(requestLogger, traceIDGenerator, eventPublisher, ctx, startedAt, err)
		recordHTTPRequest(metrics, ctx, startedAt)

		return nil
	}
}

func traceIDFromRequest(ctx *fiber.Ctx, traceIDGenerator TraceIDGenerator) (string, error) {
	traceID := strings.TrimSpace(ctx.Get(traceIDHeader))
	if traceID != "" && len(traceID) <= maxTraceIDLength {
		return traceID, nil
	}

	generatedTraceID, err := traceIDGenerator.New()
	if err != nil {
		fallbackTraceID := uuid.New()

		return fallbackTraceID.String(), fmt.Errorf("%s: %w", generateTraceMsg, err)
	}

	return generatedTraceID.String(), nil
}

func logHTTPRequest(logger zerolog.Logger, ctx *fiber.Ctx, startedAt time.Time, err error) {
	if err != nil {
		addHTTPRequestFields(logger.Error().Err(err), ctx, startedAt).Msg(httpRequestMsg)

		return
	}

	addHTTPRequestFields(logger.Info(), ctx, startedAt).Msg(httpRequestMsg)
}

func publishHTTPRequestCompleted(
	logger zerolog.Logger,
	traceIDGenerator TraceIDGenerator,
	eventPublisher HTTPRequestCompletedPublisher,
	ctx *fiber.Ctx,
	startedAt time.Time,
	requestErr error,
) {
	event, err := newHTTPRequestCompletedEvent(traceIDGenerator, ctx, startedAt, requestErr)
	if err != nil {
		logger.Error().Err(err).Msg("build http request completed event")

		return
	}

	err = eventPublisher.PublishHTTPRequestCompleted(ctx.UserContext(), event)
	if err != nil {
		logger.Error().Err(err).Str("event_id", event.ID).Msg("publish http request completed event")
	}
}

func newHTTPRequestCompletedEvent(
	traceIDGenerator TraceIDGenerator,
	ctx *fiber.Ctx,
	startedAt time.Time,
	requestErr error,
) (events.HTTPRequestCompleted, error) {
	eventID, err := traceIDGenerator.New()
	if err != nil {
		return events.HTTPRequestCompleted{}, fmt.Errorf("generate event id: %w", err)
	}

	status := ctx.Response().StatusCode()
	event := events.HTTPRequestCompleted{
		ID:         eventID.String(),
		Type:       events.HTTPRequestCompletedType,
		TraceID:    traceIDFromContext(ctx),
		Service:    serviceName,
		Method:     strings.Clone(ctx.Method()),
		Path:       strings.Clone(ctx.Path()),
		Route:      strings.Clone(routePath(ctx)),
		Status:     status,
		Success:    status < fiber.StatusBadRequest,
		DurationMS: time.Since(startedAt).Milliseconds(),
		Error:      "",
		IP:         strings.Clone(ctx.IP()),
		UserAgent:  strings.Clone(string(ctx.Request().Header.UserAgent())),
		OccurredAt: startedAt.UTC(),
	}

	if requestErr != nil {
		event.Error = requestErr.Error()
	}

	return event, nil
}

func addHTTPRequestFields(event *zerolog.Event, ctx *fiber.Ctx, startedAt time.Time) *zerolog.Event {
	return event.
		Str(methodField, ctx.Method()).
		Str(pathField, ctx.Path()).
		Str(routeField, routePath(ctx)).
		Int(statusField, ctx.Response().StatusCode()).
		Dur(durationField, time.Since(startedAt)).
		Str(ipField, ctx.IP()).
		Str(userAgentField, string(ctx.Request().Header.UserAgent()))
}

func routePath(ctx *fiber.Ctx) string {
	route := ctx.Route()
	if route == nil {
		return ""
	}

	return route.Path
}

func traceIDFromContext(ctx *fiber.Ctx) string {
	traceID, ok := logging.TraceIDFromContext(ctx.UserContext())
	if !ok {
		return ""
	}

	return traceID
}

func recordHTTPRequest(metrics HTTPMetrics, ctx *fiber.Ctx, startedAt time.Time) {
	if metrics == nil {
		return
	}

	status := ctx.Response().StatusCode()
	metrics.ObserveHTTPRequest(
		strings.Clone(ctx.Method()),
		strings.Clone(routePath(ctx)),
		status,
		status < fiber.StatusBadRequest,
		time.Since(startedAt),
	)
}

// Package logging contains application logging helpers.
package logging

import (
	"context"

	"github.com/rs/zerolog"
)

// TraceIDField is the structured log field name for request trace IDs.
const TraceIDField = "trace_id"

type loggerContextKey struct{}

type traceIDContextKey struct{}

// ContextWithLogger stores request-scoped logger in context.
func ContextWithLogger(ctx context.Context, logger zerolog.Logger) context.Context {
	return context.WithValue(ctx, loggerContextKey{}, logger)
}

// LoggerFromContext returns request-scoped logger or fallback logger.
func LoggerFromContext(ctx context.Context, fallback zerolog.Logger) zerolog.Logger {
	logger, ok := ctx.Value(loggerContextKey{}).(zerolog.Logger)
	if !ok {
		return fallback
	}

	return logger
}

// ContextWithTraceID stores trace ID in context.
func ContextWithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDContextKey{}, traceID)
}

// TraceIDFromContext returns trace ID from context.
func TraceIDFromContext(ctx context.Context) (string, bool) {
	traceID, ok := ctx.Value(traceIDContextKey{}).(string)
	if !ok {
		return "", false
	}

	return traceID, true
}

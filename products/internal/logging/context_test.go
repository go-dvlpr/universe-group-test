package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"testing"

	"github.com/godvlpr/universe-group-test/products/internal/logging"
	"github.com/rs/zerolog"
)

const (
	fallbackLoggerName = "fallback"
	loggerField        = "logger"
	logMessage         = "probe"
	storedLoggerName   = "stored"
	testTraceID        = "018f8e64-7d00-7cc2-8f79-3250f8a8f001"
)

func TestLoggerFromContextUsesStoredLogger(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	storedLogger := testLogger(&output, storedLoggerName)
	fallbackLogger := testLogger(io.Discard, fallbackLoggerName)

	logger := logging.LoggerFromContext(
		logging.ContextWithLogger(context.Background(), storedLogger),
		fallbackLogger,
	)
	logger.Info().Msg(logMessage)

	assertLogString(t, output.Bytes(), loggerField, storedLoggerName)
}

func TestLoggerFromContextUsesFallbackLogger(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	logger := logging.LoggerFromContext(
		context.Background(),
		testLogger(&output, fallbackLoggerName),
	)
	logger.Info().Msg(logMessage)

	assertLogString(t, output.Bytes(), loggerField, fallbackLoggerName)
}

func TestTraceIDFromContext(t *testing.T) {
	t.Parallel()

	traceID, ok := logging.TraceIDFromContext(
		logging.ContextWithTraceID(context.Background(), testTraceID),
	)
	if !ok {
		t.Fatal("TraceIDFromContext() ok = false, want true")
	}

	if traceID != testTraceID {
		t.Fatalf("TraceIDFromContext() trace ID = %q, want %q", traceID, testTraceID)
	}
}

func TestTraceIDFromContextMissing(t *testing.T) {
	t.Parallel()

	traceID, ok := logging.TraceIDFromContext(context.Background())
	if ok {
		t.Fatal("TraceIDFromContext() ok = true, want false")
	}

	if traceID != "" {
		t.Fatalf("TraceIDFromContext() trace ID = %q, want empty", traceID)
	}
}

func testLogger(writer io.Writer, name string) zerolog.Logger {
	return zerolog.New(writer).With().Str(loggerField, name).Logger()
}

func assertLogString(t *testing.T, data []byte, field string, want string) {
	t.Helper()

	var entry map[string]any

	err := json.Unmarshal(data, &entry)
	if err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	got, ok := entry[field].(string)
	if !ok {
		t.Fatalf("%s log field = %#v, want string", field, entry[field])
	}

	if got != want {
		t.Fatalf("%s log field = %q, want %q", field, got, want)
	}
}

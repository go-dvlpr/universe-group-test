package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/events"
	"github.com/godvlpr/universe-group-test/products/internal/logging"
	"github.com/godvlpr/universe-group-test/products/internal/server"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

const (
	appTestErrorFormat       = "app.Test() error = %v"
	callerLogField           = "caller"
	contextTraceIDError      = "context trace ID = %q, want %q"
	generatedTraceID         = "018f8e64-7d00-7cc2-8f79-3250f8a8f002"
	generatedTraceIDTwo      = "018f8e64-7d00-7cc2-8f79-3250f8a8f003"
	generatedTraceIDThree    = "018f8e64-7d00-7cc2-8f79-3250f8a8f004"
	generatedTraceIDFour     = "018f8e64-7d00-7cc2-8f79-3250f8a8f005"
	incomingTraceID          = "018f8e64-7d00-7cc2-8f79-3250f8a8f001"
	internalServerStatus     = fiber.StatusInternalServerError
	maxBodyBytes             = 1024
	maxConcurrentConnections = 32
	maxHeaderBytes           = 2048
	methodLogField           = "method"
	pathLogField             = "path"
	probeFailureMessage      = "probe failure"
	probePath                = "/probe"
	probeRoutePath           = "/api/v1/probe"
	publishedTraceIDError    = "published trace ID = %q, want %q"
	rateLimitCode            = "rate_limited"
	rateLimitMax             = 1
	rateLimitMessage         = "rate limit exceeded"
	rateLimitWindow          = time.Minute
	requestBodyTooLargeCode  = "request_body_too_large"
	requestBodyTooLargeMsg   = "request body too large"
	requestHeadersLargeCode  = "request_headers_too_large"
	requestHeadersLargeMsg   = "request headers too large"
	requestTimeoutCode       = "request_timeout"
	requestTimeoutMessage    = "request timeout"
	responseTraceIDError     = "response trace ID = %q, want %q"
	publishedEventsError     = "published events = %d, want 1"
	serviceLogField          = "service"
	statusLogField           = "status"
	testServiceName          = "products"
	timeLogField             = "time"
	traceIDHeader            = "X-Trace-Id"
	traceIDLogField          = "trace_id"
	traceIDMissingFromCtxMsg = "trace ID missing from context"
)

type productHandlerStub struct {
	registerFn func(router fiber.Router)
}

type traceIDGeneratorStub struct {
	traceIDs []uuid.UUID
	index    int
}

type eventPublisherStub struct {
	events []events.HTTPRequestCompleted
}

func (h productHandlerStub) RegisterRoutes(router fiber.Router) {
	if h.registerFn == nil {
		return
	}

	h.registerFn(router)
}

func (g *traceIDGeneratorStub) New() (uuid.UUID, error) {
	traceID := g.traceIDs[g.index]
	g.index++

	return traceID, nil
}

func (p *eventPublisherStub) PublishHTTPRequestCompleted(
	_ context.Context,
	event events.HTTPRequestCompleted,
) error {
	p.events = append(p.events, event)

	return nil
}

func TestNewConfiguresShutdownFriendlyTimeouts(t *testing.T) {
	t.Parallel()

	app := server.New(
		productHandlerStub{registerFn: nil},
		testLogger(),
		testTraceIDGenerator(),
		&eventPublisherStub{events: nil},
		testSecurityConfig(),
	)
	config := app.Config()

	if config.BodyLimit != maxBodyBytes {
		t.Fatalf("BodyLimit = %d, want %d", config.BodyLimit, maxBodyBytes)
	}

	if config.ReadBufferSize != maxHeaderBytes {
		t.Fatalf("ReadBufferSize = %d, want %d", config.ReadBufferSize, maxHeaderBytes)
	}

	if config.Concurrency != maxConcurrentConnections {
		t.Fatalf("Concurrency = %d, want %d", config.Concurrency, maxConcurrentConnections)
	}

	if config.IdleTimeout <= 0 {
		t.Fatalf("IdleTimeout = %s, want positive timeout", config.IdleTimeout)
	}

	if config.ReadTimeout <= 0 {
		t.Fatalf("ReadTimeout = %s, want positive timeout", config.ReadTimeout)
	}

	if config.WriteTimeout <= 0 {
		t.Fatalf("WriteTimeout = %s, want positive timeout", config.WriteTimeout)
	}
}

func TestRequestLoggingMiddlewarePropagatesIncomingTraceID(t *testing.T) {
	t.Parallel()

	var gotTraceID string

	eventPublisher := &eventPublisherStub{events: nil}

	app := server.New(productHandlerStub{
		registerFn: func(router fiber.Router) {
			router.Get(probePath, func(ctx *fiber.Ctx) error {
				traceID, ok := logging.TraceIDFromContext(ctx.UserContext())
				if !ok {
					t.Fatal(traceIDMissingFromCtxMsg)
				}

				gotTraceID = traceID

				return ctx.SendStatus(fiber.StatusNoContent)
			})
		},
	}, testLogger(), testTraceIDGenerator(), eventPublisher, testSecurityConfig())

	request := httptest.NewRequest(http.MethodGet, probeRoutePath, nil)
	request.Header.Set(traceIDHeader, incomingTraceID)

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.Header.Get(traceIDHeader) != incomingTraceID {
		t.Fatalf(responseTraceIDError, response.Header.Get(traceIDHeader), incomingTraceID)
	}

	if gotTraceID != incomingTraceID {
		t.Fatalf(contextTraceIDError, gotTraceID, incomingTraceID)
	}

	if len(eventPublisher.events) != 1 {
		t.Fatalf(publishedEventsError, len(eventPublisher.events))
	}

	if eventPublisher.events[0].TraceID != incomingTraceID {
		t.Fatalf(publishedTraceIDError, eventPublisher.events[0].TraceID, incomingTraceID)
	}
}

func TestRequestLoggingMiddlewareGeneratesTraceID(t *testing.T) {
	t.Parallel()

	var gotTraceID string

	eventPublisher := &eventPublisherStub{events: nil}

	app := server.New(productHandlerStub{
		registerFn: func(router fiber.Router) {
			router.Get(probePath, func(ctx *fiber.Ctx) error {
				traceID, ok := logging.TraceIDFromContext(ctx.UserContext())
				if !ok {
					t.Fatal(traceIDMissingFromCtxMsg)
				}

				gotTraceID = traceID

				return ctx.SendStatus(fiber.StatusNoContent)
			})
		},
	}, testLogger(), testTraceIDGenerator(), eventPublisher, testSecurityConfig())

	response, err := app.Test(httptest.NewRequest(http.MethodGet, probeRoutePath, nil))
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.Header.Get(traceIDHeader) != generatedTraceID {
		t.Fatalf(responseTraceIDError, response.Header.Get(traceIDHeader), generatedTraceID)
	}

	if gotTraceID != generatedTraceID {
		t.Fatalf(contextTraceIDError, gotTraceID, generatedTraceID)
	}

	if len(eventPublisher.events) != 1 {
		t.Fatalf(publishedEventsError, len(eventPublisher.events))
	}

	if eventPublisher.events[0].ID != generatedTraceIDTwo {
		t.Fatalf("published event ID = %q, want %q", eventPublisher.events[0].ID, generatedTraceIDTwo)
	}
}

func TestRequestLoggingMiddlewarePublishesFailedRequests(t *testing.T) {
	t.Parallel()

	eventPublisher := &eventPublisherStub{events: nil}

	app := server.New(productHandlerStub{
		registerFn: func(router fiber.Router) {
			router.Get(probePath, func(_ *fiber.Ctx) error {
				return fiber.NewError(internalServerStatus, probeFailureMessage)
			})
		},
	}, testLogger(), testTraceIDGenerator(), eventPublisher, testSecurityConfig())

	request := httptest.NewRequest(http.MethodGet, probeRoutePath, nil)
	request.Header.Set(traceIDHeader, incomingTraceID)

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != internalServerStatus {
		t.Fatalf("response status = %d, want %d", response.StatusCode, internalServerStatus)
	}

	if len(eventPublisher.events) != 1 {
		t.Fatalf(publishedEventsError, len(eventPublisher.events))
	}

	event := eventPublisher.events[0]
	if event.TraceID != incomingTraceID {
		t.Fatalf(publishedTraceIDError, event.TraceID, incomingTraceID)
	}

	if event.Status != internalServerStatus {
		t.Fatalf("published status = %d, want %d", event.Status, internalServerStatus)
	}

	if event.Success {
		t.Fatal("published success = true, want false")
	}

	if event.Error == "" {
		t.Fatal("published error is empty")
	}
}

func TestRequestLoggingMiddlewareWritesStructuredAccessLog(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	eventPublisher := &eventPublisherStub{events: nil}

	app := server.New(productHandlerStub{
		registerFn: func(router fiber.Router) {
			router.Get(probePath, func(ctx *fiber.Ctx) error {
				return ctx.SendStatus(fiber.StatusNoContent)
			})
		},
	}, testLoggerWithWriter(&logs), testTraceIDGenerator(), eventPublisher, testSecurityConfig())

	request := httptest.NewRequest(http.MethodGet, probeRoutePath, nil)
	request.Header.Set(traceIDHeader, incomingTraceID)

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	var entry map[string]any

	err = json.Unmarshal(logs.Bytes(), &entry)
	if err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	assertLogString(t, entry, traceIDLogField, incomingTraceID)
	assertLogString(t, entry, serviceLogField, testServiceName)
	assertLogString(t, entry, methodLogField, http.MethodGet)
	assertLogString(t, entry, pathLogField, probeRoutePath)
	assertLogFieldExists(t, entry, timeLogField)
	assertLogFieldExists(t, entry, callerLogField)

	status, ok := entry[statusLogField].(float64)
	if !ok {
		t.Fatalf("status log field = %#v, want number", entry[statusLogField])
	}

	if status != float64(fiber.StatusNoContent) {
		t.Fatalf("status log field = %v, want %d", status, fiber.StatusNoContent)
	}
}

func TestRateLimitReturnsClientSafeJSON(t *testing.T) {
	t.Parallel()

	eventPublisher := &eventPublisherStub{events: nil}

	app := server.New(productHandlerStub{
		registerFn: func(router fiber.Router) {
			router.Get(probePath, func(ctx *fiber.Ctx) error {
				return ctx.SendStatus(fiber.StatusNoContent)
			})
		},
	}, testLogger(), testTraceIDGenerator(), eventPublisher, testSecurityConfig())

	firstResponse, err := app.Test(httptest.NewRequest(http.MethodGet, probeRoutePath, nil))
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, firstResponse)

	secondResponse, err := app.Test(httptest.NewRequest(http.MethodGet, probeRoutePath, nil))
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, secondResponse)

	assertClientErrorResponse(
		t,
		secondResponse,
		fiber.StatusTooManyRequests,
		rateLimitCode,
		rateLimitMessage,
	)

	if len(eventPublisher.events) != 2 {
		t.Fatalf("published events = %d, want 2", len(eventPublisher.events))
	}

	if eventPublisher.events[1].Status != fiber.StatusTooManyRequests {
		t.Fatalf(
			"published rate limit status = %d, want %d",
			eventPublisher.events[1].Status,
			fiber.StatusTooManyRequests,
		)
	}
}

func TestFiberLimitErrorsReturnClientSafeJSON(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{
			name:        "body too large",
			err:         fiber.ErrRequestEntityTooLarge,
			wantStatus:  fiber.StatusRequestEntityTooLarge,
			wantCode:    requestBodyTooLargeCode,
			wantMessage: requestBodyTooLargeMsg,
		},
		{
			name:        "headers too large",
			err:         fiber.ErrRequestHeaderFieldsTooLarge,
			wantStatus:  fiber.StatusRequestHeaderFieldsTooLarge,
			wantCode:    requestHeadersLargeCode,
			wantMessage: requestHeadersLargeMsg,
		},
		{
			name:        "request timeout",
			err:         fiber.ErrRequestTimeout,
			wantStatus:  fiber.StatusRequestTimeout,
			wantCode:    requestTimeoutCode,
			wantMessage: requestTimeoutMessage,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			app := server.New(productHandlerStub{
				registerFn: func(router fiber.Router) {
					router.Get(probePath, func(_ *fiber.Ctx) error {
						return testCase.err
					})
				},
			}, testLogger(), testTraceIDGenerator(), &eventPublisherStub{events: nil}, testSecurityConfig())

			response, err := app.Test(httptest.NewRequest(http.MethodGet, probeRoutePath, nil))
			if err != nil {
				t.Fatalf(appTestErrorFormat, err)
			}
			defer closeResponseBody(t, response)

			assertClientErrorResponse(
				t,
				response,
				testCase.wantStatus,
				testCase.wantCode,
				testCase.wantMessage,
			)
		})
	}
}

func testLogger() zerolog.Logger {
	return testLoggerWithWriter(io.Discard)
}

func testLoggerWithWriter(writer io.Writer) zerolog.Logger {
	return zerolog.New(writer).With().
		Timestamp().
		Caller().
		Str(serviceLogField, testServiceName).
		Logger()
}

func testTraceIDGenerator() *traceIDGeneratorStub {
	return &traceIDGeneratorStub{
		traceIDs: []uuid.UUID{
			uuid.MustParse(generatedTraceID),
			uuid.MustParse(generatedTraceIDTwo),
			uuid.MustParse(generatedTraceIDThree),
			uuid.MustParse(generatedTraceIDFour),
		},
		index: 0,
	}
}

func testSecurityConfig() server.SecurityConfig {
	return server.SecurityConfig{
		BodyLimitBytes:   maxBodyBytes,
		HeaderLimitBytes: maxHeaderBytes,
		ConcurrencyLimit: maxConcurrentConnections,
		Metrics:          nil,
		RateLimitMax:     rateLimitMax,
		RateLimitWindow:  rateLimitWindow,
		RateLimitStorage: nil,
	}
}

func closeResponseBody(t *testing.T, response *http.Response) {
	t.Helper()

	err := response.Body.Close()
	if err != nil {
		t.Errorf("response.Body.Close() error = %v", err)
	}
}

func assertClientErrorResponse(
	t *testing.T,
	response *http.Response,
	wantStatus int,
	wantCode string,
	wantMessage string,
) {
	t.Helper()

	if response.StatusCode != wantStatus {
		t.Fatalf("error response status = %d, want %d", response.StatusCode, wantStatus)
	}

	var responseBody map[string]string

	err := json.NewDecoder(response.Body).Decode(&responseBody)
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}

	if responseBody["code"] != wantCode || responseBody["message"] != wantMessage {
		t.Fatalf(
			"error response = %#v, want code %q and message %q",
			responseBody,
			wantCode,
			wantMessage,
		)
	}
}

func assertLogString(t *testing.T, entry map[string]any, field string, want string) {
	t.Helper()

	got, ok := entry[field].(string)
	if !ok {
		t.Fatalf("%s log field = %#v, want string", field, entry[field])
	}

	if got != want {
		t.Fatalf("%s log field = %q, want %q", field, got, want)
	}
}

func assertLogFieldExists(t *testing.T, entry map[string]any, field string) {
	t.Helper()

	_, ok := entry[field]
	if !ok {
		t.Fatalf("%s log field is missing", field)
	}
}

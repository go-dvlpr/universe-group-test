package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/events"
	"github.com/godvlpr/universe-group-test/notifications/internal/service"
	"github.com/rs/zerolog"
)

const (
	eventIDField       = "event_id"
	eventTypeField     = "event_type"
	eventID            = "018f8e64-7d00-7cc2-8f79-3250f8a8f002"
	eventType          = events.HTTPRequestCompletedType
	handleErrorFormat  = "HandleHTTPRequestCompleted() error = %v"
	method             = "POST"
	operationCreate    = "create"
	operationDelete    = "delete"
	operationField     = "operation"
	path               = "/api/v1/products"
	productIDField     = "product_id"
	productID          = "018f8e64-7d00-7cc2-8f79-3250f8a8f003"
	route              = "/products"
	sourceServiceField = "source_service"
	sourceService      = "products"
	statusCreated      = 201
	statusFailed       = 500
	statusField        = "status"
	successField       = "success"
	testDurationMS     = int64(25)
	testHour           = 12
	traceIDField       = "trace_id"
	traceID            = "018f8e64-7d00-7cc2-8f79-3250f8a8f001"
)

var errStore = errors.New("store failed")

func TestHandleHTTPRequestCompletedLogsSuccessfulEvent(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	store := newRecordingStore(nil)

	notificationService := service.New(testLogger(&output), store, nil)

	err := notificationService.HandleHTTPRequestCompleted(context.Background(), testEvent(true, statusCreated))
	if err != nil {
		t.Fatalf(handleErrorFormat, err)
	}

	assertStoredEvent(t, store, testEvent(true, statusCreated))

	entry := decodeLogEntry(t, output.Bytes())
	assertStringField(t, entry, traceIDField, traceID)
	assertStringField(t, entry, eventIDField, eventID)
	assertStringField(t, entry, eventTypeField, eventType)
	assertStringField(t, entry, sourceServiceField, sourceService)
	assertStringField(t, entry, "method", method)
	assertStringField(t, entry, "path", path)
	assertStringField(t, entry, "route", route)
	assertBoolField(t, entry, successField, true)
	assertNumberField(t, entry, statusField, statusCreated)
}

func TestHandleHTTPRequestCompletedLogsFailedEvent(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	store := newRecordingStore(nil)

	notificationService := service.New(testLogger(&output), store, nil)

	err := notificationService.HandleHTTPRequestCompleted(context.Background(), testEvent(false, statusFailed))
	if err != nil {
		t.Fatalf(handleErrorFormat, err)
	}

	entry := decodeLogEntry(t, output.Bytes())
	assertStringField(t, entry, "level", "warn")
	assertBoolField(t, entry, successField, false)
	assertNumberField(t, entry, statusField, statusFailed)
}

func TestHandleHTTPRequestCompletedReturnsStoreError(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	notificationService := service.New(
		testLogger(&output),
		newRecordingStore(errStore),
		nil,
	)

	err := notificationService.HandleHTTPRequestCompleted(context.Background(), testEvent(true, statusCreated))
	if !errors.Is(err, errStore) {
		t.Fatalf("HandleHTTPRequestCompleted() error = %v, want %v", err, errStore)
	}

	if output.Len() != 0 {
		t.Fatalf("log output length = %d, want 0", output.Len())
	}
}

func TestHandleProductCreatedLogsEvent(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	notificationService := service.New(testLogger(&output), newRecordingStore(nil), nil)

	err := notificationService.HandleProductCreated(context.Background(), testProductCreatedEvent())
	if err != nil {
		t.Fatalf("HandleProductCreated() error = %v", err)
	}

	entry := decodeLogEntry(t, output.Bytes())
	assertStringField(t, entry, traceIDField, traceID)
	assertStringField(t, entry, eventIDField, eventID)
	assertStringField(t, entry, eventTypeField, events.ProductCreatedType)
	assertStringField(t, entry, sourceServiceField, sourceService)
	assertStringField(t, entry, operationField, operationCreate)
	assertStringField(t, entry, productIDField, productID)
	assertStringField(t, entry, "name", "Notebook")
	assertStringField(t, entry, "price", "4.9900")
}

func TestHandleProductDeletedLogsEvent(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	notificationService := service.New(testLogger(&output), newRecordingStore(nil), nil)

	err := notificationService.HandleProductDeleted(context.Background(), testProductDeletedEvent())
	if err != nil {
		t.Fatalf("HandleProductDeleted() error = %v", err)
	}

	entry := decodeLogEntry(t, output.Bytes())
	assertStringField(t, entry, traceIDField, traceID)
	assertStringField(t, entry, eventIDField, eventID)
	assertStringField(t, entry, eventTypeField, events.ProductDeletedType)
	assertStringField(t, entry, sourceServiceField, sourceService)
	assertStringField(t, entry, operationField, operationDelete)
	assertStringField(t, entry, productIDField, productID)
}

type recordingStore struct {
	event events.HTTPRequestCompleted
	err   error
	calls int
}

func newRecordingStore(err error) *recordingStore {
	var event events.HTTPRequestCompleted

	return &recordingStore{
		event: event,
		err:   err,
		calls: 0,
	}
}

func (s *recordingStore) StoreHTTPRequestCompleted(
	_ context.Context,
	event events.HTTPRequestCompleted,
) error {
	s.calls++
	s.event = event

	return s.err
}

func testEvent(success bool, status int) events.HTTPRequestCompleted {
	return events.HTTPRequestCompleted{
		ID:         eventID,
		Type:       eventType,
		TraceID:    traceID,
		Service:    sourceService,
		Method:     method,
		Path:       path,
		Route:      route,
		Status:     status,
		Success:    success,
		DurationMS: testDurationMS,
		IP:         "127.0.0.1",
		UserAgent:  "test-agent",
		Error:      "",
		OccurredAt: testOccurredAt(),
	}
}

func testProductCreatedEvent() events.ProductCreated {
	return events.ProductCreated{
		ID:          eventID,
		Type:        events.ProductCreatedType,
		TraceID:     traceID,
		Service:     sourceService,
		ProductID:   productID,
		Name:        "Notebook",
		Description: "A4 notebook",
		Price:       "4.9900",
		OccurredAt:  testOccurredAt(),
	}
}

func testProductDeletedEvent() events.ProductDeleted {
	return events.ProductDeleted{
		ID:         eventID,
		Type:       events.ProductDeletedType,
		TraceID:    traceID,
		Service:    sourceService,
		ProductID:  productID,
		OccurredAt: testOccurredAt(),
	}
}

func testOccurredAt() time.Time {
	return time.Date(2026, time.May, 21, testHour, 0, 0, 0, time.UTC)
}

func assertStoredEvent(
	t *testing.T,
	store *recordingStore,
	want events.HTTPRequestCompleted,
) {
	t.Helper()

	if store.calls != 1 {
		t.Fatalf("store calls = %d, want 1", store.calls)
	}

	if store.event != want {
		t.Fatalf("stored event = %#v, want %#v", store.event, want)
	}
}

func testLogger(output *bytes.Buffer) zerolog.Logger {
	return zerolog.New(output).With().
		Timestamp().
		Caller().
		Str("service", "notifications").
		Logger()
}

func decodeLogEntry(t *testing.T, data []byte) map[string]any {
	t.Helper()

	var entry map[string]any

	err := json.Unmarshal(data, &entry)
	if err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	return entry
}

func assertStringField(t *testing.T, entry map[string]any, field string, want string) {
	t.Helper()

	got, ok := entry[field].(string)
	if !ok {
		t.Fatalf("%s field = %#v, want string", field, entry[field])
	}

	if got != want {
		t.Fatalf("%s field = %q, want %q", field, got, want)
	}
}

func assertBoolField(t *testing.T, entry map[string]any, field string, want bool) {
	t.Helper()

	got, ok := entry[field].(bool)
	if !ok {
		t.Fatalf("%s field = %#v, want bool", field, entry[field])
	}

	if got != want {
		t.Fatalf("%s field = %t, want %t", field, got, want)
	}
}

func assertNumberField(t *testing.T, entry map[string]any, field string, want int) {
	t.Helper()

	got, ok := entry[field].(float64)
	if !ok {
		t.Fatalf("%s field = %#v, want number", field, entry[field])
	}

	if got != float64(want) {
		t.Fatalf("%s field = %v, want %d", field, got, want)
	}
}

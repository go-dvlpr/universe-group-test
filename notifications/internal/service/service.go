// Package service contains notification application logic.
package service

import (
	"context"
	"fmt"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/events"
	"github.com/rs/zerolog"
)

const (
	durationField   = "duration_ms"
	eventIDField    = "event_id"
	eventTypeField  = "event_type"
	ipField         = "ip"
	methodField     = "method"
	notificationMsg = "notification event processed"
	operationCreate = "create"
	operationDelete = "delete"
	operationField  = "operation"
	occurredAtField = "occurred_at"
	pathField       = "path"
	productIDField  = "product_id"
	productMsg      = "product event processed"
	routeField      = "route"
	sourceField     = "source_service"
	statusField     = "status"
	successField    = "success"
	traceIDField    = "trace_id"
	userAgentField  = "user_agent"
)

// HTTPRequestCompletedStore stores processed HTTP request notification events.
type HTTPRequestCompletedStore interface {
	StoreHTTPRequestCompleted(ctx context.Context, event events.HTTPRequestCompleted) error
}

// StoreMetrics records notification storage metrics.
type StoreMetrics interface {
	ObserveClickHouseStore(duration time.Duration, storeErr error)
}

// Service processes notification events.
type Service struct {
	logger  zerolog.Logger
	metrics StoreMetrics
	store   HTTPRequestCompletedStore
}

// New creates a notification service.
func New(logger zerolog.Logger, store HTTPRequestCompletedStore, metrics StoreMetrics) Service {
	return Service{
		logger:  logger,
		metrics: metrics,
		store:   store,
	}
}

// HandleHTTPRequestCompleted stores and logs an HTTP request notification event.
func (s Service) HandleHTTPRequestCompleted(ctx context.Context, event events.HTTPRequestCompleted) error {
	startedAt := time.Now()
	err := s.store.StoreHTTPRequestCompleted(ctx, event)
	s.recordStore(time.Since(startedAt), err)

	if err != nil {
		return fmt.Errorf("store http request completed notification: %w", err)
	}

	if !event.Success {
		addEventFields(s.logger.Warn(), event).Msg(notificationMsg)

		return nil
	}

	addEventFields(s.logger.Info(), event).Msg(notificationMsg)

	return nil
}

// HandleProductCreated logs a product creation notification event.
func (s Service) HandleProductCreated(_ context.Context, event events.ProductCreated) error {
	addProductCreatedFields(s.logger.Info(), event).Msg(productMsg)

	return nil
}

// HandleProductDeleted logs a product deletion notification event.
func (s Service) HandleProductDeleted(_ context.Context, event events.ProductDeleted) error {
	addProductDeletedFields(s.logger.Info(), event).Msg(productMsg)

	return nil
}

func addEventFields(logEvent *zerolog.Event, event events.HTTPRequestCompleted) *zerolog.Event {
	return logEvent.
		Str(traceIDField, event.TraceID).
		Str(eventIDField, event.ID).
		Str(eventTypeField, event.Type).
		Str(sourceField, event.Service).
		Str(methodField, event.Method).
		Str(pathField, event.Path).
		Str(routeField, event.Route).
		Int(statusField, event.Status).
		Bool(successField, event.Success).
		Int64(durationField, event.DurationMS).
		Str(ipField, event.IP).
		Str(userAgentField, event.UserAgent).
		Time(occurredAtField, event.OccurredAt).
		Str("error", event.Error)
}

func addProductCreatedFields(logEvent *zerolog.Event, event events.ProductCreated) *zerolog.Event {
	return logEvent.
		Str(traceIDField, event.TraceID).
		Str(eventIDField, event.ID).
		Str(eventTypeField, event.Type).
		Str(sourceField, event.Service).
		Str(operationField, operationCreate).
		Str(productIDField, event.ProductID).
		Str("name", event.Name).
		Str("price", event.Price).
		Time(occurredAtField, event.OccurredAt)
}

func addProductDeletedFields(logEvent *zerolog.Event, event events.ProductDeleted) *zerolog.Event {
	return logEvent.
		Str(traceIDField, event.TraceID).
		Str(eventIDField, event.ID).
		Str(eventTypeField, event.Type).
		Str(sourceField, event.Service).
		Str(operationField, operationDelete).
		Str(productIDField, event.ProductID).
		Time(occurredAtField, event.OccurredAt)
}

func (s Service) recordStore(duration time.Duration, storeErr error) {
	if s.metrics == nil {
		return
	}

	s.metrics.ObserveClickHouseStore(duration, storeErr)
}

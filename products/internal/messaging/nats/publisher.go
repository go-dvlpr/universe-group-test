// Package nats contains NATS JetStream adapters.
package nats

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/config"
	"github.com/godvlpr/universe-group-test/products/internal/events"
	natsgo "github.com/nats-io/nats.go"
	"github.com/rs/zerolog"
)

const (
	connectName       = "products"
	duplicateWindow   = 2 * time.Minute
	eventMaxAge       = 24 * time.Hour
	initialRetryDelay = 100 * time.Millisecond
	maxRetryDelay     = 2 * time.Second
	retryMultiplier   = 2
	streamDescription = "Products integration events"
	traceIDHeader     = "X-Trace-Id"
)

// Publisher publishes products integration events.
type Publisher struct {
	connection *natsgo.Conn
	jetStream  natsgo.JetStreamContext
	config     config.NATSConfig
	metrics    PublishMetrics
}

// PublishMetrics records JetStream publish metrics.
type PublishMetrics interface {
	ObserveNATSPublish(subject string, duration time.Duration, publishErr error)
}

// NewPublisher creates and configures a NATS JetStream publisher.
func NewPublisher(
	ctx context.Context,
	natsConfig config.NATSConfig,
	logger zerolog.Logger,
	metrics PublishMetrics,
) (*Publisher, error) {
	connection, err := connect(natsConfig.URL, logger)
	if err != nil {
		return nil, err
	}

	jetStream, err := connection.JetStream()
	if err != nil {
		connection.Close()

		return nil, fmt.Errorf("create jetstream context: %w", err)
	}

	publisher := &Publisher{
		connection: connection,
		jetStream:  jetStream,
		config:     natsConfig,
		metrics:    metrics,
	}

	err = publisher.ensureStream(ctx)
	if err != nil {
		publisher.Close()

		return nil, err
	}

	return publisher, nil
}

// PublishHTTPRequestCompleted publishes an HTTP request completed event and waits for JetStream pub ack.
func (p *Publisher) PublishHTTPRequestCompleted(
	ctx context.Context,
	event events.HTTPRequestCompleted,
) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal http request completed event: %w", err)
	}

	return p.publish(ctx, p.config.HTTPRequestSubject, event.ID, event.TraceID, payload)
}

// PublishProductCreated publishes a product created event and waits for JetStream pub ack.
func (p *Publisher) PublishProductCreated(ctx context.Context, event events.ProductCreated) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal product created event: %w", err)
	}

	return p.publish(ctx, p.config.HTTPRequestSubject, event.ID, event.TraceID, payload)
}

// PublishProductDeleted publishes a product deleted event and waits for JetStream pub ack.
func (p *Publisher) PublishProductDeleted(ctx context.Context, event events.ProductDeleted) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal product deleted event: %w", err)
	}

	return p.publish(ctx, p.config.HTTPRequestSubject, event.ID, event.TraceID, payload)
}

// Close gracefully drains and closes the NATS connection.
func (p *Publisher) Close() {
	err := p.connection.Drain()
	if err != nil {
		p.connection.Close()
	}
}

func (p *Publisher) publish(
	ctx context.Context,
	subject string,
	eventID string,
	traceID string,
	payload []byte,
) error {
	message := new(natsgo.Msg)
	message.Subject = subject
	message.Header = natsgo.Header{}
	message.Data = payload
	message.Header.Set(traceIDHeader, traceID)

	startedAt := time.Now()
	err := p.publishWithRetry(ctx, message, eventID)
	p.recordPublish(message.Subject, time.Since(startedAt), err)

	return err
}

func (p *Publisher) recordPublish(subject string, duration time.Duration, publishErr error) {
	if p.metrics == nil {
		return
	}

	p.metrics.ObserveNATSPublish(subject, duration, publishErr)
}

func connect(natsURL string, logger zerolog.Logger) (*natsgo.Conn, error) {
	connection, err := natsgo.Connect(
		natsURL,
		natsgo.Name(connectName),
		natsgo.MaxReconnects(-1),
		natsgo.ReconnectWait(time.Second),
		natsgo.DisconnectErrHandler(func(_ *natsgo.Conn, err error) {
			if err != nil {
				logger.Error().Err(err).Msg("nats disconnected")
			}
		}),
		natsgo.ReconnectHandler(func(connection *natsgo.Conn) {
			logger.Info().Str("url", connection.ConnectedUrl()).Msg("nats reconnected")
		}),
		natsgo.ClosedHandler(func(connection *natsgo.Conn) {
			if connection.LastError() != nil {
				logger.Error().Err(connection.LastError()).Msg("nats connection closed")
			}
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("connect nats: %w", err)
	}

	return connection, nil
}

func (p *Publisher) ensureStream(ctx context.Context) error {
	_, err := p.jetStream.StreamInfo(p.config.StreamName, natsgo.Context(ctx))
	if err == nil {
		return nil
	}

	if !errors.Is(err, natsgo.ErrStreamNotFound) {
		return fmt.Errorf("get jetstream stream info: %w", err)
	}

	var streamConfig natsgo.StreamConfig

	streamConfig.Name = p.config.StreamName
	streamConfig.Description = streamDescription
	streamConfig.Subjects = []string{p.config.HTTPRequestSubject}
	streamConfig.Retention = natsgo.LimitsPolicy
	streamConfig.MaxAge = eventMaxAge
	streamConfig.Storage = natsgo.FileStorage
	streamConfig.Replicas = 1
	streamConfig.Duplicates = duplicateWindow

	_, err = p.jetStream.AddStream(&streamConfig, natsgo.Context(ctx))
	if err != nil {
		return fmt.Errorf("add jetstream stream: %w", err)
	}

	return nil
}

func (p *Publisher) publishWithRetry(ctx context.Context, message *natsgo.Msg, eventID string) error {
	var lastErr error

	retryDelay := initialRetryDelay

	for attempt := 1; attempt <= p.config.PublishRetries; attempt++ {
		publishCtx, cancel := context.WithTimeout(ctx, p.config.PublishTimeout)
		_, err := p.jetStream.PublishMsg(message, natsgo.Context(publishCtx), natsgo.MsgId(eventID))

		cancel()

		if err == nil {
			return nil
		}

		lastErr = err

		if attempt == p.config.PublishRetries {
			break
		}

		err = sleep(ctx, retryDelay)
		if err != nil {
			return err
		}

		retryDelay = nextRetryDelay(retryDelay)
	}

	return fmt.Errorf("publish product integration event: %w", lastErr)
}

func nextRetryDelay(current time.Duration) time.Duration {
	next := current * retryMultiplier
	if next > maxRetryDelay {
		return maxRetryDelay
	}

	return next
}

func sleep(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("wait publish retry: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

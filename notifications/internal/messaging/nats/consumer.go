// Package nats contains NATS JetStream adapters.
package nats

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/config"
	"github.com/godvlpr/universe-group-test/notifications/internal/events"
	natsgo "github.com/nats-io/nats.go"
	"github.com/rs/zerolog"
)

// HTTPRequestCompletedHandler handles products HTTP request events.
type HTTPRequestCompletedHandler interface {
	HandleHTTPRequestCompleted(ctx context.Context, event events.HTTPRequestCompleted) error
	HandleProductCreated(ctx context.Context, event events.ProductCreated) error
	HandleProductDeleted(ctx context.Context, event events.ProductDeleted) error
}

// ConsumerMetrics records NATS consumer metrics.
type ConsumerMetrics interface {
	ObserveNATSFetch(result string, duration time.Duration)
	ObserveNATSMessage(result string, duration time.Duration)
}

// Consumer consumes products integration events from JetStream.
type Consumer struct {
	connection *natsgo.Conn
	jetStream  natsgo.JetStreamContext
	config     config.NATSConfig
	handler    HTTPRequestCompletedHandler
	logger     zerolog.Logger
	metrics    ConsumerMetrics
}

// NewConsumer creates and configures a NATS JetStream consumer.
func NewConsumer(
	ctx context.Context,
	natsConfig config.NATSConfig,
	handler HTTPRequestCompletedHandler,
	logger zerolog.Logger,
	metrics ConsumerMetrics,
) (*Consumer, error) {
	connection, err := connect(natsConfig.URL, logger)
	if err != nil {
		return nil, err
	}

	jetStream, err := connection.JetStream()
	if err != nil {
		connection.Close()

		return nil, fmt.Errorf("create jetstream context: %w", err)
	}

	consumer := &Consumer{
		connection: connection,
		jetStream:  jetStream,
		config:     natsConfig,
		handler:    handler,
		logger:     logger,
		metrics:    metrics,
	}

	err = consumer.ensureStream(ctx)
	if err != nil {
		consumer.Close()

		return nil, err
	}

	err = consumer.ensureConsumer(ctx)
	if err != nil {
		consumer.Close()

		return nil, err
	}

	err = consumer.ensureDLQStream(ctx)
	if err != nil {
		consumer.Close()

		return nil, err
	}

	return consumer, nil
}

// Run consumes messages until context cancellation.
func (c *Consumer) Run(ctx context.Context) error {
	subscription, err := c.jetStream.PullSubscribe(
		c.config.HTTPRequestSubject,
		c.config.ConsumerDurable,
		natsgo.Bind(c.config.StreamName, c.config.ConsumerDurable),
		natsgo.ManualAck(),
	)
	if err != nil {
		return fmt.Errorf("pull subscribe: %w", err)
	}

	for {
		err = c.fetchAndHandle(ctx, subscription)
		if err == nil {
			continue
		}

		if errors.Is(err, context.Canceled) {
			return nil
		}

		if errors.Is(err, natsgo.ErrTimeout) {
			continue
		}

		c.logger.Error().Err(err).Msg("consume nats messages")
	}
}

// Close gracefully drains and closes the NATS connection.
func (c *Consumer) Close() {
	err := c.connection.Drain()
	if err != nil {
		c.connection.Close()
	}
}

func connect(natsURL string, logger zerolog.Logger) (*natsgo.Conn, error) {
	connection, err := natsgo.Connect(
		natsURL,
		natsgo.Name(connectName),
		natsgo.MaxReconnects(-1),
		natsgo.ReconnectWait(natsReconnectWait),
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

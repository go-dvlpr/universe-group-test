package nats

import (
	"context"
	"errors"
	"fmt"
	"time"

	natsgo "github.com/nats-io/nats.go"
)

func (c *Consumer) ensureStream(ctx context.Context) error {
	return c.ensureStreamConfig(ctx, c.config.StreamName, streamDescription, c.config.HTTPRequestSubject)
}

func (c *Consumer) ensureDLQStream(ctx context.Context) error {
	return c.ensureStreamConfig(ctx, c.config.DLQStreamName, dlqStreamDescription, c.config.DLQSubject)
}

func (c *Consumer) ensureStreamConfig(
	ctx context.Context,
	streamName string,
	description string,
	subject string,
) error {
	_, err := c.jetStream.StreamInfo(streamName, natsgo.Context(ctx))
	if err == nil {
		return nil
	}

	if !errors.Is(err, natsgo.ErrStreamNotFound) {
		return fmt.Errorf("get jetstream stream info: %w", err)
	}

	var streamConfig natsgo.StreamConfig

	streamConfig.Name = streamName
	streamConfig.Description = description
	streamConfig.Subjects = []string{subject}
	streamConfig.Retention = natsgo.LimitsPolicy
	streamConfig.MaxAge = eventMaxAge
	streamConfig.Storage = natsgo.FileStorage
	streamConfig.Replicas = 1
	streamConfig.Duplicates = duplicateWindow

	_, err = c.jetStream.AddStream(&streamConfig, natsgo.Context(ctx))
	if err != nil {
		return fmt.Errorf("add jetstream stream: %w", err)
	}

	return nil
}

func (c *Consumer) ensureConsumer(ctx context.Context) error {
	_, err := c.jetStream.ConsumerInfo(c.config.StreamName, c.config.ConsumerDurable, natsgo.Context(ctx))
	if err == nil {
		return nil
	}

	if !errors.Is(err, natsgo.ErrConsumerNotFound) {
		return fmt.Errorf("get jetstream consumer info: %w", err)
	}

	var consumerConfig natsgo.ConsumerConfig

	consumerConfig.Durable = c.config.ConsumerDurable
	consumerConfig.AckPolicy = natsgo.AckExplicitPolicy
	consumerConfig.AckWait = c.config.AckWait
	consumerConfig.MaxDeliver = c.config.MaxDeliver
	consumerConfig.FilterSubject = c.config.HTTPRequestSubject
	consumerConfig.DeliverPolicy = natsgo.DeliverAllPolicy
	consumerConfig.ReplayPolicy = natsgo.ReplayInstantPolicy
	consumerConfig.BackOff = retryBackOff(c.config.AckWait)

	_, err = c.jetStream.AddConsumer(c.config.StreamName, &consumerConfig, natsgo.Context(ctx))
	if err != nil {
		return fmt.Errorf("add jetstream consumer: %w", err)
	}

	return nil
}

func retryBackOff(ackWait time.Duration) []time.Duration {
	first := ackWait / consumerAckFactor

	return []time.Duration{first, ackWait}
}

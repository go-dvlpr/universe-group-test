package nats

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/events"
	natsgo "github.com/nats-io/nats.go"
)

type eventEnvelope struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	TraceID string `json:"trace_id"`
}

func (c *Consumer) fetchAndHandle(ctx context.Context, subscription *natsgo.Subscription) error {
	fetchCtx, cancel := context.WithTimeout(ctx, c.config.FetchWait)
	defer cancel()

	startedAt := time.Now()

	messages, err := subscription.Fetch(
		c.config.FetchBatchSize,
		natsgo.Context(fetchCtx),
	)
	if err != nil {
		if ctx.Err() != nil {
			c.recordFetch(natsResultCanceled, startedAt)

			return fmt.Errorf("fetch nats messages canceled: %w", ctx.Err())
		}

		if errors.Is(fetchCtx.Err(), context.DeadlineExceeded) {
			c.recordFetch(natsResultTimeout, startedAt)

			return natsgo.ErrTimeout
		}

		c.recordFetch(natsResultError, startedAt)

		return fmt.Errorf("fetch nats messages: %w", err)
	}

	c.recordFetch(natsResultSuccess, startedAt)

	for _, message := range messages {
		err = c.handleMessage(ctx, message)
		if err != nil {
			c.logger.Error().Err(err).Msg("handle nats message")
		}
	}

	return nil
}

func (c *Consumer) handleMessage(ctx context.Context, message *natsgo.Msg) error {
	startedAt := time.Now()
	result := natsResultProcessed

	defer func() {
		c.recordMessage(result, startedAt)
	}()

	var envelope eventEnvelope

	err := json.Unmarshal(message.Data, &envelope)
	if err != nil {
		result = natsResultDecodeError

		return c.deadLetterAndTerminate(
			ctx,
			message,
			emptyHTTPRequestCompleted(),
			err,
			fmt.Errorf(decodeEventFormat, err),
		)
	}

	switch envelope.Type {
	case events.HTTPRequestCompletedType:
		result, err = c.handleHTTPRequestCompleted(ctx, message)
	case events.ProductCreatedType:
		result, err = c.handleProductCreated(ctx, message)
	case events.ProductDeletedType:
		result, err = c.handleProductDeleted(ctx, message)
	default:
		result = natsResultUnexpectedType

		return c.deadLetterAndTerminate(
			ctx,
			message,
			httpRequestFromEnvelope(envelope),
			errUnexpectedEventType,
			fmt.Errorf(unexpectedEventTypeFormat, errUnexpectedEventType),
		)
	}

	return err
}

func (c *Consumer) handleHTTPRequestCompleted(ctx context.Context, message *natsgo.Msg) (string, error) {
	var event events.HTTPRequestCompleted

	err := json.Unmarshal(message.Data, &event)
	if err != nil {
		return natsResultDecodeError, c.deadLetterAndTerminate(
			ctx,
			message,
			emptyHTTPRequestCompleted(),
			err,
			fmt.Errorf(decodeEventFormat, err),
		)
	}

	err = c.handler.HandleHTTPRequestCompleted(ctx, event)
	if err != nil {
		result := processingErrorResult(message, c.config.MaxDeliver)

		return result, c.handleProcessingError(ctx, message, event, err)
	}

	err = c.ackProcessed(ctx, message, event.ID, event.TraceID)
	if err != nil {
		return natsResultAckError, err
	}

	return natsResultProcessed, nil
}

func (c *Consumer) handleProductCreated(ctx context.Context, message *natsgo.Msg) (string, error) {
	var event events.ProductCreated

	err := json.Unmarshal(message.Data, &event)
	if err != nil {
		return natsResultDecodeError, c.deadLetterAndTerminate(
			ctx,
			message,
			httpRequestFromProductCreated(event),
			err,
			fmt.Errorf(decodeEventFormat, err),
		)
	}

	err = c.handler.HandleProductCreated(ctx, event)
	if err != nil {
		result := processingErrorResult(message, c.config.MaxDeliver)

		return result, c.handleProcessingError(ctx, message, httpRequestFromProductCreated(event), err)
	}

	err = c.ackProcessed(ctx, message, event.ID, event.TraceID)
	if err != nil {
		return natsResultAckError, err
	}

	return natsResultProcessed, nil
}

func (c *Consumer) handleProductDeleted(ctx context.Context, message *natsgo.Msg) (string, error) {
	var event events.ProductDeleted

	err := json.Unmarshal(message.Data, &event)
	if err != nil {
		return natsResultDecodeError, c.deadLetterAndTerminate(
			ctx,
			message,
			httpRequestFromProductDeleted(event),
			err,
			fmt.Errorf(decodeEventFormat, err),
		)
	}

	err = c.handler.HandleProductDeleted(ctx, event)
	if err != nil {
		result := processingErrorResult(message, c.config.MaxDeliver)

		return result, c.handleProcessingError(ctx, message, httpRequestFromProductDeleted(event), err)
	}

	err = c.ackProcessed(ctx, message, event.ID, event.TraceID)
	if err != nil {
		return natsResultAckError, err
	}

	return natsResultProcessed, nil
}

func (c *Consumer) handleProcessingError(
	ctx context.Context,
	message *natsgo.Msg,
	event events.HTTPRequestCompleted,
	cause error,
) error {
	wrappedErr := fmt.Errorf(handleEventFormat, cause)
	if c.shouldDeadLetter(message) {
		dlqErr := c.publishDeadLetter(ctx, message, event, cause)
		if dlqErr != nil {
			return errors.Join(wrappedErr, dlqErr)
		}

		ackErr := ackMessage(ctx, message)
		if ackErr != nil {
			return errors.Join(wrappedErr, ackErr)
		}

		c.logDeadLetter(message, event, cause)

		return nil
	}

	nakErr := message.NakWithDelay(redeliveryDelay(message, c.config.AckWait), natsgo.Context(ctx))
	if nakErr != nil {
		return errors.Join(wrappedErr, nakErr)
	}

	return wrappedErr
}

func (c *Consumer) ackProcessed(
	ctx context.Context,
	message *natsgo.Msg,
	eventID string,
	traceID string,
) error {
	err := ackMessage(ctx, message)
	if err != nil {
		return err
	}

	c.logger.Info().
		Str(traceIDField, traceID).
		Str(eventIDField, eventID).
		Msg("notification event acknowledged")

	return nil
}

func (c *Consumer) deadLetterAndTerminate(
	ctx context.Context,
	message *natsgo.Msg,
	event events.HTTPRequestCompleted,
	cause error,
	wrappedErr error,
) error {
	dlqErr := c.publishDeadLetter(ctx, message, event, cause)
	if dlqErr != nil {
		return errors.Join(wrappedErr, dlqErr)
	}

	termErr := message.Term(natsgo.Context(ctx))
	if termErr != nil {
		return errors.Join(wrappedErr, termErr)
	}

	return wrappedErr
}

func emptyHTTPRequestCompleted() events.HTTPRequestCompleted {
	return events.HTTPRequestCompleted{
		ID:         "",
		Type:       "",
		TraceID:    "",
		Service:    "",
		Method:     "",
		Path:       "",
		Route:      "",
		Status:     0,
		Success:    false,
		DurationMS: 0,
		IP:         "",
		UserAgent:  "",
		Error:      "",
		OccurredAt: time.Time{},
	}
}

func httpRequestFromEnvelope(envelope eventEnvelope) events.HTTPRequestCompleted {
	event := emptyHTTPRequestCompleted()
	event.ID = envelope.ID
	event.Type = envelope.Type
	event.TraceID = envelope.TraceID

	return event
}

func httpRequestFromProductCreated(event events.ProductCreated) events.HTTPRequestCompleted {
	httpEvent := emptyHTTPRequestCompleted()
	httpEvent.ID = event.ID
	httpEvent.Type = event.Type
	httpEvent.TraceID = event.TraceID
	httpEvent.Service = event.Service
	httpEvent.OccurredAt = event.OccurredAt

	return httpEvent
}

func httpRequestFromProductDeleted(event events.ProductDeleted) events.HTTPRequestCompleted {
	httpEvent := emptyHTTPRequestCompleted()
	httpEvent.ID = event.ID
	httpEvent.Type = event.Type
	httpEvent.TraceID = event.TraceID
	httpEvent.Service = event.Service
	httpEvent.OccurredAt = event.OccurredAt

	return httpEvent
}

func processingErrorResult(message *natsgo.Msg, maxDeliver int) string {
	if shouldDeadLetter(message, maxDeliver) {
		return natsResultDeadLetter
	}

	return natsResultRetry
}

func (c *Consumer) shouldDeadLetter(message *natsgo.Msg) bool {
	return shouldDeadLetter(message, c.config.MaxDeliver)
}

func shouldDeadLetter(message *natsgo.Msg, maxDeliverConfig int) bool {
	if maxDeliverConfig <= 0 {
		return false
	}

	metadata, err := message.Metadata()
	if err != nil {
		return false
	}

	maxDeliver, err := strconv.ParseUint(strconv.Itoa(maxDeliverConfig), decimalBase, uint64BitSize)
	if err != nil {
		return false
	}

	return metadata.NumDelivered >= maxDeliver
}

func redeliveryDelay(message *natsgo.Msg, ackWait time.Duration) time.Duration {
	metadata, err := message.Metadata()
	if err != nil {
		return ackWait
	}

	backOff := retryBackOff(ackWait)
	if metadata.NumDelivered <= 1 {
		return backOff[0]
	}

	if metadata.NumDelivered > secondDelivery {
		return backOff[len(backOff)-1]
	}

	return backOff[1]
}

func ackMessage(ctx context.Context, message *natsgo.Msg) error {
	ackCtx, cancel := context.WithTimeout(ctx, natsOperationTimeout)
	defer cancel()

	err := message.AckSync(natsgo.Context(ackCtx))
	if err != nil {
		return fmt.Errorf("ack http request completed event: %w", err)
	}

	return nil
}

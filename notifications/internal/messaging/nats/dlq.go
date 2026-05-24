package nats

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/events"
	natsgo "github.com/nats-io/nats.go"
)

func (c *Consumer) publishDeadLetter(
	ctx context.Context,
	message *natsgo.Msg,
	event events.HTTPRequestCompleted,
	cause error,
) error {
	deadLetterEvent := newDeadLetterEvent(message, event, cause)

	payload, err := json.Marshal(deadLetterEvent)
	if err != nil {
		return fmt.Errorf("marshal dead-letter event: %w", err)
	}

	dlqMessage := &natsgo.Msg{
		Subject: c.config.DLQSubject,
		Reply:   "",
		Header:  natsgo.Header{},
		Data:    payload,
		Sub:     nil,
	}
	dlqMessage.Header.Set(traceIDHeader, deadLetterEvent.TraceID)

	publishCtx, cancel := context.WithTimeout(ctx, natsOperationTimeout)
	defer cancel()

	_, err = c.jetStream.PublishMsg(
		dlqMessage,
		natsgo.Context(publishCtx),
		natsgo.MsgId(deadLetterEvent.ID),
	)
	if err != nil {
		return fmt.Errorf("publish dead-letter event: %w", err)
	}

	return nil
}

func newDeadLetterEvent(
	message *natsgo.Msg,
	event events.HTTPRequestCompleted,
	cause error,
) events.HTTPRequestCompletedDeadLetter {
	metadata, _ := message.Metadata()

	return events.HTTPRequestCompletedDeadLetter{
		ID:                     deadLetterID(message, event, metadata),
		Type:                   events.HTTPRequestCompletedDeadLetterType,
		OriginalEventID:        event.ID,
		OriginalEventType:      event.Type,
		TraceID:                deadLetterTraceID(message, event),
		SourceSubject:          message.Subject,
		SourceStream:           metadataString(metadata, metadataStream),
		SourceConsumer:         metadataString(metadata, metadataConsumer),
		SourceStreamSequence:   metadataSequence(metadata, metadataStreamSequence),
		SourceConsumerSequence: metadataSequence(metadata, metadataConsumerSequence),
		Deliveries:             metadataDeliveries(metadata),
		Error:                  cause.Error(),
		PayloadEncoding:        dlqPayloadEncoding,
		PayloadBase64:          base64.StdEncoding.EncodeToString(message.Data),
		DeadLetteredAt:         time.Now().UTC(),
	}
}

func deadLetterID(
	message *natsgo.Msg,
	event events.HTTPRequestCompleted,
	metadata *natsgo.MsgMetadata,
) string {
	if event.ID != "" {
		return deadLetterIDPrefix + event.ID
	}

	if metadata != nil {
		return deadLetterIDPrefix +
			metadata.Stream +
			"." +
			metadata.Consumer +
			"." +
			strconv.FormatUint(metadata.Sequence.Stream, 10)
	}

	payloadHash := sha256.Sum256(message.Data)

	return deadLetterIDPrefix + hex.EncodeToString(payloadHash[:])
}

func deadLetterTraceID(message *natsgo.Msg, event events.HTTPRequestCompleted) string {
	if event.TraceID != "" {
		return event.TraceID
	}

	return message.Header.Get(traceIDHeader)
}

func (c *Consumer) logDeadLetter(message *natsgo.Msg, event events.HTTPRequestCompleted, cause error) {
	metadata, _ := message.Metadata()

	c.logger.Warn().
		Str(traceIDField, deadLetterTraceID(message, event)).
		Str(eventIDField, event.ID).
		Uint64(deliveriesField, metadataDeliveries(metadata)).
		Err(cause).
		Msg("notification event dead-lettered")
}

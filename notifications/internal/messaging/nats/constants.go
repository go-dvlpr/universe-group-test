package nats

import (
	"errors"
	"time"
)

const (
	connectName               = "notifications"
	consumerAckFactor         = 2
	deadLetterIDPrefix        = "dlq."
	decimalBase               = 10
	decodeEventFormat         = "decode http request completed event: %w"
	deliveriesField           = "deliveries"
	dlqPayloadEncoding        = "base64"
	dlqStreamDescription      = "Dead-lettered products integration events"
	duplicateWindow           = 2 * time.Minute
	eventIDField              = "event_id"
	eventMaxAge               = 24 * time.Hour
	handleEventFormat         = "handle http request completed event: %w"
	natsOperationTimeout      = 5 * time.Second
	natsReconnectWait         = time.Second
	natsResultAckError        = "ack_error"
	natsResultCanceled        = "canceled"
	natsResultDeadLetter      = "dead_letter"
	natsResultDecodeError     = "decode_error"
	natsResultError           = "error"
	natsResultProcessed       = "processed"
	natsResultRetry           = "retry"
	natsResultSuccess         = "success"
	natsResultTimeout         = "timeout"
	natsResultUnexpectedType  = "unexpected_type"
	secondDelivery            = uint64(2)
	streamDescription         = "Products integration events"
	traceIDHeader             = "X-Trace-Id"
	traceIDField              = "trace_id"
	unexpectedEventTypeFormat = "unexpected event type: %w"
	uint64BitSize             = 64
)

var errUnexpectedEventType = errors.New("unexpected event type")

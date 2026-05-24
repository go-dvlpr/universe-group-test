// Package events contains integration event contracts consumed by notifications.
package events

import "time"

// HTTPRequestCompletedType identifies products HTTP request completed events.
const HTTPRequestCompletedType = "products.http_request.completed"

// HTTPRequestCompletedDeadLetterType identifies dead-lettered products HTTP request events.
const HTTPRequestCompletedDeadLetterType = "products.http_request.dead_letter"

// HTTPRequestCompleted is emitted by products after every HTTP request.
type HTTPRequestCompleted struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	TraceID    string    `json:"trace_id"`
	Service    string    `json:"service"`
	Method     string    `json:"method"`
	Path       string    `json:"path"`
	Route      string    `json:"route"`
	Status     int       `json:"status"`
	Success    bool      `json:"success"`
	DurationMS int64     `json:"duration_ms"`
	IP         string    `json:"ip"`
	UserAgent  string    `json:"user_agent"`
	Error      string    `json:"error,omitempty"`
	OccurredAt time.Time `json:"occurred_at"`
}

// HTTPRequestCompletedDeadLetter is emitted when a notification event cannot be processed.
type HTTPRequestCompletedDeadLetter struct {
	ID                     string    `json:"id"`
	Type                   string    `json:"type"`
	OriginalEventID        string    `json:"original_event_id,omitempty"`
	OriginalEventType      string    `json:"original_event_type,omitempty"`
	TraceID                string    `json:"trace_id,omitempty"`
	SourceSubject          string    `json:"source_subject"`
	SourceStream           string    `json:"source_stream,omitempty"`
	SourceConsumer         string    `json:"source_consumer,omitempty"`
	SourceStreamSequence   uint64    `json:"source_stream_sequence,omitempty"`
	SourceConsumerSequence uint64    `json:"source_consumer_sequence,omitempty"`
	Deliveries             uint64    `json:"deliveries"`
	Error                  string    `json:"error"`
	PayloadEncoding        string    `json:"payload_encoding"`
	PayloadBase64          string    `json:"payload_base64"`
	DeadLetteredAt         time.Time `json:"dead_lettered_at"`
}

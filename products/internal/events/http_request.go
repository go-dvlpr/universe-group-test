// Package events contains integration event contracts.
package events

import "time"

// HTTPRequestCompletedType identifies products HTTP request completed events.
const HTTPRequestCompletedType = "products.http_request.completed"

// HTTPRequestCompleted is published after every products HTTP request.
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

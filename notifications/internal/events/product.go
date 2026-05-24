package events

import "time"

const (
	// ProductCreatedType identifies product creation events.
	ProductCreatedType = "products.product.created"
	// ProductDeletedType identifies product deletion events.
	ProductDeletedType = "products.product.deleted"
)

// ProductCreated is emitted by products after a product is created.
type ProductCreated struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	TraceID     string    `json:"trace_id,omitempty"`
	Service     string    `json:"service"`
	ProductID   string    `json:"product_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Price       string    `json:"price"`
	OccurredAt  time.Time `json:"occurred_at"`
}

// ProductDeleted is emitted by products after a product is deleted.
type ProductDeleted struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	TraceID    string    `json:"trace_id,omitempty"`
	Service    string    `json:"service"`
	ProductID  string    `json:"product_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

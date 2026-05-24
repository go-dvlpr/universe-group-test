// Package domain contains product domain models.
package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Product is the domain representation of a product.
type Product struct {
	ID          uuid.UUID
	Name        string
	Description string
	Price       decimal.Decimal
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// CreateProductParams contains validated input for creating a product.
type CreateProductParams struct {
	Name        string
	Description string
	Price       decimal.Decimal
}

// CreateProductRecord contains persistence data for creating a product.
type CreateProductRecord struct {
	ID          uuid.UUID
	Name        string
	Description string
	Price       decimal.Decimal
}

// Pagination contains list paging parameters.
type Pagination struct {
	Limit  int32
	Offset int32
}

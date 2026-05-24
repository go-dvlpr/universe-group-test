// Package postgres contains PostgreSQL product repository adapters.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"math/big"

	"github.com/godvlpr/universe-group-test/products/internal/domain"
	db "github.com/godvlpr/universe-group-test/products/internal/storage/postgres/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

var errInvalidNumeric = errors.New("invalid product price numeric")

// Repository persists products in PostgreSQL.
type Repository struct {
	queries *db.Queries
}

// NewRepository creates a PostgreSQL product repository.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		queries: db.New(pool),
	}
}

// Create inserts a product.
func (r *Repository) Create(ctx context.Context, params domain.CreateProductRecord) (domain.Product, error) {
	row, err := r.queries.CreateProduct(ctx, db.CreateProductParams{
		ID:          params.ID,
		Name:        params.Name,
		Description: params.Description,
		Price:       numericFromDecimal(params.Price),
	})
	if err != nil {
		return domain.Product{}, fmt.Errorf("create product query: %w", err)
	}

	product, err := newProduct(row)
	if err != nil {
		return domain.Product{}, fmt.Errorf("map created product row: %w", err)
	}

	return product, nil
}

// Delete removes a product by id.
func (r *Repository) Delete(ctx context.Context, id uuid.UUID) (bool, error) {
	rowsAffected, err := r.queries.DeleteProduct(ctx, id)
	if err != nil {
		return false, fmt.Errorf("delete product query: %w", err)
	}

	return rowsAffected > 0, nil
}

// List returns products using pagination.
func (r *Repository) List(ctx context.Context, pagination domain.Pagination) ([]domain.Product, error) {
	rows, err := r.queries.ListProducts(ctx, db.ListProductsParams{
		PageLimit:  pagination.Limit,
		PageOffset: pagination.Offset,
	})
	if err != nil {
		return nil, fmt.Errorf("list products query: %w", err)
	}

	products := make([]domain.Product, 0, len(rows))
	for _, row := range rows {
		product, err := newProduct(row)
		if err != nil {
			return nil, fmt.Errorf("map listed product row: %w", err)
		}

		products = append(products, product)
	}

	return products, nil
}

// NameExists checks whether a product name is already used.
func (r *Repository) NameExists(ctx context.Context, name string) (bool, error) {
	exists, err := r.queries.ProductNameExists(ctx, name)
	if err != nil {
		return false, fmt.Errorf("product name exists query: %w", err)
	}

	return exists, nil
}

func newProduct(row db.Product) (domain.Product, error) {
	price, err := decimalFromNumeric(row.Price)
	if err != nil {
		return domain.Product{}, err
	}

	return domain.Product{
		ID:          row.ID,
		Name:        row.Name,
		Description: row.Description,
		Price:       price,
		CreatedAt:   row.CreatedAt.Time,
		UpdatedAt:   row.UpdatedAt.Time,
	}, nil
}

func numericFromDecimal(value decimal.Decimal) pgtype.Numeric {
	return pgtype.Numeric{
		Int:              new(big.Int).Set(value.Coefficient()),
		Exp:              value.Exponent(),
		NaN:              false,
		InfinityModifier: pgtype.Finite,
		Valid:            true,
	}
}

func decimalFromNumeric(value pgtype.Numeric) (decimal.Decimal, error) {
	if !value.Valid || value.NaN || value.InfinityModifier != pgtype.Finite {
		return decimal.Decimal{}, errInvalidNumeric
	}

	if value.Int == nil {
		return decimal.Decimal{}, errInvalidNumeric
	}

	return decimal.NewFromBigInt(value.Int, value.Exp), nil
}

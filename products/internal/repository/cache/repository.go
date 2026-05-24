// Package cache contains caching repository decorators.
package cache

import (
	"context"
	"fmt"

	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

const (
	cacheOperationField = "cache_operation"
	createOperation     = "create"
	deleteOperation     = "delete"
	listOperation       = "list"
)

// ProductRepository describes product persistence behavior.
type ProductRepository interface {
	Create(ctx context.Context, params domain.CreateProductRecord) (domain.Product, error)
	Delete(ctx context.Context, id uuid.UUID) (bool, error)
	List(ctx context.Context, pagination domain.Pagination) ([]domain.Product, error)
	NameExists(ctx context.Context, name string) (bool, error)
}

// ProductListCache describes product list cache behavior.
type ProductListCache interface {
	GetProductList(ctx context.Context, pagination domain.Pagination) ([]domain.Product, bool, error)
	SetProductList(ctx context.Context, pagination domain.Pagination, products []domain.Product) error
	InvalidateProductLists(ctx context.Context) error
}

// Repository adds Redis-backed product caching around a product repository.
type Repository struct {
	repository ProductRepository
	cache      ProductListCache
	logger     zerolog.Logger
}

// NewRepository creates a caching product repository decorator.
func NewRepository(
	repository ProductRepository,
	cache ProductListCache,
	logger zerolog.Logger,
) *Repository {
	return &Repository{
		repository: repository,
		cache:      cache,
		logger:     logger,
	}
}

// Create inserts a product and invalidates cached product lists.
func (r *Repository) Create(ctx context.Context, params domain.CreateProductRecord) (domain.Product, error) {
	product, err := r.repository.Create(ctx, params)
	if err != nil {
		return domain.Product{}, fmt.Errorf("create product repository: %w", err)
	}

	r.invalidateProductLists(ctx, createOperation)

	return product, nil
}

// Delete removes a product by id and invalidates cached product lists on success.
func (r *Repository) Delete(ctx context.Context, id uuid.UUID) (bool, error) {
	deleted, err := r.repository.Delete(ctx, id)
	if err != nil {
		return false, fmt.Errorf("delete product repository: %w", err)
	}

	if deleted {
		r.invalidateProductLists(ctx, deleteOperation)
	}

	return deleted, nil
}

// List returns products from cache when available, otherwise from the wrapped repository.
func (r *Repository) List(ctx context.Context, pagination domain.Pagination) ([]domain.Product, error) {
	products, hit, err := r.cache.GetProductList(ctx, pagination)
	if err != nil {
		r.logCacheError(err, listOperation, "get product list cache")
	} else if hit {
		return products, nil
	}

	products, err = r.repository.List(ctx, pagination)
	if err != nil {
		return nil, fmt.Errorf("list products repository: %w", err)
	}

	err = r.cache.SetProductList(ctx, pagination, products)
	if err != nil {
		r.logCacheError(err, listOperation, "set product list cache")
	}

	return products, nil
}

// NameExists checks whether a product name is already used.
func (r *Repository) NameExists(ctx context.Context, name string) (bool, error) {
	exists, err := r.repository.NameExists(ctx, name)
	if err != nil {
		return false, fmt.Errorf("product name exists repository: %w", err)
	}

	return exists, nil
}

func (r *Repository) invalidateProductLists(ctx context.Context, operation string) {
	err := r.cache.InvalidateProductLists(ctx)
	if err != nil {
		r.logCacheError(err, operation, "invalidate product list cache")
	}
}

func (r *Repository) logCacheError(err error, operation string, message string) {
	r.logger.Warn().
		Err(fmt.Errorf("%s: %w", operation, err)).
		Str(cacheOperationField, operation).
		Msg(message)
}

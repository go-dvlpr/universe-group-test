// Package service contains product business logic.
package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/godvlpr/universe-group-test/products/internal/events"
	"github.com/godvlpr/universe-group-test/products/internal/logging"
	"github.com/google/uuid"
)

const (
	defaultListLimit = int32(20)
	maxListLimit     = int32(100)
	operationCreate  = "create"
	operationDelete  = "delete"
	serviceName      = "products"
)

var (
	// ErrInvalidProductID indicates that a product id is missing or invalid.
	ErrInvalidProductID = errors.New("invalid product id")
	// ErrInvalidProductName indicates that a product name is missing.
	ErrInvalidProductName = errors.New("invalid product name")
	// ErrInvalidProductDescription indicates that a product description is invalid.
	ErrInvalidProductDescription = errors.New("invalid product description")
	// ErrInvalidProductPrice indicates that a product price is not positive.
	ErrInvalidProductPrice = errors.New("invalid product price")
	// ErrProductNameAlreadyExists indicates that a product name is already used.
	ErrProductNameAlreadyExists = errors.New("product name already exists")
	// ErrProductNotFound indicates that a product does not exist.
	ErrProductNotFound = errors.New("product not found")
)

// Repository describes product persistence behavior.
type Repository interface {
	Create(ctx context.Context, params domain.CreateProductRecord) (domain.Product, error)
	Delete(ctx context.Context, id uuid.UUID) (bool, error)
	List(ctx context.Context, pagination domain.Pagination) ([]domain.Product, error)
	NameExists(ctx context.Context, name string) (bool, error)
}

// IDGenerator describes product ID generation behavior.
type IDGenerator interface {
	New() (uuid.UUID, error)
}

// ProductEventPublisher publishes product lifecycle integration events.
type ProductEventPublisher interface {
	PublishProductCreated(ctx context.Context, event events.ProductCreated) error
	PublishProductDeleted(ctx context.Context, event events.ProductDeleted) error
}

// ProductMetrics records product business metrics.
type ProductMetrics interface {
	ObserveProductOperation(operation string, success bool)
}

// Service contains product business logic.
type Service struct {
	eventPublisher ProductEventPublisher
	idGenerator    IDGenerator
	metrics        ProductMetrics
	repository     Repository
}

// New creates a product service.
func New(
	repository Repository,
	idGenerator IDGenerator,
	eventPublisher ProductEventPublisher,
	metrics ProductMetrics,
) *Service {
	return &Service{
		eventPublisher: eventPublisher,
		idGenerator:    idGenerator,
		metrics:        metrics,
		repository:     repository,
	}
}

// CreateProduct validates and creates a product.
func (s *Service) CreateProduct(
	ctx context.Context,
	params domain.CreateProductParams,
) (domain.Product, error) {
	createdProduct, err := s.createProduct(ctx, params)
	s.recordProductOperation(operationCreate, err == nil)

	return createdProduct, err
}

// DeleteProduct deletes a product by id.
func (s *Service) DeleteProduct(ctx context.Context, id uuid.UUID) error {
	err := s.deleteProduct(ctx, id)
	s.recordProductOperation(operationDelete, err == nil)

	return err
}

// ListProducts returns products using normalized pagination parameters.
func (s *Service) ListProducts(
	ctx context.Context,
	pagination domain.Pagination,
) ([]domain.Product, domain.Pagination, error) {
	pagination = normalizePagination(pagination)

	products, err := s.repository.List(ctx, pagination)
	if err != nil {
		return nil, domain.Pagination{}, fmt.Errorf("list products: %w", err)
	}

	return products, pagination, nil
}

func (s *Service) createProduct(
	ctx context.Context,
	params domain.CreateProductParams,
) (domain.Product, error) {
	params.Name = normalizeProductName(params.Name)
	params.Description = normalizeProductDescription(params.Description)

	if !isValidProductName(params.Name) {
		return domain.Product{}, ErrInvalidProductName
	}

	if !isValidProductDescription(params.Description) {
		return domain.Product{}, ErrInvalidProductDescription
	}

	if !isValidPrice(params.Price) {
		return domain.Product{}, ErrInvalidProductPrice
	}

	nameExists, err := s.repository.NameExists(ctx, params.Name)
	if err != nil {
		return domain.Product{}, fmt.Errorf("check product name uniqueness: %w", err)
	}

	if nameExists {
		return domain.Product{}, ErrProductNameAlreadyExists
	}

	productID, err := s.idGenerator.New()
	if err != nil {
		return domain.Product{}, fmt.Errorf("generate product id: %w", err)
	}

	createdProduct, err := s.repository.Create(ctx, domain.CreateProductRecord{
		ID:          productID,
		Name:        params.Name,
		Description: params.Description,
		Price:       params.Price,
	})
	if err != nil {
		return domain.Product{}, fmt.Errorf("create product: %w", err)
	}

	err = s.publishProductCreated(ctx, createdProduct)
	if err != nil {
		return domain.Product{}, err
	}

	return createdProduct, nil
}

func (s *Service) deleteProduct(ctx context.Context, productID uuid.UUID) error {
	if productID == uuid.Nil {
		return ErrInvalidProductID
	}

	deleted, err := s.repository.Delete(ctx, productID)
	if err != nil {
		return fmt.Errorf("delete product: %w", err)
	}

	if !deleted {
		return ErrProductNotFound
	}

	err = s.publishProductDeleted(ctx, productID)
	if err != nil {
		return err
	}

	return nil
}

func normalizePagination(pagination domain.Pagination) domain.Pagination {
	if pagination.Limit <= 0 {
		pagination.Limit = defaultListLimit
	}

	if pagination.Limit > maxListLimit {
		pagination.Limit = maxListLimit
	}

	if pagination.Offset < 0 {
		pagination.Offset = 0
	}

	return pagination
}

func (s *Service) publishProductCreated(ctx context.Context, product domain.Product) error {
	if s.eventPublisher == nil {
		return nil
	}

	eventID, err := s.idGenerator.New()
	if err != nil {
		return fmt.Errorf("generate product created event id: %w", err)
	}

	err = s.eventPublisher.PublishProductCreated(ctx, events.ProductCreated{
		ID:          eventID.String(),
		Type:        events.ProductCreatedType,
		TraceID:     traceIDFromContext(ctx),
		Service:     serviceName,
		ProductID:   product.ID.String(),
		Name:        product.Name,
		Description: product.Description,
		Price:       product.Price.StringFixedBank(maxPriceScale),
		OccurredAt:  product.CreatedAt.UTC(),
	})
	if err != nil {
		return fmt.Errorf("publish product created event: %w", err)
	}

	return nil
}

func (s *Service) publishProductDeleted(ctx context.Context, productID uuid.UUID) error {
	if s.eventPublisher == nil {
		return nil
	}

	eventID, err := s.idGenerator.New()
	if err != nil {
		return fmt.Errorf("generate product deleted event id: %w", err)
	}

	err = s.eventPublisher.PublishProductDeleted(ctx, events.ProductDeleted{
		ID:         eventID.String(),
		Type:       events.ProductDeletedType,
		TraceID:    traceIDFromContext(ctx),
		Service:    serviceName,
		ProductID:  productID.String(),
		OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		return fmt.Errorf("publish product deleted event: %w", err)
	}

	return nil
}

func traceIDFromContext(ctx context.Context) string {
	traceID, ok := logging.TraceIDFromContext(ctx)
	if !ok {
		return ""
	}

	return traceID
}

func (s *Service) recordProductOperation(operation string, success bool) {
	if s.metrics == nil {
		return
	}

	s.metrics.ObserveProductOperation(operation, success)
}

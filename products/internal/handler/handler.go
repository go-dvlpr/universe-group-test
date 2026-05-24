// Package handler contains product HTTP transport handlers.
package handler

import (
	"context"

	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const (
	productsPath  = "/products"
	productIDPath = "/products/:id"
)

// ProductService describes product use cases used by HTTP transport.
type ProductService interface {
	CreateProduct(ctx context.Context, params domain.CreateProductParams) (domain.Product, error)
	DeleteProduct(ctx context.Context, id uuid.UUID) error
	ListProducts(ctx context.Context, pagination domain.Pagination) ([]domain.Product, domain.Pagination, error)
}

// Handler exposes product HTTP endpoints.
type Handler struct {
	service ProductService
}

// New creates a product HTTP handler.
func New(service ProductService) *Handler {
	return &Handler{
		service: service,
	}
}

// RegisterRoutes registers product routes.
func (h *Handler) RegisterRoutes(router fiber.Router) {
	router.Post(productsPath, h.CreateProduct)
	router.Delete(productIDPath, h.DeleteProduct)
	router.Get(productsPath, h.ListProducts)
}

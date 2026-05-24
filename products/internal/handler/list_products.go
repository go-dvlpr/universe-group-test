package handler

import (
	"fmt"

	"github.com/godvlpr/universe-group-test/products/internal/clienterror"
	"github.com/gofiber/fiber/v2"
)

// ListProducts returns products with pagination.
//
// @Summary List products
// @Tags products
// @Produce json
// @Param limit query int false "Page size"
// @Param offset query int false "Page offset"
// @Success 200 {object} ProductListResponse
// @Failure 400 {object} ErrorResponse
// @Failure 429 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /api/v1/products [get]
func (h *Handler) ListProducts(ctx *fiber.Ctx) error {
	pagination, err := parsePagination(ctx)
	if err != nil {
		return writeError(ctx, clientErrorFromError(err))
	}

	products, pagination, err := h.service.ListProducts(ctx.UserContext(), pagination)
	if err != nil {
		return writeError(ctx, clienterror.Internal())
	}

	response := ProductListResponse{
		Items:  make([]ProductResponse, 0, len(products)),
		Limit:  pagination.Limit,
		Offset: pagination.Offset,
	}
	for _, product := range products {
		response.Items = append(response.Items, newProductResponse(product))
	}

	err = ctx.JSON(response)
	if err != nil {
		return fmt.Errorf("write list products response: %w", err)
	}

	return nil
}

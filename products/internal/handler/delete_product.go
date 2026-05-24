package handler

import (
	"fmt"

	"github.com/godvlpr/universe-group-test/products/internal/clienterror"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// DeleteProduct deletes a product.
//
// @Summary Delete product
// @Tags products
// @Produce json
// @Param id path string true "Product UUID v7"
// @Success 204
// @Failure 400 {object} ErrorResponse
// @Failure 404 {object} ErrorResponse
// @Failure 429 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /api/v1/products/{id} [delete]
func (h *Handler) DeleteProduct(ctx *fiber.Ctx) error {
	id, err := uuid.Parse(ctx.Params("id"))
	if err != nil {
		return writeError(ctx, clienterror.InvalidProductID())
	}

	err = h.service.DeleteProduct(ctx.UserContext(), id)
	if err != nil {
		return writeError(ctx, clientErrorFromServiceError(err))
	}

	err = ctx.SendStatus(fiber.StatusNoContent)
	if err != nil {
		return fmt.Errorf("write delete product response: %w", err)
	}

	return nil
}

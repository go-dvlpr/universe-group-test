package handler

import (
	"fmt"
	"regexp"

	"github.com/godvlpr/universe-group-test/products/internal/clienterror"
	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/gofiber/fiber/v2"
	"github.com/shopspring/decimal"
)

const maxProductPriceInputLength = len("999999999.9999")

var productPricePattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})(\.[0-9]{1,4})?$`)

// CreateProduct creates a product.
//
// @Summary Create product
// @Tags products
// @Accept json
// @Produce json
// @Param request body CreateProductRequest true "Product payload"
// @Success 201 {object} ProductResponse
// @Failure 400 {object} ErrorResponse
// @Failure 409 {object} ErrorResponse
// @Failure 429 {object} ErrorResponse
// @Failure 500 {object} ErrorResponse
// @Router /api/v1/products [post]
func (h *Handler) CreateProduct(ctx *fiber.Ctx) error {
	var request CreateProductRequest

	err := ctx.BodyParser(&request)
	if err != nil {
		return writeError(ctx, clienterror.InvalidRequestBody())
	}

	price, err := parseProductPrice(request.Price)
	if err != nil {
		return writeError(ctx, clienterror.InvalidProductPrice())
	}

	createdProduct, err := h.service.CreateProduct(ctx.UserContext(), domain.CreateProductParams{
		Name:        request.Name,
		Description: request.Description,
		Price:       price,
	})
	if err != nil {
		return writeError(ctx, clientErrorFromServiceError(err))
	}

	err = ctx.Status(fiber.StatusCreated).JSON(newProductResponse(createdProduct))
	if err != nil {
		return fmt.Errorf("write create product response: %w", err)
	}

	return nil
}

func parseProductPrice(value string) (decimal.Decimal, error) {
	if value == "" ||
		len(value) > maxProductPriceInputLength ||
		!productPricePattern.MatchString(value) {
		return decimal.Decimal{}, clienterror.InvalidProductPrice()
	}

	price, err := decimal.NewFromString(value)
	if err != nil {
		return decimal.Decimal{}, fmt.Errorf("parse product price: %w", err)
	}

	return price, nil
}

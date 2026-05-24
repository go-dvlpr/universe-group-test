package handler

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/clienterror"
	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/godvlpr/universe-group-test/products/internal/service"
	"github.com/gofiber/fiber/v2"
)

const (
	decimalBase  = 10
	int32BitSize = 32
	limitQuery   = "limit"
	offsetQuery  = "offset"
	priceScale   = int32(4)
)

func parsePagination(ctx *fiber.Ctx) (domain.Pagination, error) {
	limit, err := parseOptionalInt32(ctx.Query(limitQuery))
	if err != nil {
		return domain.Pagination{}, clienterror.InvalidLimit()
	}

	offset, err := parseOptionalInt32(ctx.Query(offsetQuery))
	if err != nil {
		return domain.Pagination{}, clienterror.InvalidOffset()
	}

	return domain.Pagination{
		Limit:  limit,
		Offset: offset,
	}, nil
}

func parseOptionalInt32(value string) (int32, error) {
	if value == "" {
		return 0, nil
	}

	parsed, err := strconv.ParseInt(value, decimalBase, int32BitSize)
	if err != nil {
		return 0, fmt.Errorf("parse int32 query value: %w", err)
	}

	return int32(parsed), nil
}

func clientErrorFromServiceError(err error) clienterror.Error {
	switch {
	case errors.Is(err, service.ErrInvalidProductID):
		return clienterror.InvalidProductID()
	case errors.Is(err, service.ErrInvalidProductName):
		return clienterror.InvalidProductName()
	case errors.Is(err, service.ErrInvalidProductDescription):
		return clienterror.InvalidProductDescription()
	case errors.Is(err, service.ErrInvalidProductPrice):
		return clienterror.InvalidProductPrice()
	case errors.Is(err, service.ErrProductNameAlreadyExists):
		return clienterror.ProductNameAlreadyExists()
	case errors.Is(err, service.ErrProductNotFound):
		return clienterror.ProductNotFound()
	default:
		return clienterror.Internal()
	}
}

func clientErrorFromError(err error) clienterror.Error {
	var clientErr clienterror.Error
	if errors.As(err, &clientErr) {
		return clientErr
	}

	return clienterror.Internal()
}

func newProductResponse(product domain.Product) ProductResponse {
	return ProductResponse{
		ID:          product.ID.String(),
		Name:        product.Name,
		Description: product.Description,
		Price:       product.Price.StringFixed(priceScale),
		CreatedAt:   product.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   product.UpdatedAt.Format(time.RFC3339),
	}
}

func writeError(ctx *fiber.Ctx, clientErr clienterror.Error) error {
	response := clientErr.Response()

	err := ctx.Status(clientErr.Status()).JSON(ErrorResponse{
		Code:    response.Code,
		Message: response.Message,
	})
	if err != nil {
		return fmt.Errorf("write error response: %w", err)
	}

	return nil
}

package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/godvlpr/universe-group-test/products/internal/handler"
	productservice "github.com/godvlpr/universe-group-test/products/internal/service"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var errDatabase = errors.New("database error")

const (
	appTestErrorFormat          = "app.Test() error = %v"
	contentTypeHeader           = "Content-Type"
	createProductBody           = `{"name":"Notebook","description":"A4 notebook","price":"4.9900"}`
	decodeErrorFormat           = "Decode() error = %v"
	internalErrorCode           = "internal_error"
	internalErrorMessage        = "internal server error"
	jsonContentType             = "application/json"
	productInvalidIDPath        = "/products/not-a-uuid"
	productInvalidLimitPath     = "/products?limit=bad"
	productsPath                = "/products"
	productsPaginationPath      = "/products?limit=5&offset=10"
	statusErrorFormat           = "status = %d, want %d"
	testProductDescription      = "A4 notebook"
	testProductName             = "Notebook"
	testProductNameAlreadyCode  = "product_name_already_exists"
	testProductNameAlreadyError = "product name already exists"
	testProductPrice            = "4.9900"
	testProductsLimit           = int32(5)
	testProductsOffset          = int32(10)
)

func testProductID() uuid.UUID {
	return uuid.MustParse("018f8e64-7d00-7cc2-8f79-3250f8a8f001")
}

func testNow() time.Time {
	return time.Date(2026, time.May, 21, 12, 0, 0, 0, time.UTC)
}

func testProductPriceDecimal() decimal.Decimal {
	return decimal.RequireFromString(testProductPrice)
}

type productServiceMock struct {
	createFn func(ctx context.Context, params domain.CreateProductParams) (domain.Product, error)
	deleteFn func(ctx context.Context, id uuid.UUID) error
	listFn   func(ctx context.Context, pagination domain.Pagination) ([]domain.Product, domain.Pagination, error)
}

func (m productServiceMock) CreateProduct(
	ctx context.Context,
	params domain.CreateProductParams,
) (domain.Product, error) {
	return m.createFn(ctx, params)
}

func (m productServiceMock) DeleteProduct(ctx context.Context, id uuid.UUID) error {
	return m.deleteFn(ctx, id)
}

func (m productServiceMock) ListProducts(
	ctx context.Context,
	pagination domain.Pagination,
) ([]domain.Product, domain.Pagination, error) {
	return m.listFn(ctx, pagination)
}

func TestHandlerCreateProduct(t *testing.T) {
	t.Parallel()

	now := testNow()
	service := newProductServiceMock()
	service.createFn = func(_ context.Context, params domain.CreateProductParams) (domain.Product, error) {
		if params.Name != testProductName {
			t.Fatalf("Name = %q, want %s", params.Name, testProductName)
		}

		if !params.Price.Equal(testProductPriceDecimal()) {
			t.Fatalf("Price = %s, want %s", params.Price.String(), testProductPrice)
		}

		if params.Description != testProductDescription {
			t.Fatalf("Description = %q, want %s", params.Description, testProductDescription)
		}

		return domain.Product{
			ID:          testProductID(),
			Name:        params.Name,
			Description: params.Description,
			Price:       params.Price,
			CreatedAt:   now,
			UpdatedAt:   now,
		}, nil
	}

	app := newTestApp(service)
	body := bytes.NewBufferString(createProductBody)
	request := httptest.NewRequest(http.MethodPost, productsPath, body)
	request.Header.Set(contentTypeHeader, jsonContentType)

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusCreated {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusCreated)
	}

	var got handler.ProductResponse

	err = json.NewDecoder(response.Body).Decode(&got)
	if err != nil {
		t.Fatalf(decodeErrorFormat, err)
	}

	if got.ID != testProductID().String() ||
		got.Name != testProductName ||
		got.Price != testProductPrice {
		t.Fatalf("response = %#v, want created product", got)
	}
}

func TestHandlerCreateProductValidationError(t *testing.T) {
	t.Parallel()

	service := newProductServiceMock()
	service.createFn = func(_ context.Context, _ domain.CreateProductParams) (domain.Product, error) {
		return domain.Product{}, productservice.ErrInvalidProductName
	}

	app := newTestApp(service)
	request := httptest.NewRequest(
		http.MethodPost,
		productsPath,
		bytes.NewBufferString(`{"name":"","price":"4.9900"}`),
	)
	request.Header.Set(contentTypeHeader, jsonContentType)

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusBadRequest {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusBadRequest)
	}

	assertErrorResponse(t, response, "invalid_product_name", "invalid product name")
}

func TestHandlerCreateProductDescriptionValidationError(t *testing.T) {
	t.Parallel()

	service := newProductServiceMock()
	service.createFn = func(_ context.Context, _ domain.CreateProductParams) (domain.Product, error) {
		return domain.Product{}, productservice.ErrInvalidProductDescription
	}

	app := newTestApp(service)
	request := httptest.NewRequest(
		http.MethodPost,
		productsPath,
		bytes.NewBufferString(createProductBody),
	)
	request.Header.Set(contentTypeHeader, jsonContentType)

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusBadRequest {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusBadRequest)
	}

	assertErrorResponse(t, response, "invalid_product_description", "invalid product description")
}

func TestHandlerCreateProductInvalidPriceFormat(t *testing.T) {
	t.Parallel()

	service := newProductServiceMock()
	service.createFn = func(_ context.Context, _ domain.CreateProductParams) (domain.Product, error) {
		t.Fatal("CreateProduct() must not be called for invalid price format")

		return emptyProduct(), nil
	}

	app := newTestApp(service)
	request := httptest.NewRequest(
		http.MethodPost,
		productsPath,
		bytes.NewBufferString(`{"name":"Notebook","description":"A4 notebook","price":"1.12345"}`),
	)
	request.Header.Set(contentTypeHeader, jsonContentType)

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusBadRequest {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusBadRequest)
	}

	assertErrorResponse(t, response, "invalid_product_price", "invalid product price")
}

func TestHandlerCreateProductServiceError(t *testing.T) {
	t.Parallel()

	service := newProductServiceMock()
	service.createFn = func(_ context.Context, _ domain.CreateProductParams) (domain.Product, error) {
		return domain.Product{}, errDatabase
	}

	app := newTestApp(service)
	request := httptest.NewRequest(
		http.MethodPost,
		productsPath,
		bytes.NewBufferString(createProductBody),
	)
	request.Header.Set(contentTypeHeader, jsonContentType)

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusInternalServerError {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusInternalServerError)
	}

	assertErrorResponse(t, response, internalErrorCode, internalErrorMessage)
}

func TestHandlerCreateProductNameAlreadyExists(t *testing.T) {
	t.Parallel()

	service := newProductServiceMock()
	service.createFn = func(_ context.Context, _ domain.CreateProductParams) (domain.Product, error) {
		return domain.Product{}, productservice.ErrProductNameAlreadyExists
	}

	app := newTestApp(service)
	request := httptest.NewRequest(
		http.MethodPost,
		productsPath,
		bytes.NewBufferString(createProductBody),
	)
	request.Header.Set(contentTypeHeader, jsonContentType)

	response, err := app.Test(request)
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusConflict {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusConflict)
	}

	assertErrorResponse(t, response, testProductNameAlreadyCode, testProductNameAlreadyError)
}

func TestHandlerDeleteProduct(t *testing.T) {
	t.Parallel()

	service := newProductServiceMock()
	service.deleteFn = func(_ context.Context, id uuid.UUID) error {
		if id != testProductID() {
			t.Fatalf("id = %s, want %s", id, testProductID())
		}

		return nil
	}

	app := newTestApp(service)

	response, err := app.Test(httptest.NewRequest(http.MethodDelete, productPath(testProductID()), nil))
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusNoContent {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusNoContent)
	}
}

func TestHandlerDeleteProductInvalidID(t *testing.T) {
	t.Parallel()

	app := newTestApp(newProductServiceMock())

	response, err := app.Test(httptest.NewRequest(http.MethodDelete, productInvalidIDPath, nil))
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusBadRequest {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusBadRequest)
	}

	assertErrorResponse(t, response, "invalid_product_id", "invalid product id")
}

func TestHandlerDeleteProductNotFound(t *testing.T) {
	t.Parallel()

	service := newProductServiceMock()
	service.deleteFn = func(_ context.Context, _ uuid.UUID) error {
		return productservice.ErrProductNotFound
	}

	app := newTestApp(service)

	response, err := app.Test(httptest.NewRequest(http.MethodDelete, productPath(testProductID()), nil))
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusNotFound {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusNotFound)
	}

	assertErrorResponse(t, response, "product_not_found", "product not found")
}

func TestHandlerListProducts(t *testing.T) {
	t.Parallel()

	now := testNow()
	service := newProductServiceMock()
	service.listFn = func(
		_ context.Context,
		pagination domain.Pagination,
	) ([]domain.Product, domain.Pagination, error) {
		if pagination.Limit != testProductsLimit || pagination.Offset != testProductsOffset {
			t.Fatalf(
				"pagination = %#v, want limit=%d offset=%d",
				pagination,
				testProductsLimit,
				testProductsOffset,
			)
		}

		products := []domain.Product{
			{
				ID:          testProductID(),
				Name:        testProductName,
				Description: testProductDescription,
				Price:       testProductPriceDecimal(),
				CreatedAt:   now,
				UpdatedAt:   now,
			},
		}

		return products, pagination, nil
	}

	app := newTestApp(service)

	response, err := app.Test(httptest.NewRequest(http.MethodGet, productsPaginationPath, nil))
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusOK {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusOK)
	}

	var got handler.ProductListResponse

	err = json.NewDecoder(response.Body).Decode(&got)
	if err != nil {
		t.Fatalf(decodeErrorFormat, err)
	}

	if got.Limit != testProductsLimit || got.Offset != testProductsOffset || len(got.Items) != 1 {
		t.Fatalf("response = %#v, want one paginated item", got)
	}
}

func TestHandlerListProductsInvalidLimit(t *testing.T) {
	t.Parallel()

	app := newTestApp(newProductServiceMock())

	response, err := app.Test(httptest.NewRequest(http.MethodGet, productInvalidLimitPath, nil))
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusBadRequest {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusBadRequest)
	}

	assertErrorResponse(t, response, "invalid_limit", "invalid limit")
}

func TestHandlerListProductsServiceError(t *testing.T) {
	t.Parallel()

	service := newProductServiceMock()
	service.listFn = func(
		_ context.Context,
		_ domain.Pagination,
	) ([]domain.Product, domain.Pagination, error) {
		return []domain.Product{}, domain.Pagination{}, errDatabase
	}

	app := newTestApp(service)

	response, err := app.Test(httptest.NewRequest(http.MethodGet, productsPath, nil))
	if err != nil {
		t.Fatalf(appTestErrorFormat, err)
	}
	defer closeResponseBody(t, response)

	if response.StatusCode != fiber.StatusInternalServerError {
		t.Fatalf(statusErrorFormat, response.StatusCode, fiber.StatusInternalServerError)
	}

	assertErrorResponse(t, response, internalErrorCode, internalErrorMessage)
}

func newProductServiceMock() productServiceMock {
	return productServiceMock{
		createFn: func(_ context.Context, _ domain.CreateProductParams) (domain.Product, error) {
			return emptyProduct(), nil
		},
		deleteFn: func(_ context.Context, _ uuid.UUID) error {
			return nil
		},
		listFn: func(
			_ context.Context,
			pagination domain.Pagination,
		) ([]domain.Product, domain.Pagination, error) {
			return []domain.Product{}, pagination, nil
		},
	}
}

func emptyProduct() domain.Product {
	var zeroTime time.Time

	return domain.Product{
		ID:          uuid.Nil,
		Name:        "",
		Description: "",
		Price:       decimal.Zero,
		CreatedAt:   zeroTime,
		UpdatedAt:   zeroTime,
	}
}

func productPath(id uuid.UUID) string {
	return productsPath + "/" + id.String()
}

func newTestApp(service handler.ProductService) *fiber.App {
	app := fiber.New()
	handler.New(service).RegisterRoutes(app)

	return app
}

func closeResponseBody(t *testing.T, response *http.Response) {
	t.Helper()

	err := response.Body.Close()
	if err != nil {
		t.Errorf("response.Body.Close() error = %v", err)
	}
}

func assertErrorResponse(t *testing.T, response *http.Response, code string, message string) {
	t.Helper()

	var got handler.ErrorResponse

	err := json.NewDecoder(response.Body).Decode(&got)
	if err != nil {
		t.Fatalf(decodeErrorFormat, err)
	}

	if got.Code != code || got.Message != message {
		t.Fatalf("error response = %#v, want code=%q message=%q", got, code, message)
	}
}

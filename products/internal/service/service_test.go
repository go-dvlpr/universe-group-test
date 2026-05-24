package service_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/godvlpr/universe-group-test/products/internal/events"
	"github.com/godvlpr/universe-group-test/products/internal/logging"
	productservice "github.com/godvlpr/universe-group-test/products/internal/service"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const (
	createProductErrorFormat = "CreateProduct() error = %v, want %v"
	deleteProductErrorFormat = "DeleteProduct() error = %v, want %v"
	errGenerateIDMessage     = "generate product id"
	errPublishMessage        = "publish failed"
	errRepositoryMessage     = "repository error"
	invalidPaginationLimit   = int32(1000)
	invalidPaginationOffset  = int32(-1)
	listProductErrorFormat   = "ListProducts() error = %v, want wrapped repository error"
	maxListLimit             = int32(100)
	nameErrorFormat          = "name = %q, want %s"
	operationCreateName      = "create"
	operationDeleteName      = "delete"
	testProductDescription   = "A4 notebook"
	testProductName          = "Notebook"
	testProductNameBody      = " Notebook "
	testProductPriceValue    = "4.9900"
	testTraceID              = "trace-123"
	trimmedProductBody       = " A4 notebook "
)

var (
	errGenerateID = errors.New(errGenerateIDMessage)
	errPublish    = errors.New(errPublishMessage)
	errRepository = errors.New(errRepositoryMessage)
)

func testProductID() uuid.UUID {
	return uuid.MustParse("018f8e64-7d00-7cc2-8f79-3250f8a8f001")
}

func testNow() time.Time {
	return time.Date(2026, time.May, 21, 12, 0, 0, 0, time.UTC)
}

func testProductPrice() decimal.Decimal {
	return decimal.RequireFromString(testProductPriceValue)
}

func testProduct() domain.Product {
	now := testNow()

	return domain.Product{
		ID:          testProductID(),
		Name:        testProductName,
		Description: testProductDescription,
		Price:       testProductPrice(),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

type repositoryMock struct {
	createFn     func(ctx context.Context, params domain.CreateProductRecord) (domain.Product, error)
	deleteFn     func(ctx context.Context, id uuid.UUID) (bool, error)
	listFn       func(ctx context.Context, pagination domain.Pagination) ([]domain.Product, error)
	nameExistsFn func(ctx context.Context, name string) (bool, error)
}

type idGeneratorMock struct {
	newFn func() (uuid.UUID, error)
}

type productEventPublisherMock struct {
	publishProductCreatedFn func(ctx context.Context, event events.ProductCreated) error
	publishProductDeletedFn func(ctx context.Context, event events.ProductDeleted) error
}

type productMetricsMock struct {
	operations []productOperationMetric
}

type productOperationMetric struct {
	operation string
	success   bool
}

func (m repositoryMock) Create(
	ctx context.Context,
	params domain.CreateProductRecord,
) (domain.Product, error) {
	return m.createFn(ctx, params)
}

func (m repositoryMock) Delete(ctx context.Context, id uuid.UUID) (bool, error) {
	return m.deleteFn(ctx, id)
}

func (m repositoryMock) List(
	ctx context.Context,
	pagination domain.Pagination,
) ([]domain.Product, error) {
	return m.listFn(ctx, pagination)
}

func (m repositoryMock) NameExists(ctx context.Context, name string) (bool, error) {
	return m.nameExistsFn(ctx, name)
}

func (m idGeneratorMock) New() (uuid.UUID, error) {
	return m.newFn()
}

func (m productEventPublisherMock) PublishProductCreated(
	ctx context.Context,
	event events.ProductCreated,
) error {
	return m.publishProductCreatedFn(ctx, event)
}

func (m productEventPublisherMock) PublishProductDeleted(
	ctx context.Context,
	event events.ProductDeleted,
) error {
	return m.publishProductDeletedFn(ctx, event)
}

func (m *productMetricsMock) ObserveProductOperation(operation string, success bool) {
	m.operations = append(m.operations, productOperationMetric{
		operation: operation,
		success:   success,
	})
}

func TestServiceCreateProduct(t *testing.T) {
	t.Parallel()

	want := testProduct()

	repository := newRepositoryMock()
	repository.nameExistsFn = func(_ context.Context, name string) (bool, error) {
		if name != testProductName {
			t.Fatalf(nameErrorFormat, name, testProductName)
		}

		return false, nil
	}
	repository.createFn = func(_ context.Context, params domain.CreateProductRecord) (domain.Product, error) {
		if params.ID != testProductID() {
			t.Fatalf("ID = %s, want %s", params.ID, testProductID())
		}

		if params.Name != testProductName {
			t.Fatalf("Name = %q, want %s", params.Name, testProductName)
		}

		if params.Description != testProductDescription {
			t.Fatalf("Description = %q, want %s", params.Description, testProductDescription)
		}

		return want, nil
	}

	publisher := newProductEventPublisherMock()
	publisher.publishProductCreatedFn = func(_ context.Context, event events.ProductCreated) error {
		assertProductCreatedEvent(t, event)

		return nil
	}

	metrics := new(productMetricsMock)
	service := newServiceWithDependencies(repository, newIDGeneratorMock(), publisher, metrics)

	ctx := logging.ContextWithTraceID(context.Background(), testTraceID)

	got, err := service.CreateProduct(ctx, domain.CreateProductParams{
		Name:        testProductNameBody,
		Description: trimmedProductBody,
		Price:       testProductPrice(),
	})
	if err != nil {
		t.Fatalf("CreateProduct() error = %v", err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CreateProduct() = %#v, want %#v", got, want)
	}

	assertOperationMetric(t, metrics, operationCreateName, true)
}

func TestServiceCreateProductValidation(t *testing.T) {
	t.Parallel()

	service := newService(newRepositoryMock(), newIDGeneratorMock())

	for _, testCase := range createProductValidationCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, err := service.CreateProduct(context.Background(), testCase.params)
			if !errors.Is(err, testCase.want) {
				t.Fatalf(createProductErrorFormat, err, testCase.want)
			}
		})
	}
}

type createProductValidationCase struct {
	name   string
	params domain.CreateProductParams
	want   error
}

func createProductValidationCases() []createProductValidationCase {
	cases := invalidProductNameCases()
	cases = append(cases, invalidProductDescriptionCases()...)
	cases = append(cases, invalidProductPriceCases()...)

	return cases
}

func invalidProductNameCases() []createProductValidationCase {
	return []createProductValidationCase{
		{
			name: "empty name",
			params: domain.CreateProductParams{
				Name:        " ",
				Description: testProductDescription,
				Price:       testProductPrice(),
			},
			want: productservice.ErrInvalidProductName,
		},
		{
			name: "short name",
			params: domain.CreateProductParams{
				Name:        "A",
				Description: testProductDescription,
				Price:       testProductPrice(),
			},
			want: productservice.ErrInvalidProductName,
		},
		{
			name: "long name",
			params: domain.CreateProductParams{
				Name:        strings.Repeat("a", 121),
				Description: testProductDescription,
				Price:       testProductPrice(),
			},
			want: productservice.ErrInvalidProductName,
		},
		{
			name: "control character in name",
			params: domain.CreateProductParams{
				Name:        "Note\u0000book",
				Description: testProductDescription,
				Price:       testProductPrice(),
			},
			want: productservice.ErrInvalidProductName,
		},
	}
}

func invalidProductDescriptionCases() []createProductValidationCase {
	return []createProductValidationCase{
		{
			name: "short description",
			params: domain.CreateProductParams{
				Name:        testProductName,
				Description: "short",
				Price:       testProductPrice(),
			},
			want: productservice.ErrInvalidProductDescription,
		},
		{
			name: "long description",
			params: domain.CreateProductParams{
				Name:        testProductName,
				Description: strings.Repeat("a", 2001),
				Price:       testProductPrice(),
			},
			want: productservice.ErrInvalidProductDescription,
		},
		{
			name: "control character in description",
			params: domain.CreateProductParams{
				Name:        testProductName,
				Description: "Invalid\u0000description",
				Price:       testProductPrice(),
			},
			want: productservice.ErrInvalidProductDescription,
		},
	}
}

func invalidProductPriceCases() []createProductValidationCase {
	return []createProductValidationCase{
		{
			name: "zero price",
			params: domain.CreateProductParams{
				Name:        testProductName,
				Description: testProductDescription,
				Price:       decimal.Zero,
			},
			want: productservice.ErrInvalidProductPrice,
		},
		{
			name: "price above maximum",
			params: domain.CreateProductParams{
				Name:        testProductName,
				Description: testProductDescription,
				Price:       decimal.RequireFromString("1000000000.0000"),
			},
			want: productservice.ErrInvalidProductPrice,
		},
		{
			name: "too precise price",
			params: domain.CreateProductParams{
				Name:        testProductName,
				Description: testProductDescription,
				Price:       decimal.RequireFromString("1.12345"),
			},
			want: productservice.ErrInvalidProductPrice,
		},
	}
}

func TestServiceCreateProductNameAlreadyExists(t *testing.T) {
	t.Parallel()

	repository := newRepositoryMock()
	repository.nameExistsFn = func(_ context.Context, name string) (bool, error) {
		if name != testProductName {
			t.Fatalf(nameErrorFormat, name, testProductName)
		}

		return true, nil
	}

	service := newService(repository, newIDGeneratorMock())

	_, err := service.CreateProduct(context.Background(), domain.CreateProductParams{
		Name:        testProductNameBody,
		Description: testProductDescription,
		Price:       testProductPrice(),
	})
	if !errors.Is(err, productservice.ErrProductNameAlreadyExists) {
		t.Fatalf(createProductErrorFormat, err, productservice.ErrProductNameAlreadyExists)
	}
}

func TestServiceCreateProductReturnsPublishError(t *testing.T) {
	t.Parallel()

	repository := newRepositoryMock()
	repository.createFn = func(_ context.Context, _ domain.CreateProductRecord) (domain.Product, error) {
		return testProduct(), nil
	}
	publisher := newProductEventPublisherMock()
	publisher.publishProductCreatedFn = func(_ context.Context, _ events.ProductCreated) error {
		return errPublish
	}
	metrics := new(productMetricsMock)
	service := newServiceWithDependencies(repository, newIDGeneratorMock(), publisher, metrics)

	_, err := service.CreateProduct(context.Background(), domain.CreateProductParams{
		Name:        testProductName,
		Description: testProductDescription,
		Price:       testProductPrice(),
	})
	if !errors.Is(err, errPublish) {
		t.Fatalf(createProductErrorFormat, err, errPublish)
	}

	assertOperationMetric(t, metrics, operationCreateName, false)
}

func TestServiceCreateProductRepositoryFailures(t *testing.T) {
	t.Parallel()

	for _, testCase := range createProductRepositoryFailureCases() {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			service := newService(testCase.repository, testCase.idGenerator)

			_, err := service.CreateProduct(context.Background(), domain.CreateProductParams{
				Name:        testProductName,
				Description: testProductDescription,
				Price:       testProductPrice(),
			})
			if !errors.Is(err, testCase.want) {
				t.Fatalf(createProductErrorFormat, err, testCase.want)
			}
		})
	}
}

type createProductFailureCase struct {
	name        string
	repository  repositoryMock
	idGenerator idGeneratorMock
	want        error
}

func createProductRepositoryFailureCases() []createProductFailureCase {
	return []createProductFailureCase{
		{
			name:        "name exists failure",
			repository:  repositoryNameExistsFailureMock(),
			idGenerator: newIDGeneratorMock(),
			want:        errRepository,
		},
		{
			name:       "id generator failure",
			repository: newRepositoryMock(),
			idGenerator: idGeneratorMock{
				newFn: func() (uuid.UUID, error) {
					return uuid.Nil, errGenerateID
				},
			},
			want: errGenerateID,
		},
		{
			name:        "create failure",
			repository:  repositoryCreateFailureMock(),
			idGenerator: newIDGeneratorMock(),
			want:        errRepository,
		},
	}
}

func TestServiceDeleteProduct(t *testing.T) {
	t.Parallel()

	repository := newRepositoryMock()
	repository.deleteFn = func(_ context.Context, id uuid.UUID) (bool, error) {
		if id != testProductID() {
			t.Fatalf("id = %s, want %s", id, testProductID())
		}

		return true, nil
	}

	publisher := newProductEventPublisherMock()
	publisher.publishProductDeletedFn = func(_ context.Context, event events.ProductDeleted) error {
		assertProductDeletedEvent(t, event)

		return nil
	}

	metrics := new(productMetricsMock)
	service := newServiceWithDependencies(repository, newIDGeneratorMock(), publisher, metrics)

	ctx := logging.ContextWithTraceID(context.Background(), testTraceID)

	err := service.DeleteProduct(ctx, testProductID())
	if err != nil {
		t.Fatalf("DeleteProduct() error = %v", err)
	}

	assertOperationMetric(t, metrics, operationDeleteName, true)
}

func TestServiceDeleteProductValidation(t *testing.T) {
	t.Parallel()

	service := newService(newRepositoryMock(), newIDGeneratorMock())

	err := service.DeleteProduct(context.Background(), uuid.Nil)
	if !errors.Is(err, productservice.ErrInvalidProductID) {
		t.Fatalf(deleteProductErrorFormat, err, productservice.ErrInvalidProductID)
	}
}

func TestServiceDeleteProductNotFound(t *testing.T) {
	t.Parallel()

	repository := newRepositoryMock()
	repository.deleteFn = func(_ context.Context, _ uuid.UUID) (bool, error) {
		return false, nil
	}

	service := newService(repository, newIDGeneratorMock())

	err := service.DeleteProduct(context.Background(), testProductID())
	if !errors.Is(err, productservice.ErrProductNotFound) {
		t.Fatalf(deleteProductErrorFormat, err, productservice.ErrProductNotFound)
	}
}

func TestServiceDeleteProductRepositoryFailure(t *testing.T) {
	t.Parallel()

	repository := newRepositoryMock()
	repository.deleteFn = func(_ context.Context, _ uuid.UUID) (bool, error) {
		return false, errRepository
	}

	service := newService(repository, newIDGeneratorMock())

	err := service.DeleteProduct(context.Background(), testProductID())
	if !errors.Is(err, errRepository) {
		t.Fatalf(deleteProductErrorFormat, err, errRepository)
	}
}

func TestServiceDeleteProductReturnsPublishError(t *testing.T) {
	t.Parallel()

	repository := newRepositoryMock()
	repository.deleteFn = func(_ context.Context, _ uuid.UUID) (bool, error) {
		return true, nil
	}
	publisher := newProductEventPublisherMock()
	publisher.publishProductDeletedFn = func(_ context.Context, _ events.ProductDeleted) error {
		return errPublish
	}
	metrics := new(productMetricsMock)
	service := newServiceWithDependencies(repository, newIDGeneratorMock(), publisher, metrics)

	err := service.DeleteProduct(context.Background(), testProductID())
	if !errors.Is(err, errPublish) {
		t.Fatalf(deleteProductErrorFormat, err, errPublish)
	}

	assertOperationMetric(t, metrics, operationDeleteName, false)
}

func TestServiceListProductsNormalizesPagination(t *testing.T) {
	t.Parallel()

	now := testNow()
	wantProducts := []domain.Product{
		{
			ID:          testProductID(),
			Name:        testProductName,
			Description: "",
			Price:       testProductPrice(),
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}

	repository := newRepositoryMock()
	repository.listFn = func(_ context.Context, pagination domain.Pagination) ([]domain.Product, error) {
		if pagination.Limit != maxListLimit {
			t.Fatalf("Limit = %d, want %d", pagination.Limit, maxListLimit)
		}

		if pagination.Offset != 0 {
			t.Fatalf("Offset = %d, want 0", pagination.Offset)
		}

		return wantProducts, nil
	}

	service := newService(repository, newIDGeneratorMock())

	gotProducts, gotPagination, err := service.ListProducts(context.Background(), domain.Pagination{
		Limit:  invalidPaginationLimit,
		Offset: invalidPaginationOffset,
	})
	if err != nil {
		t.Fatalf("ListProducts() error = %v", err)
	}

	if !reflect.DeepEqual(gotProducts, wantProducts) {
		t.Fatalf("products = %#v, want %#v", gotProducts, wantProducts)
	}

	if gotPagination != (domain.Pagination{Limit: maxListLimit, Offset: 0}) {
		t.Fatalf("pagination = %#v, want normalized pagination", gotPagination)
	}
}

func TestServiceListProductsRepositoryFailure(t *testing.T) {
	t.Parallel()

	repository := newRepositoryMock()
	repository.listFn = func(_ context.Context, _ domain.Pagination) ([]domain.Product, error) {
		return nil, errRepository
	}

	service := newService(repository, newIDGeneratorMock())

	_, _, err := service.ListProducts(context.Background(), domain.Pagination{
		Limit:  0,
		Offset: 0,
	})
	if !errors.Is(err, errRepository) {
		t.Fatalf(listProductErrorFormat, err)
	}
}

func repositoryNameExistsFailureMock() repositoryMock {
	return repositoryMock{
		createFn: func(_ context.Context, _ domain.CreateProductRecord) (domain.Product, error) {
			return emptyProduct(), nil
		},
		deleteFn: func(_ context.Context, _ uuid.UUID) (bool, error) {
			return false, nil
		},
		listFn: func(_ context.Context, _ domain.Pagination) ([]domain.Product, error) {
			return []domain.Product{}, nil
		},
		nameExistsFn: func(_ context.Context, _ string) (bool, error) {
			return false, errRepository
		},
	}
}

func repositoryCreateFailureMock() repositoryMock {
	return repositoryMock{
		createFn: func(_ context.Context, _ domain.CreateProductRecord) (domain.Product, error) {
			return domain.Product{}, errRepository
		},
		deleteFn: func(_ context.Context, _ uuid.UUID) (bool, error) {
			return false, nil
		},
		listFn: func(_ context.Context, _ domain.Pagination) ([]domain.Product, error) {
			return []domain.Product{}, nil
		},
		nameExistsFn: func(_ context.Context, _ string) (bool, error) {
			return false, nil
		},
	}
}

func newRepositoryMock() repositoryMock {
	return repositoryMock{
		createFn: func(_ context.Context, _ domain.CreateProductRecord) (domain.Product, error) {
			return emptyProduct(), nil
		},
		deleteFn: func(_ context.Context, _ uuid.UUID) (bool, error) {
			return false, nil
		},
		listFn: func(_ context.Context, _ domain.Pagination) ([]domain.Product, error) {
			return []domain.Product{}, nil
		},
		nameExistsFn: func(_ context.Context, _ string) (bool, error) {
			return false, nil
		},
	}
}

func newIDGeneratorMock() idGeneratorMock {
	return idGeneratorMock{
		newFn: func() (uuid.UUID, error) {
			return testProductID(), nil
		},
	}
}

func newProductEventPublisherMock() productEventPublisherMock {
	return productEventPublisherMock{
		publishProductCreatedFn: func(_ context.Context, _ events.ProductCreated) error {
			return nil
		},
		publishProductDeletedFn: func(_ context.Context, _ events.ProductDeleted) error {
			return nil
		},
	}
}

func newService(repository repositoryMock, idGenerator idGeneratorMock) *productservice.Service {
	return newServiceWithDependencies(repository, idGenerator, nil, nil)
}

func newServiceWithDependencies(
	repository repositoryMock,
	idGenerator idGeneratorMock,
	publisher productservice.ProductEventPublisher,
	metrics productservice.ProductMetrics,
) *productservice.Service {
	return productservice.New(repository, idGenerator, publisher, metrics)
}

func assertOperationMetric(
	t *testing.T,
	metrics *productMetricsMock,
	operation string,
	success bool,
) {
	t.Helper()

	if len(metrics.operations) != 1 {
		t.Fatalf("operation metrics = %#v, want one metric", metrics.operations)
	}

	got := metrics.operations[0]

	want := productOperationMetric{
		operation: operation,
		success:   success,
	}
	if got != want {
		t.Fatalf("operation metric = %#v, want %#v", got, want)
	}
}

func assertProductCreatedEvent(t *testing.T, event events.ProductCreated) {
	t.Helper()

	if event.Type != events.ProductCreatedType {
		t.Fatalf("created event type = %q, want %q", event.Type, events.ProductCreatedType)
	}

	if event.TraceID != testTraceID {
		t.Fatalf("created event trace ID = %q, want %q", event.TraceID, testTraceID)
	}

	if event.ProductID != testProductID().String() {
		t.Fatalf("created event product ID = %q, want %q", event.ProductID, testProductID())
	}

	if event.Price != testProductPriceValue {
		t.Fatalf("created event price = %q, want %q", event.Price, testProductPriceValue)
	}
}

func assertProductDeletedEvent(t *testing.T, event events.ProductDeleted) {
	t.Helper()

	if event.Type != events.ProductDeletedType {
		t.Fatalf("deleted event type = %q, want %q", event.Type, events.ProductDeletedType)
	}

	if event.TraceID != testTraceID {
		t.Fatalf("deleted event trace ID = %q, want %q", event.TraceID, testTraceID)
	}

	if event.ProductID != testProductID().String() {
		t.Fatalf("deleted event product ID = %q, want %q", event.ProductID, testProductID())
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

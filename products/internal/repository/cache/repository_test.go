package cache_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/godvlpr/universe-group-test/products/internal/repository/cache"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/shopspring/decimal"
)

const (
	idErrorFormat         = "ID = %s, want %s"
	listErrorFormat       = "List() error = %v"
	listResultErrorFormat = "List() = %#v, want %#v"
	paginationErrorFormat = "pagination = %#v, want %#v"
	testLimit             = int32(10)
	testOffset            = int32(20)
)

var (
	errCache      = errors.New("cache error")
	errRepository = errors.New("repository error")
)

func testProductID() uuid.UUID {
	return uuid.MustParse("018f8e64-7d00-7cc2-8f79-3250f8a8f001")
}

func testProduct() domain.Product {
	now := time.Date(2026, time.May, 22, 12, 0, 0, 0, time.UTC)

	return domain.Product{
		ID:          testProductID(),
		Name:        "Notebook",
		Description: "A4",
		Price:       decimal.RequireFromString("4.9900"),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func testPagination() domain.Pagination {
	return domain.Pagination{
		Limit:  testLimit,
		Offset: testOffset,
	}
}

func TestRepositoryListReturnsCachedProducts(t *testing.T) {
	t.Parallel()

	products := []domain.Product{testProduct()}
	repository := newProductRepositoryMock()
	productCache := newProductListCacheMock()
	productCache.getFn = func(_ context.Context, pagination domain.Pagination) ([]domain.Product, bool, error) {
		if pagination != testPagination() {
			t.Fatalf(paginationErrorFormat, pagination, testPagination())
		}

		return products, true, nil
	}
	repository.listFn = func(_ context.Context, _ domain.Pagination) ([]domain.Product, error) {
		t.Fatal("repository.List() was called on cache hit")

		return nil, nil
	}

	cachedRepository := cache.NewRepository(repository, productCache, zerolog.Nop())

	got, err := cachedRepository.List(context.Background(), testPagination())
	if err != nil {
		t.Fatalf(listErrorFormat, err)
	}

	if !reflect.DeepEqual(got, products) {
		t.Fatalf(listResultErrorFormat, got, products)
	}
}

func TestRepositoryListCachesRepositoryResult(t *testing.T) {
	t.Parallel()

	products := []domain.Product{testProduct()}
	repository := newProductRepositoryMock()
	productCache := newProductListCacheMock()
	productCache.getFn = func(_ context.Context, _ domain.Pagination) ([]domain.Product, bool, error) {
		return nil, false, nil
	}
	repository.listFn = func(_ context.Context, pagination domain.Pagination) ([]domain.Product, error) {
		if pagination != testPagination() {
			t.Fatalf(paginationErrorFormat, pagination, testPagination())
		}

		return products, nil
	}
	productCache.setFn = func(
		_ context.Context,
		pagination domain.Pagination,
		gotProducts []domain.Product,
	) error {
		if pagination != testPagination() {
			t.Fatalf("cached pagination = %#v, want %#v", pagination, testPagination())
		}

		if !reflect.DeepEqual(gotProducts, products) {
			t.Fatalf("cached products = %#v, want %#v", gotProducts, products)
		}

		return nil
	}

	cachedRepository := cache.NewRepository(repository, productCache, zerolog.Nop())

	got, err := cachedRepository.List(context.Background(), testPagination())
	if err != nil {
		t.Fatalf(listErrorFormat, err)
	}

	if !reflect.DeepEqual(got, products) {
		t.Fatalf(listResultErrorFormat, got, products)
	}
}

func TestRepositoryListFallsBackOnCacheError(t *testing.T) {
	t.Parallel()

	products := []domain.Product{testProduct()}
	repository := newProductRepositoryMock()
	productCache := newProductListCacheMock()
	productCache.getFn = func(_ context.Context, _ domain.Pagination) ([]domain.Product, bool, error) {
		return nil, false, errCache
	}
	repository.listFn = func(_ context.Context, _ domain.Pagination) ([]domain.Product, error) {
		return products, nil
	}

	cachedRepository := cache.NewRepository(repository, productCache, zerolog.Nop())

	got, err := cachedRepository.List(context.Background(), testPagination())
	if err != nil {
		t.Fatalf(listErrorFormat, err)
	}

	if !reflect.DeepEqual(got, products) {
		t.Fatalf(listResultErrorFormat, got, products)
	}
}

func TestRepositoryCreateInvalidatesProductLists(t *testing.T) {
	t.Parallel()

	product := testProduct()
	repository := newProductRepositoryMock()
	productCache := newProductListCacheMock()
	repository.createFn = func(_ context.Context, params domain.CreateProductRecord) (domain.Product, error) {
		if params.ID != product.ID {
			t.Fatalf(idErrorFormat, params.ID, product.ID)
		}

		return product, nil
	}
	productCache.invalidateFn = func(_ context.Context) error {
		productCache.invalidateCalls++

		return nil
	}

	cachedRepository := cache.NewRepository(repository, productCache, zerolog.Nop())

	got, err := cachedRepository.Create(context.Background(), domain.CreateProductRecord{
		ID:          product.ID,
		Name:        product.Name,
		Description: product.Description,
		Price:       product.Price,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if got != product {
		t.Fatalf("Create() = %#v, want %#v", got, product)
	}

	if productCache.invalidateCalls != 1 {
		t.Fatalf("invalidate calls = %d, want 1", productCache.invalidateCalls)
	}
}

func TestRepositoryDeleteInvalidatesOnlyOnDeleted(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name            string
		deleted         bool
		wantInvalidates int
	}{
		{name: "deleted", deleted: true, wantInvalidates: 1},
		{name: "not deleted", deleted: false, wantInvalidates: 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			repository := newProductRepositoryMock()
			productCache := newProductListCacheMock()
			repository.deleteFn = func(_ context.Context, id uuid.UUID) (bool, error) {
				if id != testProductID() {
					t.Fatalf(idErrorFormat, id, testProductID())
				}

				return testCase.deleted, nil
			}
			productCache.invalidateFn = func(_ context.Context) error {
				productCache.invalidateCalls++

				return nil
			}

			cachedRepository := cache.NewRepository(repository, productCache, zerolog.Nop())

			deleted, err := cachedRepository.Delete(context.Background(), testProductID())
			if err != nil {
				t.Fatalf("Delete() error = %v", err)
			}

			if deleted != testCase.deleted {
				t.Fatalf("deleted = %t, want %t", deleted, testCase.deleted)
			}

			if productCache.invalidateCalls != testCase.wantInvalidates {
				t.Fatalf(
					"invalidate calls = %d, want %d",
					productCache.invalidateCalls,
					testCase.wantInvalidates,
				)
			}
		})
	}
}

func TestRepositoryPropagatesRepositoryErrors(t *testing.T) {
	t.Parallel()

	repository := newProductRepositoryMock()
	productCache := newProductListCacheMock()
	repository.listFn = func(_ context.Context, _ domain.Pagination) ([]domain.Product, error) {
		return nil, errRepository
	}

	cachedRepository := cache.NewRepository(repository, productCache, zerolog.Nop())

	_, err := cachedRepository.List(context.Background(), testPagination())
	if !errors.Is(err, errRepository) {
		t.Fatalf("List() error = %v, want %v", err, errRepository)
	}
}

type productRepositoryMock struct {
	createFn     func(ctx context.Context, params domain.CreateProductRecord) (domain.Product, error)
	deleteFn     func(ctx context.Context, id uuid.UUID) (bool, error)
	listFn       func(ctx context.Context, pagination domain.Pagination) ([]domain.Product, error)
	nameExistsFn func(ctx context.Context, name string) (bool, error)
}

func newProductRepositoryMock() *productRepositoryMock {
	return &productRepositoryMock{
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

func (m *productRepositoryMock) Create(
	ctx context.Context,
	params domain.CreateProductRecord,
) (domain.Product, error) {
	return m.createFn(ctx, params)
}

func (m *productRepositoryMock) Delete(ctx context.Context, id uuid.UUID) (bool, error) {
	return m.deleteFn(ctx, id)
}

func (m *productRepositoryMock) List(
	ctx context.Context,
	pagination domain.Pagination,
) ([]domain.Product, error) {
	return m.listFn(ctx, pagination)
}

func (m *productRepositoryMock) NameExists(ctx context.Context, name string) (bool, error) {
	return m.nameExistsFn(ctx, name)
}

type productListCacheMock struct {
	getFn           func(ctx context.Context, pagination domain.Pagination) ([]domain.Product, bool, error)
	setFn           func(ctx context.Context, pagination domain.Pagination, products []domain.Product) error
	invalidateFn    func(ctx context.Context) error
	invalidateCalls int
}

func newProductListCacheMock() *productListCacheMock {
	return &productListCacheMock{
		getFn: func(_ context.Context, _ domain.Pagination) ([]domain.Product, bool, error) {
			return nil, false, nil
		},
		setFn: func(_ context.Context, _ domain.Pagination, _ []domain.Product) error {
			return nil
		},
		invalidateFn: func(_ context.Context) error {
			return nil
		},
		invalidateCalls: 0,
	}
}

func (m *productListCacheMock) GetProductList(
	ctx context.Context,
	pagination domain.Pagination,
) ([]domain.Product, bool, error) {
	return m.getFn(ctx, pagination)
}

func (m *productListCacheMock) SetProductList(
	ctx context.Context,
	pagination domain.Pagination,
	products []domain.Product,
) error {
	return m.setFn(ctx, pagination, products)
}

func (m *productListCacheMock) InvalidateProductLists(ctx context.Context) error {
	return m.invalidateFn(ctx)
}

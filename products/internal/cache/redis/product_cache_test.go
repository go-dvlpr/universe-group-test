package redis_test

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/godvlpr/universe-group-test/products/internal/cache/redis"
	"github.com/godvlpr/universe-group-test/products/internal/config"
	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const (
	getProductListErrorFormat = "GetProductList() error = %v"
	redisDB                   = 0
	setProductListErrorFormat = "SetProductList() error = %v"
	testOperationTimeout      = time.Second
	testProductTTL            = 5 * time.Minute
)

func TestProductCacheStoresAndReturnsProductLists(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newProductCache(t)

	products := []domain.Product{testProduct()}
	pagination := testPagination()

	err := cache.SetProductList(ctx, pagination, products)
	if err != nil {
		t.Fatalf(setProductListErrorFormat, err)
	}

	got, hit, err := cache.GetProductList(ctx, pagination)
	if err != nil {
		t.Fatalf(getProductListErrorFormat, err)
	}

	if !hit {
		t.Fatal("cache hit = false, want true")
	}

	if !equalProducts(got, products) {
		t.Fatalf("products = %#v, want %#v", got, products)
	}
}

func TestProductCacheInvalidationAdvancesListNamespace(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cache := newProductCache(t)

	products := []domain.Product{testProduct()}
	pagination := testPagination()

	err := cache.SetProductList(ctx, pagination, products)
	if err != nil {
		t.Fatalf(setProductListErrorFormat, err)
	}

	err = cache.InvalidateProductLists(ctx)
	if err != nil {
		t.Fatalf("InvalidateProductLists() error = %v", err)
	}

	got, hit, err := cache.GetProductList(ctx, pagination)
	if err != nil {
		t.Fatalf(getProductListErrorFormat, err)
	}

	if hit {
		t.Fatalf("cache hit = true, want false, products=%#v", got)
	}

	err = cache.SetProductList(ctx, pagination, products)
	if err != nil {
		t.Fatalf("SetProductList() after invalidation error = %v", err)
	}

	got, hit, err = cache.GetProductList(ctx, pagination)
	if err != nil {
		t.Fatalf("GetProductList() after invalidation error = %v", err)
	}

	if !hit {
		t.Fatal("cache hit after reset = false, want true")
	}

	if !equalProducts(got, products) {
		t.Fatalf("products after reset = %#v, want %#v", got, products)
	}
}

func equalProducts(got []domain.Product, want []domain.Product) bool {
	if len(got) != len(want) {
		return false
	}

	for index := range got {
		if got[index].ID != want[index].ID ||
			got[index].Name != want[index].Name ||
			got[index].Description != want[index].Description ||
			!got[index].Price.Equal(want[index].Price) ||
			!got[index].CreatedAt.Equal(want[index].CreatedAt) ||
			!got[index].UpdatedAt.Equal(want[index].UpdatedAt) {
			return false
		}
	}

	return true
}

func newProductCache(t *testing.T) *redis.ProductCache {
	t.Helper()

	server := miniredis.RunT(t)

	cache, err := redis.NewProductCache(context.Background(), config.RedisConfig{
		Addr:             server.Addr(),
		Password:         "",
		DB:               redisDB,
		ProductTTL:       testProductTTL,
		OperationTimeout: testOperationTimeout,
	})
	if err != nil {
		t.Fatalf("NewProductCache() error = %v", err)
	}

	t.Cleanup(func() {
		err = cache.Close()
		if err != nil {
			t.Fatalf("ProductCache.Close() error = %v", err)
		}
	})

	return cache
}

func testPagination() domain.Pagination {
	return domain.Pagination{
		Limit:  10,
		Offset: 20,
	}
}

func testProduct() domain.Product {
	now := time.Date(2026, time.May, 22, 12, 0, 0, 0, time.UTC)

	return domain.Product{
		ID:          uuid.MustParse("018f8e64-7d00-7cc2-8f79-3250f8a8f001"),
		Name:        "Notebook",
		Description: "A4 notebook",
		Price:       decimal.RequireFromString("4.9900"),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

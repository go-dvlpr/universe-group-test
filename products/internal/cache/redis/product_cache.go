// Package redis contains Redis cache adapters.
package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/config"
	"github.com/godvlpr/universe-group-test/products/internal/domain"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
)

const (
	closeRedisErrorFormat     = "close redis client: %w"
	initialProductListVersion = int64(1)
	pingRedisErrorFormat      = "ping redis: %w"
	productListKeyFormat      = "products:list:v:%d:limit:%d:offset:%d"
	productListVersionKey     = "products:list:version"
)

// ProductCache stores product read models in Redis.
type ProductCache struct {
	client           *goredis.Client
	ttl              time.Duration
	operationTimeout time.Duration
}

type cachedProduct struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Price       string    `json:"price"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// NewProductCache creates and verifies a Redis product cache.
func NewProductCache(
	ctx context.Context,
	redisConfig config.RedisConfig,
) (*ProductCache, error) {
	options := new(goredis.Options)
	options.Addr = redisConfig.Addr
	options.Password = redisConfig.Password
	options.DB = redisConfig.DB

	client := goredis.NewClient(options)

	pingCtx, cancel := context.WithTimeout(ctx, redisConfig.OperationTimeout)
	defer cancel()

	err := client.Ping(pingCtx).Err()
	if err != nil {
		closeErr := client.Close()
		if closeErr != nil {
			return nil, errors.Join(
				fmt.Errorf(pingRedisErrorFormat, err),
				fmt.Errorf(closeRedisErrorFormat, closeErr),
			)
		}

		return nil, fmt.Errorf(pingRedisErrorFormat, err)
	}

	return &ProductCache{
		client:           client,
		ttl:              redisConfig.ProductTTL,
		operationTimeout: redisConfig.OperationTimeout,
	}, nil
}

// Close closes the Redis client.
func (c *ProductCache) Close() error {
	err := c.client.Close()
	if err != nil {
		return fmt.Errorf(closeRedisErrorFormat, err)
	}

	return nil
}

// GetProductList returns a cached product list when present.
func (c *ProductCache) GetProductList(
	ctx context.Context,
	pagination domain.Pagination,
) ([]domain.Product, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, c.operationTimeout)
	defer cancel()

	version, err := c.productListVersion(ctx)
	if err != nil {
		return nil, false, err
	}

	payload, err := c.client.Get(ctx, productListKey(version, pagination)).Bytes()
	if errors.Is(err, goredis.Nil) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("get redis product list: %w", err)
	}

	products, err := decodeProducts(payload)
	if err != nil {
		return nil, false, err
	}

	return products, true, nil
}

// SetProductList stores a product list using the configured TTL.
func (c *ProductCache) SetProductList(
	ctx context.Context,
	pagination domain.Pagination,
	products []domain.Product,
) error {
	payload, err := encodeProducts(products)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, c.operationTimeout)
	defer cancel()

	version, err := c.productListVersion(ctx)
	if err != nil {
		return err
	}

	err = c.client.Set(ctx, productListKey(version, pagination), payload, c.ttl).Err()
	if err != nil {
		return fmt.Errorf("set redis product list: %w", err)
	}

	return nil
}

// InvalidateProductLists advances the list cache namespace.
func (c *ProductCache) InvalidateProductLists(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.operationTimeout)
	defer cancel()

	err := c.client.Incr(ctx, productListVersionKey).Err()
	if err != nil {
		return fmt.Errorf("increment redis product list version: %w", err)
	}

	return nil
}

func (c *ProductCache) productListVersion(ctx context.Context) (int64, error) {
	version, err := c.client.Get(ctx, productListVersionKey).Int64()
	if errors.Is(err, goredis.Nil) {
		return c.initProductListVersion(ctx)
	}

	if err != nil {
		return 0, fmt.Errorf("get redis product list version: %w", err)
	}

	return version, nil
}

func (c *ProductCache) initProductListVersion(ctx context.Context) (int64, error) {
	created, err := c.client.SetNX(
		ctx,
		productListVersionKey,
		initialProductListVersion,
		0,
	).Result()
	if err != nil {
		return 0, fmt.Errorf("initialize redis product list version: %w", err)
	}

	if created {
		return initialProductListVersion, nil
	}

	version, err := c.client.Get(ctx, productListVersionKey).Int64()
	if err != nil {
		return 0, fmt.Errorf("get initialized redis product list version: %w", err)
	}

	return version, nil
}

func productListKey(version int64, pagination domain.Pagination) string {
	return fmt.Sprintf(productListKeyFormat, version, pagination.Limit, pagination.Offset)
}

func encodeProducts(products []domain.Product) ([]byte, error) {
	cachedProducts := make([]cachedProduct, 0, len(products))

	for _, product := range products {
		cachedProducts = append(cachedProducts, cachedProduct{
			ID:          product.ID.String(),
			Name:        product.Name,
			Description: product.Description,
			Price:       product.Price.String(),
			CreatedAt:   product.CreatedAt,
			UpdatedAt:   product.UpdatedAt,
		})
	}

	payload, err := json.Marshal(cachedProducts)
	if err != nil {
		return nil, fmt.Errorf("marshal cached products: %w", err)
	}

	return payload, nil
}

func decodeProducts(payload []byte) ([]domain.Product, error) {
	var cachedProducts []cachedProduct

	err := json.Unmarshal(payload, &cachedProducts)
	if err != nil {
		return nil, fmt.Errorf("unmarshal cached products: %w", err)
	}

	products := make([]domain.Product, 0, len(cachedProducts))
	for _, cached := range cachedProducts {
		product, err := decodeProduct(cached)
		if err != nil {
			return nil, err
		}

		products = append(products, product)
	}

	return products, nil
}

func decodeProduct(cached cachedProduct) (domain.Product, error) {
	productID, err := uuid.Parse(cached.ID)
	if err != nil {
		return domain.Product{}, fmt.Errorf("parse cached product id: %w", err)
	}

	price, err := decimal.NewFromString(cached.Price)
	if err != nil {
		return domain.Product{}, fmt.Errorf("parse cached product price: %w", err)
	}

	return domain.Product{
		ID:          productID,
		Name:        cached.Name,
		Description: cached.Description,
		Price:       price,
		CreatedAt:   cached.CreatedAt,
		UpdatedAt:   cached.UpdatedAt,
	}, nil
}

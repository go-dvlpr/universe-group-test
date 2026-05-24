// Package config contains runtime configuration loading.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// ErrMissingEnvironmentVariable indicates that a required environment variable is empty.
var ErrMissingEnvironmentVariable = errors.New("missing environment variable")

// ErrInvalidEnvironmentVariable indicates that an environment variable has an invalid value.
var ErrInvalidEnvironmentVariable = errors.New("invalid environment variable")

const (
	databaseURLEnv             = "DATABASE_URL"
	envErrorFormat             = "%w: %s"
	httpAddrEnv                = "HTTP_ADDR"
	httpBodyLimitBytesEnv      = "HTTP_BODY_LIMIT_BYTES"
	httpConcurrencyLimitEnv    = "HTTP_CONCURRENCY_LIMIT"
	httpHeaderLimitBytesEnv    = "HTTP_HEADER_LIMIT_BYTES"
	httpRateLimitMaxEnv        = "HTTP_RATE_LIMIT_MAX"
	httpRateLimitWindowEnv     = "HTTP_RATE_LIMIT_WINDOW"
	metricsAddrEnv             = "METRICS_ADDR"
	natsHTTPRequestSubjectEnv  = "NATS_HTTP_REQUEST_SUBJECT"
	natsPublishRetriesEnv      = "NATS_PUBLISH_RETRIES"
	natsPublishTimeoutEnv      = "NATS_PUBLISH_TIMEOUT"
	natsStreamNameEnv          = "NATS_STREAM_NAME"
	natsURLEnv                 = "NATS_URL"
	parseIntBase               = 10
	parseIntBitSize            = 0
	positiveIntegerLowerBound  = 0
	positiveDurationLowerBound = 0
	redisAddrEnv               = "REDIS_ADDR"
	redisDBEnv                 = "REDIS_DB"
	redisOperationTimeoutEnv   = "REDIS_OPERATION_TIMEOUT"
	redisPasswordEnv           = "REDIS_PASSWORD"
	redisProductTTLEnv         = "REDIS_PRODUCT_TTL"
	zeroIntegerLowerBound      = 0
)

// Config contains runtime settings for the products service.
type Config struct {
	HTTP        HTTPConfig
	DatabaseURL string
	Metrics     MetricsConfig
	NATS        NATSConfig
	Redis       RedisConfig
}

// HTTPConfig contains HTTP server runtime and protection settings.
type HTTPConfig struct {
	Addr             string
	BodyLimitBytes   int
	HeaderLimitBytes int
	ConcurrencyLimit int
	RateLimitMax     int
	RateLimitWindow  time.Duration
}

// MetricsConfig contains Prometheus metrics server runtime settings.
type MetricsConfig struct {
	Addr string
}

// NATSConfig contains NATS JetStream runtime settings.
type NATSConfig struct {
	URL                string
	StreamName         string
	HTTPRequestSubject string
	PublishTimeout     time.Duration
	PublishRetries     int
}

// RedisConfig contains Redis cache runtime settings.
type RedisConfig struct {
	Addr             string
	Password         string
	DB               int
	ProductTTL       time.Duration
	OperationTimeout time.Duration
}

// Load reads runtime settings from environment variables.
func Load() (Config, error) {
	return LoadFromLookup(os.Getenv)
}

// LoadFromLookup reads runtime settings using the provided environment lookup.
func LoadFromLookup(lookup func(string) string) (Config, error) {
	httpConfig, err := loadHTTPConfig(lookup)
	if err != nil {
		return Config{}, err
	}

	databaseURL, err := getRequiredEnv(lookup, databaseURLEnv)
	if err != nil {
		return Config{}, err
	}

	metricsConfig, err := loadMetricsConfig(lookup)
	if err != nil {
		return Config{}, err
	}

	natsConfig, err := loadNATSConfig(lookup)
	if err != nil {
		return Config{}, err
	}

	redisConfig, err := loadRedisConfig(lookup)
	if err != nil {
		return Config{}, err
	}

	return Config{
		HTTP:        httpConfig,
		DatabaseURL: databaseURL,
		Metrics:     metricsConfig,
		NATS:        natsConfig,
		Redis:       redisConfig,
	}, nil
}

func loadHTTPConfig(lookup func(string) string) (HTTPConfig, error) {
	httpAddr, err := getRequiredEnv(lookup, httpAddrEnv)
	if err != nil {
		return HTTPConfig{}, err
	}

	bodyLimitBytes, err := getRequiredPositiveIntEnv(lookup, httpBodyLimitBytesEnv)
	if err != nil {
		return HTTPConfig{}, err
	}

	headerLimitBytes, err := getRequiredPositiveIntEnv(lookup, httpHeaderLimitBytesEnv)
	if err != nil {
		return HTTPConfig{}, err
	}

	concurrencyLimit, err := getRequiredPositiveIntEnv(lookup, httpConcurrencyLimitEnv)
	if err != nil {
		return HTTPConfig{}, err
	}

	rateLimitMax, err := getRequiredPositiveIntEnv(lookup, httpRateLimitMaxEnv)
	if err != nil {
		return HTTPConfig{}, err
	}

	rateLimitWindow, err := getRequiredDurationEnv(lookup, httpRateLimitWindowEnv)
	if err != nil {
		return HTTPConfig{}, err
	}

	return HTTPConfig{
		Addr:             httpAddr,
		BodyLimitBytes:   bodyLimitBytes,
		HeaderLimitBytes: headerLimitBytes,
		ConcurrencyLimit: concurrencyLimit,
		RateLimitMax:     rateLimitMax,
		RateLimitWindow:  rateLimitWindow,
	}, nil
}

func loadMetricsConfig(lookup func(string) string) (MetricsConfig, error) {
	addr, err := getRequiredEnv(lookup, metricsAddrEnv)
	if err != nil {
		return MetricsConfig{}, err
	}

	return MetricsConfig{Addr: addr}, nil
}

func loadRedisConfig(lookup func(string) string) (RedisConfig, error) {
	addr, err := getRequiredEnv(lookup, redisAddrEnv)
	if err != nil {
		return RedisConfig{}, err
	}

	redisDB, err := getRequiredNonNegativeIntEnv(lookup, redisDBEnv)
	if err != nil {
		return RedisConfig{}, err
	}

	productTTL, err := getRequiredDurationEnv(lookup, redisProductTTLEnv)
	if err != nil {
		return RedisConfig{}, err
	}

	operationTimeout, err := getRequiredDurationEnv(lookup, redisOperationTimeoutEnv)
	if err != nil {
		return RedisConfig{}, err
	}

	return RedisConfig{
		Addr:             addr,
		Password:         getOptionalEnv(lookup, redisPasswordEnv),
		DB:               redisDB,
		ProductTTL:       productTTL,
		OperationTimeout: operationTimeout,
	}, nil
}

func loadNATSConfig(lookup func(string) string) (NATSConfig, error) {
	natsURL, err := getRequiredEnv(lookup, natsURLEnv)
	if err != nil {
		return NATSConfig{}, err
	}

	streamName, err := getRequiredEnv(lookup, natsStreamNameEnv)
	if err != nil {
		return NATSConfig{}, err
	}

	httpRequestSubject, err := getRequiredEnv(lookup, natsHTTPRequestSubjectEnv)
	if err != nil {
		return NATSConfig{}, err
	}

	publishTimeout, err := getRequiredDurationEnv(lookup, natsPublishTimeoutEnv)
	if err != nil {
		return NATSConfig{}, err
	}

	publishRetries, err := getRequiredPositiveIntEnv(lookup, natsPublishRetriesEnv)
	if err != nil {
		return NATSConfig{}, err
	}

	return NATSConfig{
		URL:                natsURL,
		StreamName:         streamName,
		HTTPRequestSubject: httpRequestSubject,
		PublishTimeout:     publishTimeout,
		PublishRetries:     publishRetries,
	}, nil
}

func getRequiredEnv(lookup func(string) string, key string) (string, error) {
	value := strings.TrimSpace(lookup(key))
	if value == "" {
		return "", fmt.Errorf(envErrorFormat, ErrMissingEnvironmentVariable, key)
	}

	return value, nil
}

func getOptionalEnv(lookup func(string) string, key string) string {
	return strings.TrimSpace(lookup(key))
}

func getRequiredDurationEnv(lookup func(string) string, key string) (time.Duration, error) {
	value, err := getRequiredEnv(lookup, key)
	if err != nil {
		return 0, err
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf(envErrorFormat, ErrInvalidEnvironmentVariable, key)
	}

	if duration <= positiveDurationLowerBound {
		return 0, fmt.Errorf(envErrorFormat, ErrInvalidEnvironmentVariable, key)
	}

	return duration, nil
}

func getRequiredPositiveIntEnv(lookup func(string) string, key string) (int, error) {
	value, err := getRequiredEnv(lookup, key)
	if err != nil {
		return 0, err
	}

	parsed, err := strconv.ParseInt(value, parseIntBase, parseIntBitSize)
	if err != nil {
		return 0, fmt.Errorf(envErrorFormat, ErrInvalidEnvironmentVariable, key)
	}

	if parsed <= positiveIntegerLowerBound {
		return 0, fmt.Errorf(envErrorFormat, ErrInvalidEnvironmentVariable, key)
	}

	return int(parsed), nil
}

func getRequiredNonNegativeIntEnv(lookup func(string) string, key string) (int, error) {
	value, err := getRequiredEnv(lookup, key)
	if err != nil {
		return 0, err
	}

	parsed, err := strconv.ParseInt(value, parseIntBase, parseIntBitSize)
	if err != nil {
		return 0, fmt.Errorf(envErrorFormat, ErrInvalidEnvironmentVariable, key)
	}

	if parsed < zeroIntegerLowerBound {
		return 0, fmt.Errorf(envErrorFormat, ErrInvalidEnvironmentVariable, key)
	}

	return int(parsed), nil
}

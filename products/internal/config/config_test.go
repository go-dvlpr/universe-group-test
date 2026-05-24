package config_test

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/godvlpr/universe-group-test/products/internal/config"
)

const (
	databaseURLValue           = "postgres://user:pass@postgres:5432/app?sslmode=disable"
	databaseURLEnv             = "DATABASE_URL"
	loadErrorFormat            = "LoadFromLookup() error = %v, want %v"
	httpAddrEnv                = "HTTP_ADDR"
	httpAddrValue              = ":9000"
	httpBodyLimitBytes         = 1_048_576
	httpBodyLimitBytesEnv      = "HTTP_BODY_LIMIT_BYTES"
	httpConcurrencyLimit       = 1024
	httpConcurrencyLimitEnv    = "HTTP_CONCURRENCY_LIMIT"
	httpHeaderLimitBytes       = 8192
	httpHeaderLimitBytesEnv    = "HTTP_HEADER_LIMIT_BYTES"
	httpRateLimitMax           = 60
	httpRateLimitMaxEnv        = "HTTP_RATE_LIMIT_MAX"
	httpRateLimitWindow        = time.Minute
	httpRateLimitWindowEnv     = "HTTP_RATE_LIMIT_WINDOW"
	httpRateLimitWindowValue   = "1m"
	metricsAddrEnv             = "METRICS_ADDR"
	metricsAddrValue           = ":9090"
	natsHTTPRequestEnv         = "NATS_HTTP_REQUEST_SUBJECT"
	natsHTTPRequestSubject     = "products.http.requests"
	natsPublishRetriesEnv      = "NATS_PUBLISH_RETRIES"
	natsPublishRetries         = 3
	natsPublishRetriesValue    = "3"
	natsPublishTimeout         = 2 * time.Second
	natsPublishTimeoutEnv      = "NATS_PUBLISH_TIMEOUT"
	natsPublishTimeoutValue    = "2s"
	natsStreamNameEnv          = "NATS_STREAM_NAME"
	natsStreamName             = "PRODUCT_EVENTS"
	natsURLEnv                 = "NATS_URL"
	natsURLValue               = "nats://nats:4222"
	redisAddrEnv               = "REDIS_ADDR"
	redisAddrValue             = "redis:6379"
	redisDB                    = 0
	redisDBEnv                 = "REDIS_DB"
	redisDBValue               = "0"
	redisOperationTimeout      = 500 * time.Millisecond
	redisOperationTimeoutEnv   = "REDIS_OPERATION_TIMEOUT"
	redisOperationTimeoutValue = "500ms"
	redisPasswordEnv           = "REDIS_PASSWORD"
	redisPasswordValue         = ""
	redisProductTTL            = 5 * time.Minute
	redisProductTTLEnv         = "REDIS_PRODUCT_TTL"
	redisProductTTLValue       = "5m"
	zeroValue                  = "0"
	zeroDurationValue          = "0s"
)

func TestLoadFromLookupUsesEnvironment(t *testing.T) {
	t.Parallel()

	cfg, err := config.LoadFromLookup(testLookup(validEnvironment()))
	if err != nil {
		t.Fatalf("LoadFromLookup() error = %v", err)
	}

	assertHTTPConfig(t, cfg.HTTP)

	if cfg.DatabaseURL != databaseURLValue {
		t.Fatalf("DatabaseURL = %q, want environment value", cfg.DatabaseURL)
	}

	if cfg.Metrics.Addr != metricsAddrValue {
		t.Fatalf("Metrics.Addr = %q, want %q", cfg.Metrics.Addr, metricsAddrValue)
	}

	if cfg.NATS.URL != natsURLValue {
		t.Fatalf("NATS.URL = %q, want %q", cfg.NATS.URL, natsURLValue)
	}

	if cfg.NATS.StreamName != natsStreamName {
		t.Fatalf("NATS.StreamName = %q, want %q", cfg.NATS.StreamName, natsStreamName)
	}

	if cfg.NATS.HTTPRequestSubject != natsHTTPRequestSubject {
		t.Fatalf(
			"NATS.HTTPRequestSubject = %q, want %q",
			cfg.NATS.HTTPRequestSubject,
			natsHTTPRequestSubject,
		)
	}

	if cfg.NATS.PublishTimeout != natsPublishTimeout {
		t.Fatalf("NATS.PublishTimeout = %s, want %s", cfg.NATS.PublishTimeout, natsPublishTimeout)
	}

	if cfg.NATS.PublishRetries != natsPublishRetries {
		t.Fatalf("NATS.PublishRetries = %d, want %d", cfg.NATS.PublishRetries, natsPublishRetries)
	}

	assertRedisConfig(t, cfg.Redis)
}

func TestLoadFromLookupRequiresEnvironment(t *testing.T) {
	t.Parallel()

	_, err := config.LoadFromLookup(func(_ string) string {
		return ""
	})
	if !errors.Is(err, config.ErrMissingEnvironmentVariable) {
		t.Fatalf(loadErrorFormat, err, config.ErrMissingEnvironmentVariable)
	}
}

func TestLoadFromLookupRejectsInvalidEnvironment(t *testing.T) {
	t.Parallel()

	values := validEnvironment()
	values[natsPublishRetriesEnv] = "bad"

	_, err := config.LoadFromLookup(testLookup(values))
	if !errors.Is(err, config.ErrInvalidEnvironmentVariable) {
		t.Fatalf(loadErrorFormat, err, config.ErrInvalidEnvironmentVariable)
	}
}

func TestLoadFromLookupRejectsInvalidDurationsAndBounds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		key   string
		value string
	}{
		{
			name:  "invalid publish timeout",
			key:   natsPublishTimeoutEnv,
			value: "bad",
		},
		{
			name:  "zero publish timeout",
			key:   natsPublishTimeoutEnv,
			value: zeroDurationValue,
		},
		{
			name:  "zero publish retries",
			key:   natsPublishRetriesEnv,
			value: zeroValue,
		},
	}

	assertInvalidEnvironment(t, tests)
}

func TestLoadFromLookupRejectsInvalidHTTPSecurityEnvironment(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		key   string
		value string
	}{
		{
			name:  "zero http body limit",
			key:   httpBodyLimitBytesEnv,
			value: zeroValue,
		},
		{
			name:  "zero http header limit",
			key:   httpHeaderLimitBytesEnv,
			value: zeroValue,
		},
		{
			name:  "zero http concurrency limit",
			key:   httpConcurrencyLimitEnv,
			value: zeroValue,
		},
		{
			name:  "zero http rate limit max",
			key:   httpRateLimitMaxEnv,
			value: zeroValue,
		},
		{
			name:  "zero http rate limit window",
			key:   httpRateLimitWindowEnv,
			value: zeroDurationValue,
		},
	}

	assertInvalidEnvironment(t, tests)
}

func TestLoadFromLookupRejectsInvalidRedisEnvironment(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		key   string
		value string
	}{
		{
			name:  "negative redis db",
			key:   redisDBEnv,
			value: "-1",
		},
		{
			name:  "invalid redis product ttl",
			key:   redisProductTTLEnv,
			value: "bad",
		},
		{
			name:  "zero redis product ttl",
			key:   redisProductTTLEnv,
			value: zeroDurationValue,
		},
		{
			name:  "zero redis operation timeout",
			key:   redisOperationTimeoutEnv,
			value: zeroDurationValue,
		},
	}

	assertInvalidEnvironment(t, tests)
}

func assertInvalidEnvironment(
	t *testing.T,
	tests []struct {
		name  string
		key   string
		value string
	},
) {
	t.Helper()

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			values := validEnvironment()
			values[testCase.key] = testCase.value

			_, err := config.LoadFromLookup(testLookup(values))
			if !errors.Is(err, config.ErrInvalidEnvironmentVariable) {
				t.Fatalf(loadErrorFormat, err, config.ErrInvalidEnvironmentVariable)
			}
		})
	}
}

func validEnvironment() map[string]string {
	return map[string]string{
		databaseURLEnv:           databaseURLValue,
		httpAddrEnv:              httpAddrValue,
		httpBodyLimitBytesEnv:    strconv.Itoa(httpBodyLimitBytes),
		httpConcurrencyLimitEnv:  strconv.Itoa(httpConcurrencyLimit),
		httpHeaderLimitBytesEnv:  strconv.Itoa(httpHeaderLimitBytes),
		httpRateLimitMaxEnv:      strconv.Itoa(httpRateLimitMax),
		httpRateLimitWindowEnv:   httpRateLimitWindowValue,
		metricsAddrEnv:           metricsAddrValue,
		natsHTTPRequestEnv:       natsHTTPRequestSubject,
		natsPublishRetriesEnv:    natsPublishRetriesValue,
		natsPublishTimeoutEnv:    natsPublishTimeoutValue,
		natsStreamNameEnv:        natsStreamName,
		natsURLEnv:               natsURLValue,
		redisAddrEnv:             redisAddrValue,
		redisDBEnv:               redisDBValue,
		redisOperationTimeoutEnv: redisOperationTimeoutValue,
		redisPasswordEnv:         redisPasswordValue,
		redisProductTTLEnv:       redisProductTTLValue,
	}
}

func assertHTTPConfig(t *testing.T, cfg config.HTTPConfig) {
	t.Helper()

	if cfg.Addr != httpAddrValue {
		t.Fatalf("HTTP.Addr = %q, want %q", cfg.Addr, httpAddrValue)
	}

	if cfg.BodyLimitBytes != httpBodyLimitBytes {
		t.Fatalf("HTTP.BodyLimitBytes = %d, want %d", cfg.BodyLimitBytes, httpBodyLimitBytes)
	}

	if cfg.HeaderLimitBytes != httpHeaderLimitBytes {
		t.Fatalf(
			"HTTP.HeaderLimitBytes = %d, want %d",
			cfg.HeaderLimitBytes,
			httpHeaderLimitBytes,
		)
	}

	if cfg.ConcurrencyLimit != httpConcurrencyLimit {
		t.Fatalf(
			"HTTP.ConcurrencyLimit = %d, want %d",
			cfg.ConcurrencyLimit,
			httpConcurrencyLimit,
		)
	}

	if cfg.RateLimitMax != httpRateLimitMax {
		t.Fatalf("HTTP.RateLimitMax = %d, want %d", cfg.RateLimitMax, httpRateLimitMax)
	}

	if cfg.RateLimitWindow != httpRateLimitWindow {
		t.Fatalf(
			"HTTP.RateLimitWindow = %s, want %s",
			cfg.RateLimitWindow,
			httpRateLimitWindow,
		)
	}
}

func testLookup(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func assertRedisConfig(t *testing.T, cfg config.RedisConfig) {
	t.Helper()

	if cfg.Addr != redisAddrValue {
		t.Fatalf("Redis.Addr = %q, want %q", cfg.Addr, redisAddrValue)
	}

	if cfg.Password != redisPasswordValue {
		t.Fatalf("Redis.Password = %q, want %q", cfg.Password, redisPasswordValue)
	}

	if cfg.DB != redisDB {
		t.Fatalf("Redis.DB = %d, want %d", cfg.DB, redisDB)
	}

	if cfg.ProductTTL != redisProductTTL {
		t.Fatalf("Redis.ProductTTL = %s, want %s", cfg.ProductTTL, redisProductTTL)
	}

	if cfg.OperationTimeout != redisOperationTimeout {
		t.Fatalf(
			"Redis.OperationTimeout = %s, want %s",
			cfg.OperationTimeout,
			redisOperationTimeout,
		)
	}
}

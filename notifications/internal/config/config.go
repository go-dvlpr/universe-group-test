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
	clickHouseAddrEnv             = "CLICKHOUSE_ADDR"
	clickHouseDatabaseEnv         = "CLICKHOUSE_DATABASE"
	clickHouseDialTimeoutEnv      = "CLICKHOUSE_DIAL_TIMEOUT"
	clickHouseHTTPRequestTableEnv = "CLICKHOUSE_HTTP_REQUEST_TABLE"
	clickHousePasswordEnv         = "CLICKHOUSE_PASSWORD"
	clickHouseQueryTimeoutEnv     = "CLICKHOUSE_QUERY_TIMEOUT"
	clickHouseUsernameEnv         = "CLICKHOUSE_USERNAME"
	envErrorFormat                = "%w: %s"
	metricsAddrEnv                = "METRICS_ADDR"
	natsAckWaitEnv                = "NATS_ACK_WAIT"
	natsConsumerDurableEnv        = "NATS_CONSUMER_DURABLE"
	natsDLQStreamNameEnv          = "NATS_DLQ_STREAM_NAME"
	natsDLQSubjectEnv             = "NATS_DLQ_SUBJECT"
	natsFetchBatchSizeEnv         = "NATS_FETCH_BATCH_SIZE"
	natsFetchWaitEnv              = "NATS_FETCH_WAIT"
	natsHTTPRequestSubjectEnv     = "NATS_HTTP_REQUEST_SUBJECT"
	natsMaxDeliverEnv             = "NATS_MAX_DELIVER"
	natsStreamNameEnv             = "NATS_STREAM_NAME"
	natsURLEnv                    = "NATS_URL"
	parseIntBase                  = 10
	parseIntBitSize               = 0
	positiveLowerBound            = 0
)

// Config contains notifications service runtime settings.
type Config struct {
	ClickHouse ClickHouseConfig
	Metrics    MetricsConfig
	NATS       NATSConfig
}

// NATSConfig contains NATS JetStream runtime settings.
type NATSConfig struct {
	URL                string
	StreamName         string
	HTTPRequestSubject string
	ConsumerDurable    string
	DLQStreamName      string
	DLQSubject         string
	AckWait            time.Duration
	MaxDeliver         int
	FetchBatchSize     int
	FetchWait          time.Duration
}

// ClickHouseConfig contains ClickHouse runtime settings.
type ClickHouseConfig struct {
	Addresses        []string
	Database         string
	Username         string
	Password         string
	HTTPRequestTable string
	DialTimeout      time.Duration
	QueryTimeout     time.Duration
}

// MetricsConfig contains Prometheus metrics server runtime settings.
type MetricsConfig struct {
	Addr string
}

type natsStringConfig struct {
	url                string
	streamName         string
	httpRequestSubject string
	consumerDurable    string
	dlqStreamName      string
	dlqSubject         string
}

type natsRuntimeConfig struct {
	ackWait        time.Duration
	maxDeliver     int
	fetchBatchSize int
	fetchWait      time.Duration
}

// Load reads runtime settings from environment variables.
func Load() (Config, error) {
	return LoadFromLookup(os.Getenv)
}

// LoadFromLookup reads runtime settings using the provided environment lookup.
func LoadFromLookup(lookup func(string) string) (Config, error) {
	natsConfig, err := loadNATSConfig(lookup)
	if err != nil {
		return Config{}, err
	}

	clickHouseConfig, err := loadClickHouseConfig(lookup)
	if err != nil {
		return Config{}, err
	}

	metricsConfig, err := loadMetricsConfig(lookup)
	if err != nil {
		return Config{}, err
	}

	return Config{
		ClickHouse: clickHouseConfig,
		Metrics:    metricsConfig,
		NATS:       natsConfig,
	}, nil
}

func loadClickHouseConfig(lookup func(string) string) (ClickHouseConfig, error) {
	addresses, err := getRequiredListEnv(lookup, clickHouseAddrEnv)
	if err != nil {
		return ClickHouseConfig{}, err
	}

	database, err := getRequiredIdentifierEnv(lookup, clickHouseDatabaseEnv)
	if err != nil {
		return ClickHouseConfig{}, err
	}

	username, err := getRequiredEnv(lookup, clickHouseUsernameEnv)
	if err != nil {
		return ClickHouseConfig{}, err
	}

	password, err := getRequiredEnv(lookup, clickHousePasswordEnv)
	if err != nil {
		return ClickHouseConfig{}, err
	}

	httpRequestTable, err := getRequiredIdentifierEnv(lookup, clickHouseHTTPRequestTableEnv)
	if err != nil {
		return ClickHouseConfig{}, err
	}

	dialTimeout, err := getRequiredDurationEnv(lookup, clickHouseDialTimeoutEnv)
	if err != nil {
		return ClickHouseConfig{}, err
	}

	queryTimeout, err := getRequiredDurationEnv(lookup, clickHouseQueryTimeoutEnv)
	if err != nil {
		return ClickHouseConfig{}, err
	}

	return ClickHouseConfig{
		Addresses:        addresses,
		Database:         database,
		Username:         username,
		Password:         password,
		HTTPRequestTable: httpRequestTable,
		DialTimeout:      dialTimeout,
		QueryTimeout:     queryTimeout,
	}, nil
}

func loadMetricsConfig(lookup func(string) string) (MetricsConfig, error) {
	addr, err := getRequiredEnv(lookup, metricsAddrEnv)
	if err != nil {
		return MetricsConfig{}, err
	}

	return MetricsConfig{Addr: addr}, nil
}

func loadNATSConfig(lookup func(string) string) (NATSConfig, error) {
	stringConfig, err := loadNATSStringConfig(lookup)
	if err != nil {
		return NATSConfig{}, err
	}

	runtimeConfig, err := loadNATSRuntimeConfig(lookup)
	if err != nil {
		return NATSConfig{}, err
	}

	return NATSConfig{
		URL:                stringConfig.url,
		StreamName:         stringConfig.streamName,
		HTTPRequestSubject: stringConfig.httpRequestSubject,
		ConsumerDurable:    stringConfig.consumerDurable,
		DLQStreamName:      stringConfig.dlqStreamName,
		DLQSubject:         stringConfig.dlqSubject,
		AckWait:            runtimeConfig.ackWait,
		MaxDeliver:         runtimeConfig.maxDeliver,
		FetchBatchSize:     runtimeConfig.fetchBatchSize,
		FetchWait:          runtimeConfig.fetchWait,
	}, nil
}

func loadNATSStringConfig(lookup func(string) string) (natsStringConfig, error) {
	natsURL, err := getRequiredEnv(lookup, natsURLEnv)
	if err != nil {
		return natsStringConfig{}, err
	}

	streamName, err := getRequiredEnv(lookup, natsStreamNameEnv)
	if err != nil {
		return natsStringConfig{}, err
	}

	subject, err := getRequiredEnv(lookup, natsHTTPRequestSubjectEnv)
	if err != nil {
		return natsStringConfig{}, err
	}

	durable, err := getRequiredEnv(lookup, natsConsumerDurableEnv)
	if err != nil {
		return natsStringConfig{}, err
	}

	dlqStreamName, err := getRequiredEnv(lookup, natsDLQStreamNameEnv)
	if err != nil {
		return natsStringConfig{}, err
	}

	dlqSubject, err := getRequiredEnv(lookup, natsDLQSubjectEnv)
	if err != nil {
		return natsStringConfig{}, err
	}

	return natsStringConfig{
		url:                natsURL,
		streamName:         streamName,
		httpRequestSubject: subject,
		consumerDurable:    durable,
		dlqStreamName:      dlqStreamName,
		dlqSubject:         dlqSubject,
	}, nil
}

func loadNATSRuntimeConfig(lookup func(string) string) (natsRuntimeConfig, error) {
	ackWait, err := getRequiredDurationEnv(lookup, natsAckWaitEnv)
	if err != nil {
		return natsRuntimeConfig{}, err
	}

	maxDeliver, err := getRequiredPositiveIntEnv(lookup, natsMaxDeliverEnv)
	if err != nil {
		return natsRuntimeConfig{}, err
	}

	fetchBatchSize, err := getRequiredPositiveIntEnv(lookup, natsFetchBatchSizeEnv)
	if err != nil {
		return natsRuntimeConfig{}, err
	}

	fetchWait, err := getRequiredDurationEnv(lookup, natsFetchWaitEnv)
	if err != nil {
		return natsRuntimeConfig{}, err
	}

	return natsRuntimeConfig{
		ackWait:        ackWait,
		maxDeliver:     maxDeliver,
		fetchBatchSize: fetchBatchSize,
		fetchWait:      fetchWait,
	}, nil
}

func getRequiredEnv(lookup func(string) string, key string) (string, error) {
	value := strings.TrimSpace(lookup(key))
	if value == "" {
		return "", fmt.Errorf(envErrorFormat, ErrMissingEnvironmentVariable, key)
	}

	return value, nil
}

func getRequiredListEnv(lookup func(string) string, key string) ([]string, error) {
	value, err := getRequiredEnv(lookup, key)
	if err != nil {
		return nil, err
	}

	parts := strings.Split(value, ",")
	values := make([]string, 0, len(parts))

	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			return nil, fmt.Errorf(envErrorFormat, ErrInvalidEnvironmentVariable, key)
		}

		values = append(values, trimmed)
	}

	return values, nil
}

func getRequiredIdentifierEnv(lookup func(string) string, key string) (string, error) {
	value, err := getRequiredEnv(lookup, key)
	if err != nil {
		return "", err
	}

	if !isIdentifier(value) {
		return "", fmt.Errorf(envErrorFormat, ErrInvalidEnvironmentVariable, key)
	}

	return value, nil
}

func isIdentifier(value string) bool {
	for index, char := range value {
		if index == 0 && !isIdentifierStart(char) {
			return false
		}

		if index > 0 && !isIdentifierPart(char) {
			return false
		}
	}

	return true
}

func isIdentifierStart(char rune) bool {
	return char == '_' ||
		(char >= 'A' && char <= 'Z') ||
		(char >= 'a' && char <= 'z')
}

func isIdentifierPart(char rune) bool {
	return isIdentifierStart(char) || (char >= '0' && char <= '9')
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

	if duration <= positiveLowerBound {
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

	if parsed <= positiveLowerBound {
		return 0, fmt.Errorf(envErrorFormat, ErrInvalidEnvironmentVariable, key)
	}

	return int(parsed), nil
}

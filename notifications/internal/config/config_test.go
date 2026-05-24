package config_test

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/config"
)

const (
	ackWait                       = 30 * time.Second
	ackWaitValue                  = "30s"
	clickHouseAddr                = "clickhouse:9000"
	clickHouseAddrEnv             = "CLICKHOUSE_ADDR"
	clickHouseDatabase            = "notifications"
	clickHouseDatabaseEnv         = "CLICKHOUSE_DATABASE"
	clickHouseDialTimeout         = 5 * time.Second
	clickHouseDialTimeoutEnv      = "CLICKHOUSE_DIAL_TIMEOUT"
	clickHouseHTTPRequestTable    = "http_request_notifications"
	clickHouseHTTPRequestTableEnv = "CLICKHOUSE_HTTP_REQUEST_TABLE"
	clickHousePassword            = "notifications-password"
	clickHousePasswordEnv         = "CLICKHOUSE_PASSWORD"
	clickHouseQueryTimeout        = 6 * time.Second
	clickHouseQueryTimeoutEnv     = "CLICKHOUSE_QUERY_TIMEOUT"
	clickHouseUsername            = "notifications-user"
	clickHouseUsernameEnv         = "CLICKHOUSE_USERNAME"
	consumerDurable               = "notifications-http-requests"
	natsAckWaitEnv                = "NATS_ACK_WAIT"
	natsConsumerEnv               = "NATS_CONSUMER_DURABLE"
	natsDLQStreamEnv              = "NATS_DLQ_STREAM_NAME"
	natsDLQSubjectEnv             = "NATS_DLQ_SUBJECT"
	natsFetchBatchEnv             = "NATS_FETCH_BATCH_SIZE"
	natsFetchWaitEnv              = "NATS_FETCH_WAIT"
	natsMaxDeliverEnv             = "NATS_MAX_DELIVER"
	natsStreamNameEnv             = "NATS_STREAM_NAME"
	natsSubjectEnv                = "NATS_HTTP_REQUEST_SUBJECT"
	natsURLEnv                    = "NATS_URL"
	fetchBatchSize                = 10
	fetchWait                     = 2 * time.Second
	fetchWaitValue                = "2s"
	httpRequestSubject            = "products.http.requests"
	loadErrorFormat               = "LoadFromLookup() error = %v, want %v"
	maxDeliver                    = 5
	metricsAddrEnv                = "METRICS_ADDR"
	metricsAddrValue              = ":9091"
	natsDLQStreamName             = "PRODUCT_EVENTS_DLQ"
	natsDLQSubject                = "products.http.requests.dlq"
	natsURL                       = "nats://nats:4222"
	streamName                    = "PRODUCT_EVENTS"
	zeroDurationValue             = "0s"
	zeroValue                     = "0"
)

func TestLoadFromLookupUsesEnvironment(t *testing.T) {
	t.Parallel()

	cfg, err := config.LoadFromLookup(testLookup(validEnvironment()))
	if err != nil {
		t.Fatalf("LoadFromLookup() error = %v", err)
	}

	assertNATSStringConfig(t, cfg.NATS)
	assertNATSRuntimeConfig(t, cfg.NATS)
	assertClickHouseConfig(t, cfg.ClickHouse)

	if cfg.Metrics.Addr != metricsAddrValue {
		t.Fatalf("Metrics.Addr = %q, want %q", cfg.Metrics.Addr, metricsAddrValue)
	}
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
	values[natsMaxDeliverEnv] = "bad"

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
			name:  "invalid ack wait",
			key:   natsAckWaitEnv,
			value: "bad",
		},
		{
			name:  "zero ack wait",
			key:   natsAckWaitEnv,
			value: zeroDurationValue,
		},
		{
			name:  "zero max deliver",
			key:   natsMaxDeliverEnv,
			value: zeroValue,
		},
		{
			name:  "zero fetch batch size",
			key:   natsFetchBatchEnv,
			value: zeroValue,
		},
		{
			name:  "invalid fetch wait",
			key:   natsFetchWaitEnv,
			value: "bad",
		},
	}

	assertInvalidEnvironment(t, tests)
}

func TestLoadFromLookupRejectsInvalidClickHouseEnvironment(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		key   string
		value string
	}{
		{
			name:  "empty clickhouse address in list",
			key:   clickHouseAddrEnv,
			value: "clickhouse:9000, ",
		},
		{
			name:  "invalid clickhouse database identifier",
			key:   clickHouseDatabaseEnv,
			value: "notifications;DROP",
		},
		{
			name:  "invalid clickhouse table identifier",
			key:   clickHouseHTTPRequestTableEnv,
			value: "http-request-notifications",
		},
		{
			name:  "invalid clickhouse dial timeout",
			key:   clickHouseDialTimeoutEnv,
			value: "bad",
		},
		{
			name:  "zero clickhouse query timeout",
			key:   clickHouseQueryTimeoutEnv,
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
		natsAckWaitEnv:                ackWaitValue,
		natsConsumerEnv:               consumerDurable,
		natsDLQStreamEnv:              natsDLQStreamName,
		natsDLQSubjectEnv:             natsDLQSubject,
		natsFetchBatchEnv:             strconv.Itoa(fetchBatchSize),
		natsFetchWaitEnv:              fetchWaitValue,
		natsMaxDeliverEnv:             strconv.Itoa(maxDeliver),
		natsStreamNameEnv:             streamName,
		natsSubjectEnv:                httpRequestSubject,
		natsURLEnv:                    natsURL,
		clickHouseAddrEnv:             clickHouseAddr,
		clickHouseDatabaseEnv:         clickHouseDatabase,
		clickHouseDialTimeoutEnv:      clickHouseDialTimeout.String(),
		clickHouseHTTPRequestTableEnv: clickHouseHTTPRequestTable,
		clickHousePasswordEnv:         clickHousePassword,
		clickHouseQueryTimeoutEnv:     clickHouseQueryTimeout.String(),
		clickHouseUsernameEnv:         clickHouseUsername,
		metricsAddrEnv:                metricsAddrValue,
	}
}

func testLookup(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func assertNATSStringConfig(t *testing.T, cfg config.NATSConfig) {
	t.Helper()

	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "URL", got: cfg.URL, want: natsURL},
		{name: "StreamName", got: cfg.StreamName, want: streamName},
		{name: "HTTPRequestSubject", got: cfg.HTTPRequestSubject, want: httpRequestSubject},
		{name: "ConsumerDurable", got: cfg.ConsumerDurable, want: consumerDurable},
		{name: "DLQStreamName", got: cfg.DLQStreamName, want: natsDLQStreamName},
		{name: "DLQSubject", got: cfg.DLQSubject, want: natsDLQSubject},
	}

	for _, testCase := range tests {
		if testCase.got != testCase.want {
			t.Fatalf("NATS.%s = %q, want %q", testCase.name, testCase.got, testCase.want)
		}
	}
}

func assertNATSRuntimeConfig(t *testing.T, cfg config.NATSConfig) {
	t.Helper()

	if cfg.AckWait != ackWait {
		t.Fatalf("NATS.AckWait = %s, want %s", cfg.AckWait, ackWait)
	}

	if cfg.MaxDeliver != maxDeliver {
		t.Fatalf("NATS.MaxDeliver = %d, want %d", cfg.MaxDeliver, maxDeliver)
	}

	if cfg.FetchBatchSize != fetchBatchSize {
		t.Fatalf("NATS.FetchBatchSize = %d, want %d", cfg.FetchBatchSize, fetchBatchSize)
	}

	if cfg.FetchWait != fetchWait {
		t.Fatalf("NATS.FetchWait = %s, want %s", cfg.FetchWait, fetchWait)
	}
}

func assertClickHouseConfig(t *testing.T, cfg config.ClickHouseConfig) {
	t.Helper()

	if len(cfg.Addresses) != 1 || cfg.Addresses[0] != clickHouseAddr {
		t.Fatalf("ClickHouse.Addresses = %#v, want [%q]", cfg.Addresses, clickHouseAddr)
	}

	if cfg.Database != clickHouseDatabase {
		t.Fatalf("ClickHouse.Database = %q, want %q", cfg.Database, clickHouseDatabase)
	}

	if cfg.Username != clickHouseUsername {
		t.Fatalf("ClickHouse.Username = %q, want %q", cfg.Username, clickHouseUsername)
	}

	if cfg.Password != clickHousePassword {
		t.Fatalf("ClickHouse.Password = %q, want %q", cfg.Password, clickHousePassword)
	}

	if cfg.HTTPRequestTable != clickHouseHTTPRequestTable {
		t.Fatalf(
			"ClickHouse.HTTPRequestTable = %q, want %q",
			cfg.HTTPRequestTable,
			clickHouseHTTPRequestTable,
		)
	}

	if cfg.DialTimeout != clickHouseDialTimeout {
		t.Fatalf(
			"ClickHouse.DialTimeout = %s, want %s",
			cfg.DialTimeout,
			clickHouseDialTimeout,
		)
	}

	if cfg.QueryTimeout != clickHouseQueryTimeout {
		t.Fatalf(
			"ClickHouse.QueryTimeout = %s, want %s",
			cfg.QueryTimeout,
			clickHouseQueryTimeout,
		)
	}
}

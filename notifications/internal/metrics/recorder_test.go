package metrics_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	notificationmetrics "github.com/godvlpr/universe-group-test/notifications/internal/metrics"
)

const (
	clickHouseStoreDurationMetricName = "notifications_clickhouse_store_duration_seconds"
	clickHouseStoresMetricName        = "notifications_clickhouse_store_total"
	metricsPath                       = "/metrics"
	natsFetchDurationMetricName       = "notifications_nats_fetch_duration_seconds"
	natsFetchesMetricName             = "notifications_nats_fetch_total"
	natsMessageDurationMetricName     = "notifications_nats_message_handle_duration_seconds"
	natsMessagesMetricName            = "notifications_nats_messages_total"
	serviceLabel                      = `service="notifications"`
	testDuration                      = 25 * time.Millisecond
	testResult                        = "processed"
)

var errStore = errors.New("store failed")

func TestRecorderRecordsNotificationsMetrics(t *testing.T) {
	t.Parallel()

	recorder := notificationmetrics.NewRecorder()

	recorder.ObserveClickHouseStore(testDuration, nil)
	recorder.ObserveClickHouseStore(testDuration, errStore)
	recorder.ObserveNATSFetch("success", testDuration)
	recorder.ObserveNATSMessage(testResult, testDuration)

	body := metricsBody(t, recorder)

	assertContains(t, body, clickHouseStoresMetricName)
	assertContains(t, body, clickHouseStoreDurationMetricName)
	assertContains(t, body, natsFetchesMetricName)
	assertContains(t, body, natsFetchDurationMetricName)
	assertContains(t, body, natsMessagesMetricName)
	assertContains(t, body, natsMessageDurationMetricName)
	assertContains(t, body, serviceLabel)
}

func metricsBody(t *testing.T, recorder *notificationmetrics.Recorder) string {
	t.Helper()

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, metricsPath, nil)

	recorder.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("metrics status = %d, want %d", response.Code, http.StatusOK)
	}

	return response.Body.String()
}

func assertContains(t *testing.T, body string, value string) {
	t.Helper()

	if !strings.Contains(body, value) {
		t.Fatalf("metrics body does not contain %q", value)
	}
}

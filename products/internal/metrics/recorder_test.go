package metrics_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	productmetrics "github.com/godvlpr/universe-group-test/products/internal/metrics"
)

const (
	httpRequestsMetricName        = "products_http_requests_total"
	httpRequestDurationMetricName = "products_http_request_duration_seconds"
	metricsPath                   = "/metrics"
	natsPublishesMetricName       = "products_nats_publish_total"
	natsPublishDurationMetricName = "products_nats_publish_duration_seconds"
	productOperationsMetricName   = "products_product_operations_total"
	serviceLabel                  = `service="products"`
	testDuration                  = 25 * time.Millisecond
	testOperation                 = "create"
	testRoute                     = "/api/v1/products"
	testStatus                    = http.StatusCreated
	testSubject                   = "products.http.requests"
	unknownRouteLabel             = `route="unknown"`
)

var errPublish = errors.New("publish failed")

func TestRecorderRecordsProductsMetrics(t *testing.T) {
	t.Parallel()

	recorder := productmetrics.NewRecorder()

	recorder.ObserveHTTPRequest(http.MethodPost, testRoute, testStatus, true, testDuration)
	recorder.ObserveNATSPublish(testSubject, testDuration, nil)
	recorder.ObserveNATSPublish(testSubject, testDuration, errPublish)
	recorder.ObserveProductOperation(testOperation, true)

	body := metricsBody(t, recorder)

	assertContains(t, body, httpRequestsMetricName)
	assertContains(t, body, httpRequestDurationMetricName)
	assertContains(t, body, natsPublishesMetricName)
	assertContains(t, body, natsPublishDurationMetricName)
	assertContains(t, body, productOperationsMetricName)
	assertContains(t, body, serviceLabel)
}

func TestRecorderHandlerUsesUnknownRouteFallback(t *testing.T) {
	t.Parallel()

	recorder := productmetrics.NewRecorder()
	recorder.ObserveHTTPRequest(http.MethodGet, "", http.StatusOK, true, testDuration)

	body := metricsBody(t, recorder)

	assertContains(t, body, httpRequestsMetricName)
	assertContains(t, body, unknownRouteLabel)
}

func metricsBody(t *testing.T, recorder *productmetrics.Recorder) string {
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

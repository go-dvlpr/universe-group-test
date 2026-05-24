// Package metrics contains Prometheus instrumentation for the products service.
package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	httpRequestDurationBuckets = 13
	httpRequestDurationMax     = 10.0
	httpRequestDurationMin     = 0.001
	methodLabel                = "method"
	metricsNamespace           = "products"
	operationLabel             = "operation"
	resultLabel                = "result"
	resultError                = "error"
	resultSuccess              = "success"
	routeLabel                 = "route"
	serviceLabelName           = "service"
	statusLabelName            = "status"
	subjectLabel               = "subject"
	unknownRoute               = "unknown"
)

// Recorder records products service metrics.
type Recorder struct {
	registry            *prometheus.Registry
	httpRequests        *prometheus.CounterVec
	httpRequestDuration *prometheus.HistogramVec
	natsPublishes       *prometheus.CounterVec
	natsPublishDuration *prometheus.HistogramVec
	productOperations   *prometheus.CounterVec
}

// NewRecorder creates a Prometheus metrics recorder with isolated registry.
func NewRecorder() *Recorder {
	registry := prometheus.NewRegistry()
	registry.MustRegister(collectors.NewGoCollector())

	var processOpts collectors.ProcessCollectorOpts

	registry.MustRegister(collectors.NewProcessCollector(processOpts))

	wrappedRegisterer := prometheus.WrapRegistererWith(
		prometheus.Labels{serviceLabelName: metricsNamespace},
		registry,
	)

	recorder := &Recorder{
		registry:            registry,
		httpRequests:        newHTTPRequestsCounter(),
		httpRequestDuration: newHTTPRequestDurationHistogram(),
		natsPublishes:       newNATSPublishesCounter(),
		natsPublishDuration: newNATSPublishDurationHistogram(),
		productOperations:   newProductOperationsCounter(),
	}

	wrappedRegisterer.MustRegister(
		recorder.httpRequests,
		recorder.httpRequestDuration,
		recorder.natsPublishes,
		recorder.natsPublishDuration,
		recorder.productOperations,
	)

	return recorder
}

// Handler returns an HTTP handler that exposes Prometheus metrics.
func (r *Recorder) Handler() http.Handler {
	var handlerOpts promhttp.HandlerOpts

	handlerOpts.EnableOpenMetrics = true

	return promhttp.HandlerFor(r.registry, handlerOpts)
}

// ObserveHTTPRequest records a completed HTTP request.
func (r *Recorder) ObserveHTTPRequest(
	method string,
	route string,
	status int,
	success bool,
	duration time.Duration,
) {
	normalizedRoute := normalizeRoute(route)
	statusLabel := strconv.Itoa(status)
	successLabel := strconv.FormatBool(success)

	r.httpRequests.WithLabelValues(method, normalizedRoute, statusLabel, successLabel).Inc()
	r.httpRequestDuration.WithLabelValues(method, normalizedRoute, statusLabel).Observe(duration.Seconds())
}

// ObserveNATSPublish records a JetStream publish attempt.
func (r *Recorder) ObserveNATSPublish(subject string, duration time.Duration, publishErr error) {
	result := resultSuccess
	if publishErr != nil {
		result = resultError
	}

	r.natsPublishes.WithLabelValues(subject, result).Inc()
	r.natsPublishDuration.WithLabelValues(subject, result).Observe(duration.Seconds())
}

// ObserveProductOperation records a product business operation result.
func (r *Recorder) ObserveProductOperation(operation string, success bool) {
	result := resultError
	if success {
		result = resultSuccess
	}

	r.productOperations.WithLabelValues(operation, result).Inc()
}

func newHTTPRequestsCounter() *prometheus.CounterVec {
	var opts prometheus.CounterOpts

	opts.Namespace = metricsNamespace
	opts.Name = "http_requests_total"
	opts.Help = "Total number of completed products HTTP requests."

	return prometheus.NewCounterVec(opts, []string{methodLabel, routeLabel, statusLabelName, resultSuccess})
}

func newHTTPRequestDurationHistogram() *prometheus.HistogramVec {
	var opts prometheus.HistogramOpts

	opts.Namespace = metricsNamespace
	opts.Name = "http_request_duration_seconds"
	opts.Help = "Products HTTP request duration in seconds."
	opts.Buckets = prometheus.ExponentialBucketsRange(
		httpRequestDurationMin,
		httpRequestDurationMax,
		httpRequestDurationBuckets,
	)

	return prometheus.NewHistogramVec(opts, []string{methodLabel, routeLabel, statusLabelName})
}

func newNATSPublishesCounter() *prometheus.CounterVec {
	var opts prometheus.CounterOpts

	opts.Namespace = metricsNamespace
	opts.Name = "nats_publish_total"
	opts.Help = "Total number of products JetStream publish attempts."

	return prometheus.NewCounterVec(opts, []string{subjectLabel, resultLabel})
}

func newNATSPublishDurationHistogram() *prometheus.HistogramVec {
	var opts prometheus.HistogramOpts

	opts.Namespace = metricsNamespace
	opts.Name = "nats_publish_duration_seconds"
	opts.Help = "Products JetStream publish duration in seconds."
	opts.Buckets = prometheus.DefBuckets

	return prometheus.NewHistogramVec(opts, []string{subjectLabel, resultLabel})
}

func newProductOperationsCounter() *prometheus.CounterVec {
	var opts prometheus.CounterOpts

	opts.Namespace = metricsNamespace
	opts.Name = "product_operations_total"
	opts.Help = "Total number of product create and delete operation attempts."

	return prometheus.NewCounterVec(opts, []string{operationLabel, resultLabel})
}

func normalizeRoute(route string) string {
	if route == "" {
		return unknownRoute
	}

	return route
}

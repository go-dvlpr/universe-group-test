// Package metrics contains Prometheus instrumentation for the notifications service.
package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const (
	durationBucketMax = 10.0
	durationBucketMin = 0.001
	durationBuckets   = 13
	metricsNamespace  = "notifications"
	resultError       = "error"
	resultLabel       = "result"
	resultSuccess     = "success"
	serviceLabelName  = "service"
)

// Recorder records notifications service metrics.
type Recorder struct {
	registry                 *prometheus.Registry
	clickHouseStores         *prometheus.CounterVec
	clickHouseStoreDuration  *prometheus.HistogramVec
	natsFetches              *prometheus.CounterVec
	natsFetchDuration        *prometheus.HistogramVec
	natsMessages             *prometheus.CounterVec
	natsMessageHandleSeconds *prometheus.HistogramVec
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
		registry:                 registry,
		clickHouseStores:         newClickHouseStoresCounter(),
		clickHouseStoreDuration:  newClickHouseStoreDurationHistogram(),
		natsFetches:              newNATSFetchesCounter(),
		natsFetchDuration:        newNATSFetchDurationHistogram(),
		natsMessages:             newNATSMessagesCounter(),
		natsMessageHandleSeconds: newNATSMessageHandleHistogram(),
	}

	wrappedRegisterer.MustRegister(
		recorder.clickHouseStores,
		recorder.clickHouseStoreDuration,
		recorder.natsFetches,
		recorder.natsFetchDuration,
		recorder.natsMessages,
		recorder.natsMessageHandleSeconds,
	)

	return recorder
}

// Handler returns an HTTP handler that exposes Prometheus metrics.
func (r *Recorder) Handler() http.Handler {
	var handlerOpts promhttp.HandlerOpts

	handlerOpts.EnableOpenMetrics = true

	return promhttp.HandlerFor(r.registry, handlerOpts)
}

// ObserveClickHouseStore records a ClickHouse store attempt.
func (r *Recorder) ObserveClickHouseStore(duration time.Duration, storeErr error) {
	result := resultFromError(storeErr)

	r.clickHouseStores.WithLabelValues(result).Inc()
	r.clickHouseStoreDuration.WithLabelValues(result).Observe(duration.Seconds())
}

// ObserveNATSFetch records a NATS fetch attempt.
func (r *Recorder) ObserveNATSFetch(result string, duration time.Duration) {
	r.natsFetches.WithLabelValues(result).Inc()
	r.natsFetchDuration.WithLabelValues(result).Observe(duration.Seconds())
}

// ObserveNATSMessage records a NATS message handling attempt.
func (r *Recorder) ObserveNATSMessage(result string, duration time.Duration) {
	r.natsMessages.WithLabelValues(result).Inc()
	r.natsMessageHandleSeconds.WithLabelValues(result).Observe(duration.Seconds())
}

func newClickHouseStoresCounter() *prometheus.CounterVec {
	var opts prometheus.CounterOpts

	opts.Namespace = metricsNamespace
	opts.Name = "clickhouse_store_total"
	opts.Help = "Total number of ClickHouse notification store attempts."

	return prometheus.NewCounterVec(opts, []string{resultLabel})
}

func newClickHouseStoreDurationHistogram() *prometheus.HistogramVec {
	var opts prometheus.HistogramOpts

	opts.Namespace = metricsNamespace
	opts.Name = "clickhouse_store_duration_seconds"
	opts.Help = "ClickHouse notification store duration in seconds."
	opts.Buckets = prometheus.ExponentialBucketsRange(
		durationBucketMin,
		durationBucketMax,
		durationBuckets,
	)

	return prometheus.NewHistogramVec(opts, []string{resultLabel})
}

func newNATSFetchesCounter() *prometheus.CounterVec {
	var opts prometheus.CounterOpts

	opts.Namespace = metricsNamespace
	opts.Name = "nats_fetch_total"
	opts.Help = "Total number of notifications NATS fetch attempts."

	return prometheus.NewCounterVec(opts, []string{resultLabel})
}

func newNATSFetchDurationHistogram() *prometheus.HistogramVec {
	var opts prometheus.HistogramOpts

	opts.Namespace = metricsNamespace
	opts.Name = "nats_fetch_duration_seconds"
	opts.Help = "Notifications NATS fetch duration in seconds."
	opts.Buckets = prometheus.DefBuckets

	return prometheus.NewHistogramVec(opts, []string{resultLabel})
}

func newNATSMessagesCounter() *prometheus.CounterVec {
	var opts prometheus.CounterOpts

	opts.Namespace = metricsNamespace
	opts.Name = "nats_messages_total"
	opts.Help = "Total number of notifications NATS messages handled."

	return prometheus.NewCounterVec(opts, []string{resultLabel})
}

func newNATSMessageHandleHistogram() *prometheus.HistogramVec {
	var opts prometheus.HistogramOpts

	opts.Namespace = metricsNamespace
	opts.Name = "nats_message_handle_duration_seconds"
	opts.Help = "Notifications NATS message handling duration in seconds."
	opts.Buckets = prometheus.ExponentialBucketsRange(
		durationBucketMin,
		durationBucketMax,
		durationBuckets,
	)

	return prometheus.NewHistogramVec(opts, []string{resultLabel})
}

func resultFromError(err error) string {
	if err != nil {
		return resultError
	}

	return resultSuccess
}

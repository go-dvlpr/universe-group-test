package metrics

import (
	"net/http"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/httpserver"
)

const (
	healthPath              = "/health"
	metricsPath             = "/metrics"
	metricsReadHeaderPeriod = 5 * time.Second
	metricsRequestPeriod    = 10 * time.Second
	metricsIdlePeriod       = 30 * time.Second
)

// Server exposes metrics over HTTP.
type Server = httpserver.Server

// NewServer creates a metrics HTTP server.
func NewServer(addr string, handler http.Handler) *Server {
	return httpserver.New(httpserver.Config{
		Addr: addr,
		Routes: []httpserver.Route{
			{
				Path:    metricsPath,
				Handler: handler,
			},
		},
		HealthPath:        healthPath,
		ReadHeaderTimeout: metricsReadHeaderPeriod,
		ReadTimeout:       metricsRequestPeriod,
		WriteTimeout:      metricsRequestPeriod,
		IdleTimeout:       metricsIdlePeriod,
	})
}

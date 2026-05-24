// Package httpserver contains small reusable HTTP server helpers.
package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Route describes an HTTP route exposed by Server.
type Route struct {
	Path    string
	Handler http.Handler
}

// Config describes HTTP server wiring and timeouts.
type Config struct {
	Addr              string
	Routes            []Route
	HealthPath        string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
}

// Server wraps a production-configured net/http server.
type Server struct {
	server *http.Server
}

// New creates an HTTP server.
func New(config Config) *Server {
	mux := http.NewServeMux()

	for _, route := range config.Routes {
		mux.Handle(route.Path, route.Handler)
	}

	if config.HealthPath != "" {
		mux.HandleFunc(config.HealthPath, health)
	}

	httpServer := new(http.Server)
	httpServer.Addr = config.Addr
	httpServer.Handler = mux
	httpServer.ReadHeaderTimeout = config.ReadHeaderTimeout
	httpServer.ReadTimeout = config.ReadTimeout
	httpServer.WriteTimeout = config.WriteTimeout
	httpServer.IdleTimeout = config.IdleTimeout

	return &Server{
		server: httpServer,
	}
}

// Listen starts the HTTP server in a goroutine.
func (s *Server) Listen() <-chan error {
	serverErrors := make(chan error, 1)

	go func() {
		err := s.server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("listen http server: %w", err)

			return
		}

		serverErrors <- nil
	}()

	return serverErrors
}

// Shutdown gracefully stops the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	err := s.server.Shutdown(ctx)
	if err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}

	return nil
}

func health(writer http.ResponseWriter, _ *http.Request) {
	writer.WriteHeader(http.StatusNoContent)
}

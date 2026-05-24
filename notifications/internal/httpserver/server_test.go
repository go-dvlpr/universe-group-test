package httpserver_test

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/httpserver"
)

const (
	healthPath      = "/health"
	localTCPAddress = "127.0.0.1:0"
	metricsPath     = "/metrics"
	requestTimeout  = time.Second
	serverWait      = 10 * time.Millisecond
)

func TestServerExposesRoutesAndShutsDown(t *testing.T) {
	t.Parallel()

	addr := freeTCPAddress(t)
	server := httpserver.New(httpserver.Config{
		Addr: addr,
		Routes: []httpserver.Route{
			{
				Path:    metricsPath,
				Handler: http.HandlerFunc(testMetrics),
			},
		},
		HealthPath:        healthPath,
		ReadHeaderTimeout: requestTimeout,
		ReadTimeout:       requestTimeout,
		WriteTimeout:      requestTimeout,
		IdleTimeout:       requestTimeout,
	})

	serverErrors := server.Listen()

	assertStatus(t, addr, healthPath, http.StatusNoContent)
	assertStatus(t, addr, metricsPath, http.StatusOK)

	shutdownCtx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	err := server.Shutdown(shutdownCtx)
	if err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}

	err = <-serverErrors
	if err != nil {
		t.Fatalf("server error = %v", err)
	}
}

func testMetrics(writer http.ResponseWriter, _ *http.Request) {
	writer.WriteHeader(http.StatusOK)
}

func assertStatus(t *testing.T, addr string, path string, wantStatus int) {
	t.Helper()

	response := getWhenReady(t, addr, path)
	defer closeBody(t, response)

	if response.StatusCode != wantStatus {
		t.Fatalf("%s status = %d, want %d", path, response.StatusCode, wantStatus)
	}
}

func freeTCPAddress(t *testing.T) string {
	t.Helper()

	var listenerConfig net.ListenConfig

	listener, err := listenerConfig.Listen(context.Background(), "tcp", localTCPAddress)
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}

	addr := listener.Addr().String()

	err = listener.Close()
	if err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	return addr
}

func getWhenReady(t *testing.T, addr string, path string) *http.Response {
	t.Helper()

	client := new(http.Client)
	client.Timeout = requestTimeout
	url := "http://" + addr + path
	deadline := time.Now().Add(requestTimeout)

	for {
		request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatalf("NewRequestWithContext() error = %v", err)
		}

		response, err := client.Do(request)
		if err == nil {
			return response
		}

		if time.Now().After(deadline) {
			t.Fatalf("GET %s error = %v", url, err)
		}

		time.Sleep(serverWait)
	}
}

func closeBody(t *testing.T, response *http.Response) {
	t.Helper()

	err := response.Body.Close()
	if err != nil {
		t.Fatalf("response.Body.Close() error = %v", err)
	}
}

package metrics_test

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	notificationmetrics "github.com/godvlpr/universe-group-test/notifications/internal/metrics"
)

const (
	healthPath      = "/health"
	localTCPAddress = "127.0.0.1:0"
	requestTimeout  = time.Second
	serverWait      = 10 * time.Millisecond
)

func TestServerExposesHealthAndShutsDown(t *testing.T) {
	t.Parallel()

	recorder := notificationmetrics.NewRecorder()
	addr := freeTCPAddress(t)
	metricsServer := notificationmetrics.NewServer(addr, recorder.Handler())

	serverErrors := metricsServer.Listen()

	response := getWhenReady(t, addr, healthPath)
	defer closeBody(t, response)

	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("health status = %d, want %d", response.StatusCode, http.StatusNoContent)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	err := metricsServer.Shutdown(shutdownCtx)
	if err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}

	err = <-serverErrors
	if err != nil {
		t.Fatalf("server error = %v", err)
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

//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	nats "github.com/nats-io/nats.go"
)

const (
	composeCommandTimeout = 45 * time.Second
	composeProjectName    = "universegroup-e2e"
	composeStartupTimeout = 4 * time.Minute
	contentTypeHeader     = "Content-Type"
	clickHouseDatabase    = "notifications"
	clickHousePassword    = "notifications-local-clickhouse-password"
	clickHouseTable       = "http_request_notifications"
	clickHouseUsername    = "notifications"
	dockerBinary          = "docker"
	healthPath            = "/health"
	healthStatus          = "ok"
	httpRequestSubject    = "products.http.requests"
	invalidPayload        = "{bad-json"
	jsonContentType       = "application/json"
	logPollInterval       = 2 * time.Second
	logWaitTimeout        = 2 * time.Minute
	natsConnectTimeout    = 5 * time.Second
	natsDLQStreamName     = "PRODUCT_EVENTS_DLQ"
	natsDLQSubject        = "products.http.requests.dlq"
	natsE2EPassword       = "e2e-nats-local-password"
	natsE2EUsername       = "e2e"
	productsPath          = "/api/v1/products"
	requestTimeout        = 5 * time.Second
	traceIDHeader         = "X-Trace-Id"
	writeFileMode         = 0o600
)

const (
	composePortsReset = `services:
  nats:
    ports: !reset []
  postgres:
    ports: !reset []
  clickhouse:
    ports: !reset []
  redis:
    ports: !reset []
  products:
    ports: !reset []
  victoria-logs:
    ports: !reset []
  prometheus:
    ports: !reset []
  grafana:
    ports: !reset []
`
	composeRuntimeOverrides = `services:
  nats:
    ports:
      - "127.0.0.1:0:4222"
  clickhouse:
    ports:
      - "127.0.0.1:0:8123"
  products:
    ports:
      - "127.0.0.1:0:8080"
  notifications:
    environment:
      NATS_ACK_WAIT: 500ms
      NATS_FETCH_WAIT: 250ms
      NATS_MAX_DELIVER: 2
`
)

type healthResponse struct {
	Status string `json:"status"`
}

type productResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type productListResponse struct {
	Items []productResponse `json:"items"`
}

type deadLetterResponse struct {
	Type            string `json:"type"`
	TraceID         string `json:"trace_id"`
	SourceSubject   string `json:"source_subject"`
	SourceStream    string `json:"source_stream"`
	SourceConsumer  string `json:"source_consumer"`
	Deliveries      uint64 `json:"deliveries"`
	Error           string `json:"error"`
	PayloadEncoding string `json:"payload_encoding"`
	PayloadBase64   string `json:"payload_base64"`
}

type httpResult struct {
	statusCode int
	traceID    string
	body       []byte
}

func TestProductsPublishesNotificationsForAllHTTPOutcomes(t *testing.T) {
	ensureDockerAvailable(t)

	root := repositoryRoot(t)
	composeFiles := newComposeFiles(t, root)

	runDockerCompose(t, composeStartupTimeout, composeFiles, "down", "-v", "--remove-orphans")
	runDockerCompose(t, composeStartupTimeout, composeFiles, "up", "--build", "-d")
	t.Cleanup(func() {
		runDockerCompose(t, composeStartupTimeout, composeFiles, "down", "-v", "--remove-orphans")
	})

	client := &http.Client{Timeout: requestTimeout}
	productsBaseURL := publishedProductsURL(t, composeFiles)
	natsURL := publishedNATSURL(t, composeFiles)
	clickHouseURL := publishedClickHouseURL(t, composeFiles)

	waitForProductsHealth(t, client, productsBaseURL)

	suffix := strconv.FormatInt(time.Now().UnixNano(), 10)
	productName := "E2E Product " + suffix

	createTraceID := "e2e-create-" + suffix
	createBody := fmt.Sprintf(
		`{"name":%q,"description":"created by e2e","price":"12.3400"}`,
		productName,
	)
	createResult := doRequest(t, client, productsBaseURL, http.MethodPost, productsPath, createTraceID, createBody)
	assertStatus(t, createResult, http.StatusCreated)
	assertTraceID(t, createResult, createTraceID)
	waitForProductNotificationLog(t, composeFiles, createTraceID, "products.product.created")
	waitForNotificationLog(t, composeFiles, createTraceID, http.StatusCreated, true)
	waitForNotificationStored(t, client, clickHouseURL, createTraceID, http.StatusCreated, true)

	var createdProduct productResponse
	decodeJSON(t, createResult.body, &createdProduct)
	if createdProduct.ID == "" {
		t.Fatal("created product id is empty")
	}

	listTraceID := "e2e-list-" + suffix
	listResult := doRequest(
		t,
		client,
		productsBaseURL,
		http.MethodGet,
		productsPath+"?limit=10&offset=0",
		listTraceID,
		"",
	)
	assertStatus(t, listResult, http.StatusOK)
	assertTraceID(t, listResult, listTraceID)
	waitForNotificationLog(t, composeFiles, listTraceID, http.StatusOK, true)
	waitForNotificationStored(t, client, clickHouseURL, listTraceID, http.StatusOK, true)

	var listedProducts productListResponse
	decodeJSON(t, listResult.body, &listedProducts)
	assertListContainsProduct(t, listedProducts, createdProduct.ID)

	duplicateTraceID := "e2e-duplicate-" + suffix
	duplicateResult := doRequest(
		t,
		client,
		productsBaseURL,
		http.MethodPost,
		productsPath,
		duplicateTraceID,
		createBody,
	)
	assertStatus(t, duplicateResult, http.StatusConflict)
	assertTraceID(t, duplicateResult, duplicateTraceID)
	waitForNotificationLog(t, composeFiles, duplicateTraceID, http.StatusConflict, false)
	waitForNotificationStored(t, client, clickHouseURL, duplicateTraceID, http.StatusConflict, false)

	deleteTraceID := "e2e-delete-" + suffix
	deleteResult := doRequest(
		t,
		client,
		productsBaseURL,
		http.MethodDelete,
		productsPath+"/"+createdProduct.ID,
		deleteTraceID,
		"",
	)
	assertStatus(t, deleteResult, http.StatusNoContent)
	assertTraceID(t, deleteResult, deleteTraceID)
	waitForProductNotificationLog(t, composeFiles, deleteTraceID, "products.product.deleted")
	waitForNotificationLog(t, composeFiles, deleteTraceID, http.StatusNoContent, true)
	waitForNotificationStored(t, client, clickHouseURL, deleteTraceID, http.StatusNoContent, true)

	invalidDeleteTraceID := "e2e-invalid-delete-" + suffix
	invalidDeleteResult := doRequest(
		t,
		client,
		productsBaseURL,
		http.MethodDelete,
		productsPath+"/not-a-uuid",
		invalidDeleteTraceID,
		"",
	)
	assertStatus(t, invalidDeleteResult, http.StatusBadRequest)
	assertTraceID(t, invalidDeleteResult, invalidDeleteTraceID)
	waitForNotificationLog(t, composeFiles, invalidDeleteTraceID, http.StatusBadRequest, false)
	waitForNotificationStored(t, client, clickHouseURL, invalidDeleteTraceID, http.StatusBadRequest, false)

	verifyPoisonMessageIsDeadLettered(t, natsURL, suffix)
}

func ensureDockerAvailable(t *testing.T) {
	t.Helper()

	_, err := exec.LookPath(dockerBinary)
	if err != nil {
		t.Skipf("docker is unavailable: %v", err)
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller() failed")
	}

	return filepath.Clean(filepath.Join(filepath.Dir(file), ".."))
}

func newComposeFiles(t *testing.T, root string) []string {
	t.Helper()

	tempDir := t.TempDir()
	resetFile := filepath.Join(tempDir, "compose.reset.yml")
	runtimeFile := filepath.Join(tempDir, "compose.runtime.yml")

	writeFile(t, resetFile, composePortsReset)
	writeFile(t, runtimeFile, composeRuntimeOverrides)

	return []string{
		filepath.Join(root, "deployment", "docker-compose.yml"),
		resetFile,
		runtimeFile,
	}
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), writeFileMode)
	if err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v", path, err)
	}
}

func publishedProductsURL(t *testing.T, composeFiles []string) string {
	t.Helper()

	return "http://" + publishedServiceAddress(t, composeFiles, "products", "8080")
}

func publishedNATSURL(t *testing.T, composeFiles []string) string {
	t.Helper()

	return "nats://" +
		natsE2EUsername +
		":" +
		natsE2EPassword +
		"@" +
		publishedServiceAddress(t, composeFiles, "nats", "4222")
}

func publishedClickHouseURL(t *testing.T, composeFiles []string) string {
	t.Helper()

	return "http://" + publishedServiceAddress(t, composeFiles, "clickhouse", "8123")
}

func publishedServiceAddress(
	t *testing.T,
	composeFiles []string,
	serviceName string,
	servicePort string,
) string {
	t.Helper()

	output, err := dockerComposeOutput(
		context.Background(),
		composeCommandTimeout,
		composeFiles,
		"port",
		serviceName,
		servicePort,
	)
	if err != nil {
		t.Fatalf("docker compose port %s %s failed: %v\n%s", serviceName, servicePort, err, output)
	}

	address := strings.TrimSpace(output)
	address = strings.TrimPrefix(address, "0.0.0.0:")
	if !strings.Contains(address, ":") {
		address = "127.0.0.1:" + address
	}

	return address
}

func waitForProductsHealth(t *testing.T, client *http.Client, productsBaseURL string) {
	t.Helper()

	deadline := time.Now().Add(composeStartupTimeout)
	healthURL := productsBaseURL + healthPath

	for time.Now().Before(deadline) {
		response, err := client.Get(healthURL)
		if err == nil {
			body := readAndClose(t, response.Body)

			if response.StatusCode == http.StatusOK {
				var health healthResponse
				decodeJSON(t, body, &health)
				if health.Status == healthStatus {
					return
				}
			}
		}

		time.Sleep(logPollInterval)
	}

	t.Fatalf("products health endpoint did not become ready before %s", composeStartupTimeout)
}

func doRequest(
	t *testing.T,
	client *http.Client,
	productsBaseURL string,
	method string,
	path string,
	traceID string,
	body string,
) httpResult {
	t.Helper()

	var requestBody io.Reader
	if body != "" {
		requestBody = strings.NewReader(body)
	}

	request, err := http.NewRequest(method, productsBaseURL+path, requestBody)
	if err != nil {
		t.Fatalf("http.NewRequest() error = %v", err)
	}

	request.Header.Set(traceIDHeader, traceID)
	if body != "" {
		request.Header.Set(contentTypeHeader, jsonContentType)
	}

	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("client.Do() error = %v", err)
	}

	responseBody := readAndClose(t, response.Body)

	return httpResult{
		statusCode: response.StatusCode,
		traceID:    response.Header.Get(traceIDHeader),
		body:       responseBody,
	}
}

func waitForNotificationLog(
	t *testing.T,
	composeFiles []string,
	traceID string,
	status int,
	success bool,
) {
	t.Helper()

	deadline := time.Now().Add(logWaitTimeout)
	statusField := `"status":` + strconv.Itoa(status)
	successField := `"success":` + strconv.FormatBool(success)

	for time.Now().Before(deadline) {
		logs, err := dockerComposeOutput(
			context.Background(),
			composeCommandTimeout,
			composeFiles,
			"logs",
			"--no-color",
			"notifications",
		)
		if err == nil &&
			strings.Contains(logs, traceID) &&
			strings.Contains(logs, statusField) &&
			strings.Contains(logs, successField) &&
			strings.Contains(logs, "notification event processed") {
			return
		}

		time.Sleep(logPollInterval)
	}

	logs, _ := dockerComposeOutput(
		context.Background(),
		composeCommandTimeout,
		composeFiles,
		"logs",
		"--no-color",
		"notifications",
	)
	t.Fatalf(
		"notification log with trace=%q status=%d success=%t was not found before %s\nlogs:\n%s",
		traceID,
		status,
		success,
		logWaitTimeout,
		logs,
	)
}

func waitForProductNotificationLog(
	t *testing.T,
	composeFiles []string,
	traceID string,
	eventType string,
) {
	t.Helper()

	deadline := time.Now().Add(logWaitTimeout)
	eventTypeField := `"event_type":"` + eventType + `"`

	for time.Now().Before(deadline) {
		logs, err := dockerComposeOutput(
			context.Background(),
			composeCommandTimeout,
			composeFiles,
			"logs",
			"--no-color",
			"notifications",
		)
		if err == nil &&
			strings.Contains(logs, traceID) &&
			strings.Contains(logs, eventTypeField) &&
			strings.Contains(logs, "product event processed") {
			return
		}

		time.Sleep(logPollInterval)
	}

	logs, _ := dockerComposeOutput(
		context.Background(),
		composeCommandTimeout,
		composeFiles,
		"logs",
		"--no-color",
		"notifications",
	)
	t.Fatalf(
		"product notification log with trace=%q event_type=%q was not found before %s\nlogs:\n%s",
		traceID,
		eventType,
		logWaitTimeout,
		logs,
	)
}

func waitForNotificationStored(
	t *testing.T,
	client *http.Client,
	clickHouseURL string,
	traceID string,
	status int,
	success bool,
) {
	t.Helper()

	deadline := time.Now().Add(logWaitTimeout)
	for time.Now().Before(deadline) {
		count, err := storedNotificationCount(client, clickHouseURL, traceID, status, success)
		if err == nil && count > 0 {
			return
		}

		time.Sleep(logPollInterval)
	}

	t.Fatalf(
		"clickhouse notification row trace=%q status=%d success=%t was not found before %s",
		traceID,
		status,
		success,
		logWaitTimeout,
	)
}

func storedNotificationCount(
	client *http.Client,
	clickHouseURL string,
	traceID string,
	status int,
	success bool,
) (int, error) {
	query := fmt.Sprintf(
		"SELECT count() FROM %s WHERE trace_id = '%s' AND status = %d AND success = %s",
		clickHouseTable,
		clickHouseStringLiteral(traceID),
		status,
		strconv.FormatBool(success),
	)
	request, err := http.NewRequest(
		http.MethodPost,
		clickHouseURL+"/?database="+clickHouseDatabase,
		strings.NewReader(query),
	)
	if err != nil {
		return 0, fmt.Errorf("create clickhouse request: %w", err)
	}

	request.SetBasicAuth(clickHouseUsername, clickHousePassword)

	response, err := client.Do(request)
	if err != nil {
		return 0, fmt.Errorf("query clickhouse: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, fmt.Errorf("read clickhouse response: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("query clickhouse status %d: %s", response.StatusCode, string(body))
	}

	count, err := strconv.Atoi(strings.TrimSpace(string(body)))
	if err != nil {
		return 0, fmt.Errorf("parse clickhouse count: %w", err)
	}

	return count, nil
}

func clickHouseStringLiteral(value string) string {
	return strings.ReplaceAll(value, "'", "\\'")
}

func verifyPoisonMessageIsDeadLettered(t *testing.T, natsURL string, suffix string) {
	t.Helper()

	connection, err := nats.Connect(natsURL, nats.Timeout(natsConnectTimeout))
	if err != nil {
		t.Fatalf("nats.Connect() error = %v", err)
	}
	defer connection.Close()

	jetStream, err := connection.JetStream()
	if err != nil {
		t.Fatalf("connection.JetStream() error = %v", err)
	}

	waitForJetStream(t, jetStream, natsDLQStreamName)

	subscription, err := jetStream.PullSubscribe(
		natsDLQSubject,
		"e2e-dlq-"+suffix,
		nats.BindStream(natsDLQStreamName),
		nats.DeliverNew(),
		nats.ManualAck(),
	)
	if err != nil {
		t.Fatalf("PullSubscribe(DLQ) error = %v", err)
	}

	poisonTraceID := "e2e-poison-" + suffix
	message := nats.NewMsg(httpRequestSubject)
	message.Header.Set(traceIDHeader, poisonTraceID)
	message.Data = []byte(invalidPayload)

	_, err = jetStream.PublishMsg(message, nats.MsgId(poisonTraceID))
	if err != nil {
		t.Fatalf("PublishMsg(poison) error = %v", err)
	}

	messages, err := subscription.Fetch(1, nats.MaxWait(logWaitTimeout))
	if err != nil {
		t.Fatalf("Fetch(DLQ) error = %v", err)
	}

	if len(messages) != 1 {
		t.Fatalf("DLQ messages = %d, want 1", len(messages))
	}

	assertDeadLetterMessage(t, messages[0], poisonTraceID)
}

func waitForJetStream(t *testing.T, jetStream nats.JetStreamContext, streamName string) {
	t.Helper()

	deadline := time.Now().Add(logWaitTimeout)
	for time.Now().Before(deadline) {
		_, err := jetStream.StreamInfo(streamName)
		if err == nil {
			return
		}

		time.Sleep(logPollInterval)
	}

	t.Fatalf("jetstream stream %q did not become ready before %s", streamName, logWaitTimeout)
}

func assertDeadLetterMessage(t *testing.T, message *nats.Msg, wantTraceID string) {
	t.Helper()
	defer ackNATSMessage(t, message)

	var deadLetter deadLetterResponse
	decodeJSON(t, message.Data, &deadLetter)

	if deadLetter.Type != "products.http_request.dead_letter" {
		t.Fatalf("DLQ type = %q, want products.http_request.dead_letter", deadLetter.Type)
	}

	if deadLetter.TraceID != wantTraceID {
		t.Fatalf("DLQ trace ID = %q, want %q", deadLetter.TraceID, wantTraceID)
	}

	if deadLetter.SourceSubject != httpRequestSubject {
		t.Fatalf("DLQ source subject = %q, want %q", deadLetter.SourceSubject, httpRequestSubject)
	}

	if deadLetter.SourceStream == "" || deadLetter.SourceConsumer == "" {
		t.Fatalf("DLQ source metadata is incomplete: %#v", deadLetter)
	}

	if deadLetter.Deliveries == 0 {
		t.Fatal("DLQ deliveries = 0, want positive")
	}

	if !strings.Contains(deadLetter.Error, "invalid character") {
		t.Fatalf("DLQ error = %q, want JSON decode error", deadLetter.Error)
	}

	if deadLetter.PayloadEncoding != "base64" {
		t.Fatalf("DLQ payload encoding = %q, want base64", deadLetter.PayloadEncoding)
	}

	payload, err := base64.StdEncoding.DecodeString(deadLetter.PayloadBase64)
	if err != nil {
		t.Fatalf("base64.DecodeString(payload) error = %v", err)
	}

	if string(payload) != invalidPayload {
		t.Fatalf("DLQ payload = %q, want %q", string(payload), invalidPayload)
	}
}

func ackNATSMessage(t *testing.T, message *nats.Msg) {
	t.Helper()

	err := message.Ack()
	if err != nil {
		t.Errorf("message.Ack() error = %v", err)
	}
}

func runDockerCompose(
	t *testing.T,
	timeout time.Duration,
	composeFiles []string,
	args ...string,
) {
	t.Helper()

	output, err := dockerComposeOutput(context.Background(), timeout, composeFiles, args...)
	if err != nil {
		t.Fatalf("docker compose %s failed: %v\n%s", strings.Join(args, " "), err, output)
	}
}

func dockerComposeOutput(
	parent context.Context,
	timeout time.Duration,
	composeFiles []string,
	args ...string,
) (string, error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	commandArgs := []string{"compose", "-p", composeProjectName}
	for _, composeFile := range composeFiles {
		commandArgs = append(commandArgs, "-f", composeFile)
	}

	commandArgs = append(commandArgs, args...)

	command := exec.CommandContext(ctx, dockerBinary, commandArgs...)

	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output

	err := command.Run()
	if ctx.Err() != nil {
		return output.String(), ctx.Err()
	}

	return output.String(), err
}

func assertStatus(t *testing.T, result httpResult, want int) {
	t.Helper()

	if result.statusCode != want {
		t.Fatalf("status = %d, want %d, body=%s", result.statusCode, want, string(result.body))
	}
}

func assertTraceID(t *testing.T, result httpResult, want string) {
	t.Helper()

	if result.traceID != want {
		t.Fatalf("trace ID header = %q, want %q", result.traceID, want)
	}
}

func assertListContainsProduct(t *testing.T, response productListResponse, productID string) {
	t.Helper()

	for _, product := range response.Items {
		if product.ID == productID {
			return
		}
	}

	t.Fatalf("list response does not contain product id %q: %#v", productID, response.Items)
}

func decodeJSON(t *testing.T, data []byte, target any) {
	t.Helper()

	err := json.Unmarshal(data, target)
	if err != nil {
		t.Fatalf("json.Unmarshal() error = %v, body=%s", err, string(data))
	}
}

func readAndClose(t *testing.T, body io.ReadCloser) []byte {
	t.Helper()
	defer closeBody(t, body)

	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}

	return data
}

func closeBody(t *testing.T, body io.Closer) {
	t.Helper()

	err := body.Close()
	if err != nil {
		t.Errorf("body.Close() error = %v", err)
	}
}

# Universe Group Test

Production-oriented Go microservices test assignment with Products and Notifications services.

## What Is Inside

- `products`: Fiber HTTP API for product creation, listing and deletion.
- `notifications`: NATS JetStream consumer that stores completed Products HTTP request events in ClickHouse and logs them with zerolog.
- `deployment`: Docker Compose stack for services, infrastructure, metrics, dashboards and logs.
- `e2e`: Docker Compose based end-to-end tests for the Products -> NATS JetStream -> Notifications flow.

## Runtime Flow

1. A client calls `products` through HTTP.
2. Products validates input, stores products in PostgreSQL, caches product lists in Redis, publishes domain product events for create/delete, and publishes completed HTTP request events to NATS JetStream.
3. Notifications consumes `products.http.requests` with explicit ack and retry policy.
4. Notifications stores processed events in ClickHouse and writes structured zerolog JSON logs.
5. Vector ships zerolog container logs to VictoriaLogs.
6. Prometheus scrapes service and infrastructure metrics. Grafana is provisioned with Prometheus as a datasource and dashboards.

## Requirements

- Docker Desktop or Docker Engine with Docker Compose v2.
- Go 1.25 for local tests and local service builds.
- `make`.
- Optional local tools for development: `swag`, `sqlc`, `golangci-lint`.

Install optional Go tools:

```sh
go install github.com/swaggo/swag/cmd/swag@latest
go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest
```

## Environment Setup

Create service env files from the examples:

```sh
cp products/env.example products/.env
cp notifications/env.example notifications/.env
```

The example files are ready for local Docker Compose development. They use Compose service names such as `postgres`, `redis`, `nats` and `clickhouse`.

Local passwords in this repository are development-only defaults. Replace them for shared or production-like environments.

## Run Locally

Start the full stack:

```sh
make -C deployment up
```

Check containers:

```sh
make -C deployment ps
```

Stop containers without deleting volumes:

```sh
make -C deployment down
```

Stop and delete volumes for a clean rebuild:

```sh
make -C deployment clean
make -C deployment up
```

Rebuild one service:

```sh
make -C deployment rebuild-products
make -C deployment rebuild-notifications
```

View logs:

```sh
make -C deployment logs
make -C deployment logs SERVICE=products
```

## Local URLs And Ports

| Component | URL / Port | Credentials |
| --- | --- | --- |
| Products API | `http://localhost:8080` | none |
| Products Swagger | `http://localhost:8080/swagger/index.html` | none |
| Products health | `http://localhost:8080/health` | none |
| Grafana | `http://localhost:3001` | `admin` / `grafana-local-admin-password` |
| Prometheus | `http://127.0.0.1:9093` | none |
| VictoriaLogs | `http://localhost:9428` | `victorialogs` / `victoria-logs-local-password` |
| NATS client | `127.0.0.1:4223` | service-specific users in `deployment/nats-server.conf` |
| NATS monitoring | `http://127.0.0.1:8223` | none |
| PostgreSQL | `127.0.0.1:5432` | `products` / `products-local-db-password` |
| Redis | `127.0.0.1:6380` | `products-local-redis-password` |
| ClickHouse HTTP | `http://127.0.0.1:8123` | `notifications` / `notifications-local-clickhouse-password` |
| ClickHouse native | `127.0.0.1:9002` | `notifications` / `notifications-local-clickhouse-password` |

Products and Notifications metrics are exposed inside the Compose network on `products:9090` and `notifications:9091`; Prometheus scrapes them directly.

## Products API

Create product:

```sh
curl -i -X POST http://localhost:8080/api/v1/products \
  -H 'Content-Type: application/json' \
  -H 'X-Trace-Id: local-create-1' \
  -d '{"name":"Notebook","description":"A4 notebook for local testing","price":"12.3400"}'
```

List products:

```sh
curl -i 'http://localhost:8080/api/v1/products?limit=20&offset=0' \
  -H 'X-Trace-Id: local-list-1'
```

Delete product:

```sh
curl -i -X DELETE http://localhost:8080/api/v1/products/<product-id> \
  -H 'X-Trace-Id: local-delete-1'
```

Errors use this client-safe shape:

```json
{
  "code": "machine_readable_code",
  "message": "client safe message"
}
```

## Data And Messaging

- Product IDs are UUID v7.
- Product prices are stored as PostgreSQL `numeric(13,4)` and handled in Go with `shopspring/decimal`.
- Product list cache TTL is 5 minutes. Create/delete advances a Redis namespace version instead of scanning and deleting all list keys.
- Products publishes product lifecycle events with types `products.product.created` and `products.product.deleted`.
- Products also publishes every completed HTTP request with type `products.http_request.completed`.
- All product integration events currently use JetStream subject `products.http.requests`.
- Notifications uses explicit ack, `AckSync`, retry backoff and a real DLQ stream.
- Poison messages and final failed deliveries are published to `products.http.requests.dlq`.
- Notification records are stored in ClickHouse table `notifications.http_request_notifications`.
  HTTP completion events are stored in ClickHouse; product lifecycle events are logged by Notifications.

## Observability

- All application logs are zerolog JSON.
- `X-Trace-Id` is propagated through HTTP, NATS metadata, logs and notification storage.
- Vector collects service container logs with label `com.universe.logs=zerolog` and writes them to VictoriaLogs.
- Prometheus scrapes Products, Notifications, NATS, PostgreSQL, Redis, ClickHouse, VictoriaLogs, Vector and Grafana.
- Products exposes business metrics for create/delete operations through `products_product_operations_total{operation,result}`.
- Grafana is provisioned from `deployment/grafana/provisioning` and dashboards from `deployment/grafana/dashboards`.

## Development Commands

Products:

```sh
cd products
swag init -g main.go -d cmd/products,internal/handler --parseInternal -o docs
gofmt -w cmd internal docs
go test ./...
./scripts/coverage.sh
golangci-lint run --timeout=5m
go build ./cmd/products
rm -f products
```

Notifications:

```sh
cd notifications
gofmt -w cmd internal
go test ./...
./scripts/coverage.sh
golangci-lint run --timeout=5m
go build ./cmd/notifications
rm -f notifications
```

Deployment config validation:

```sh
docker compose -f deployment/docker-compose.yml config
```

End-to-end tests:

```sh
cd e2e
go test -tags=e2e ./...
```

The e2e test creates a separate Compose project and uses dynamic host ports for externally accessed services, so it can run while the normal local stack is up.

## Migrations And Generated Code

Products PostgreSQL migrations live in `products/migrations` and are applied by the `products-migrate` Compose service.

SQL queries live in `products/db/queries`. After query changes:

```sh
cd products
sqlc generate
```

Swagger files under `products/docs` are generated by `swag init`; do not edit them manually.

## Troubleshooting

Check rendered Compose config:

```sh
make -C deployment config
```

Check Products health:

```sh
curl -i http://localhost:8080/health
```

Check Prometheus targets:

```sh
curl -s 'http://127.0.0.1:9093/api/v1/targets?state=active'
```

Check ClickHouse notification rows:

```sh
curl -u notifications:notifications-local-clickhouse-password \
  'http://127.0.0.1:8123/?database=notifications' \
  --data-binary 'SELECT count() FROM http_request_notifications'
```

If Docker runs out of disk space, clean only unused Docker build cache first:

```sh
docker builder prune
```

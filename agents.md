# Project Agent Instructions

## Purpose

This repository is a Go microservices test assignment. Treat it as production-oriented backend code, not as a quick prototype. Keep changes small, explicit, covered by tests, and aligned with the existing architecture.

## Tech Stack

- Language: Go.
- HTTP framework: Fiber.
- Database: PostgreSQL.
- SQL generation: sqlc.
- Database migrations: Goose.
- API documentation: SwagGo annotations and generated Swagger documentation.
- Message broker: NATS JetStream.
- Logging: zerolog only.
- Architecture: microservice architecture.
- Architectural style: Clean Architecture.

## Repository Map

- `agents.md`: project instructions for Codex and other coding agents.
- `deployment/docker-compose.yml`: local deployment composition for infrastructure and services.
- `products/`: products microservice.
- `notifications/`: notifications microservice.
- `e2e/`: Docker Compose based end-to-end tests for cross-service behavior.

## Products Service Map

- `products/cmd/products/main.go`: application bootstrap, dependency wiring, zerolog setup, signal handling, graceful shutdown, and PostgreSQL pool lifecycle.
- `products/internal/domain`: framework-free domain models and parameter structs.
- `products/internal/service`: application/business logic. This layer owns validation and use cases. It depends only on domain types and interfaces.
- `products/internal/handler`: HTTP transport layer. One endpoint handler per file. DTOs live in `dto.go`; shared helper code lives in `common.go`.
- `products/internal/server`: Fiber app wiring, middleware, health route, Swagger route, API route grouping, HTTP timeouts, and request logging.
- `products/internal/logging`: context helpers for request-scoped logger and trace ID.
- `products/internal/events`: integration event contracts published by the products service.
- `products/internal/messaging/nats`: NATS JetStream publisher adapter.
- `products/internal/clienterror`: client-safe error model and HTTP status mapping. Only these errors should be returned to clients.
- `products/internal/config`: environment-based runtime configuration.
- `products/internal/database`: PostgreSQL pool creation and connection checks.
- `products/internal/repository/postgres`: PostgreSQL repository adapter that calls sqlc-generated methods.
- `products/internal/storage/postgres/sqlc`: generated sqlc code only. Do not edit manually.
- `products/internal/uuidv7`: UUID v7 generation.
- `products/db/queries`: sqlc query files. All SQL queries must be defined here.
- `products/migrations`: Goose migrations.
- `products/docs`: generated SwagGo/Swagger files. Do not edit manually.
- `products/Dockerfile`: service container build.
- `products/.golangci.yml`: service lint configuration.
- `products/sqlc.yaml`: sqlc configuration.
- `products/.env`: local runtime environment for the products service.
- `products/env.example`: example environment for the products service.
- `products/scripts/coverage.sh`: unit coverage gate for products packages that are meaningful to unit-test.

## Notifications Service Map

- `notifications/cmd/notifications/main.go`: application bootstrap, dependency wiring, zerolog setup, signal handling, NATS consumer lifecycle, and graceful stop.
- `notifications/internal/config`: environment-based runtime configuration.
- `notifications/internal/events`: integration event contracts consumed by notifications.
- `notifications/internal/messaging/nats`: NATS JetStream durable consumer adapter with explicit ack and retry policy.
- `notifications/internal/service`: notification application logic. For now it logs notification events to stdout.
- `notifications/internal/uuidv7`: UUID v7 generation helper for future notification IDs.
- `notifications/Dockerfile`: service container build.
- `notifications/.golangci.yml`: service lint configuration.
- `notifications/.env`: local runtime environment for the notifications service.
- `notifications/env.example`: example environment for the notifications service.
- `notifications/scripts/coverage.sh`: unit coverage gate for notifications packages that are meaningful to unit-test.

## End-to-End Test Map

- `e2e/products_notifications_e2e_test.go`: starts the Docker Compose stack, exercises create/list/delete/error product flows, and verifies that notifications receives and logs every event with trace ID, status, and success flag.

## Products API

- `POST /api/v1/products`: create product.
- `DELETE /api/v1/products/{id}`: delete product.
- `GET /api/v1/products?limit=&offset=`: list products with pagination.
- `GET /health`: health check.
- `GET /swagger/index.html`: Swagger UI.

## Integration Events

- Products publishes every completed HTTP request to JetStream subject `products.http.requests`.
- The event type is `products.http_request.completed`.
- Events must include trace ID, service name, method, path, route, status, success flag, duration, IP, user agent, optional error, and occurrence time.
- Products publisher must wait for JetStream publish acknowledgement.
- Notifications consumes `products.http.requests` through a durable pull consumer.
- Notifications must use explicit ack and `AckSync` after an event is logged successfully.
- Notifications retry policy must be configured through JetStream consumer settings: `AckWait`, `MaxDeliver`, and backoff.
- Notifications must configure a real JetStream dead-letter queue stream and subject.
- Poison messages that cannot be decoded or have an unsupported event type must be written to DLQ before they are terminated.
- Events that fail processing must be retried until `MaxDeliver`; after the final delivery they must be written to DLQ and only then acknowledged out of the main consumer.
- DLQ payloads must include the original payload, trace ID when available, source subject/stream/consumer metadata, delivery count, and failure reason.

## Products Data Model Rules

- Product IDs must be UUID v7.
- Product names must be unique at the database level and checked at the service level before insert.
- Product `updated_at` must be maintained by a database trigger, not by application update logic.
- Keep the created-at pagination index unless a new requirement explicitly changes pagination behavior.
- Schema changes must be made through Goose migrations.
- If migrations have not been applied yet, update the existing migration when requested instead of creating unnecessary follow-up migrations.

## Architecture Guidelines

- All code must strictly follow the Google style guide for Go.
- All services must follow Clean Architecture principles with clear separation between transport, application/business logic, domain, and infrastructure layers.
- Do not create feature buckets such as `internal/product/handler`, `internal/product/service`, or `internal/product/postgres`. Keep packages separated by architectural role.
- Build services around clear interfaces so dependencies can be mocked in tests.
- Keep business logic behind interfaces instead of coupling it directly to Fiber, PostgreSQL, NATS JetStream, or other infrastructure implementations.
- Keep HTTP handlers thin: request parsing, request validation that belongs to transport, response mapping, and delegation to service interfaces.
- Keep service validation and business rules in `internal/service`.
- Keep database access isolated behind repository interfaces and sqlc-generated code.
- Prefer dependency injection through constructors.
- Do not introduce global mutable state.

## SQL and Migrations

- All SQL queries must be defined and generated only through sqlc. Do not write ad hoc SQL outside sqlc query files.
- Application code must call repository interfaces, not raw SQL.
- Repository implementations may call only sqlc-generated query methods.
- After changing files in `products/db/queries`, run `sqlc generate` from `products/`.
- Database schema changes must be implemented through Goose migrations in `products/migrations`.
- Migration SQL should include database-level constraints for important invariants.

## Logging and Traceability

- Use only zerolog for application logging. Do not use the standard library `log` package for service logs.
- Application logs must be JSON production logs with timestamp, caller, service name, and request trace ID when available.
- The products service must use `service=products` in structured logs.
- HTTP services must propagate the canonical `X-Trace-Id` header.
- If `X-Trace-Id` is absent, middleware must generate a new UUID v7 trace ID.
- The trace ID must be returned to the client in the `X-Trace-Id` response header.
- The trace ID must be stored in request context and added to request-scoped loggers.
- HTTP access logs must include at least: `trace_id`, `method`, `path`, `route`, `status`, `duration`, `ip`, and `user_agent`.
- NATS publishers/consumers must propagate trace ID in message metadata so logs can be correlated across microservices.

## Error Handling

- Never return raw internal errors to clients.
- Client responses must use `internal/clienterror` and the standard error body shape:

```json
{
  "code": "machine_readable_code",
  "message": "client safe message"
}
```

- Unknown errors must map to `internal_error`.
- Service-layer sentinel errors must be mapped explicitly in handlers.
- Wrap internal errors with context using `%w`.

## Graceful Shutdown

- Services must handle `SIGINT` and `SIGTERM`.
- HTTP shutdown must stop accepting new requests and wait for in-flight responses with a bounded timeout.
- The service must wait until the Fiber listener goroutine exits.
- PostgreSQL pools and other infrastructure resources must be closed only after HTTP shutdown completes.
- Fiber must have non-zero read, write, and idle timeouts so shutdown cannot hang indefinitely on keep-alive connections.

## Environment and Deployment

- Each microservice must own its own `.env` and `env.example` files inside the microservice directory.
- Do not place service-specific env files in the repository root.
- `deployment/docker-compose.yml` wires services together and should reference each service env file explicitly.
- Dockerfiles must live inside their microservice directories.
- For the products service, local compose uses `products/.env`.
- For the notifications service, local compose uses `notifications/.env`.
- NATS JetStream must run with persistent storage in Docker Compose.

## Testing Requirements

- Minimum test coverage: 80%.
- Use each service `scripts/coverage.sh` as the authoritative unit coverage gate. Generated code, `cmd` bootstraps, and infrastructure adapters that require real external services may be excluded from the unit coverage denominator, but their behavior must be covered by integration or e2e tests where practical.
- New business logic must include unit tests.
- External dependencies such as repositories, NATS clients, and service clients should be mocked through interfaces.
- Tests should cover success paths, validation errors, and meaningful failure paths.
- Prefer package-external tests (`package name_test`) where practical.
- Keep tests deterministic. Do not depend on real time, real network, or real databases unless the test is explicitly an integration test.
- End-to-end tests must cover the cross-service path `products -> NATS JetStream -> notifications`.
- End-to-end tests must verify trace ID propagation and notification logging for successful and failed HTTP requests.
- E2E tests live behind the `e2e` build tag and are run explicitly from `e2e/`.

## Linting Requirements

- Run golangci-lint after each development iteration.
- If golangci-lint reports issues, fix all lint errors before finishing the iteration.
- The service lint config enables all supported linters except explicitly deprecated ones.
- Magic numbers and repeated strings must be extracted into named constants when the linters require it or when the value has semantic meaning.
- Avoid `nolint`. If unavoidable, keep it tightly scoped and explain why.

## Documentation Requirements

- Public HTTP endpoints must include SwagGo-compatible annotations.
- Keep Swagger annotations in sync with handler behavior, request models, response models, and error responses.
- Generated Swagger files under `products/docs` must be regenerated, not edited manually.

## Required Commands After Each Development Iteration

Run these from `products/` after products changes:

```sh
swag init -g main.go -d cmd/products,internal/handler --parseInternal -o docs
gofmt -w cmd internal docs
go test ./...
./scripts/coverage.sh
golangci-lint run --timeout=5m
go build ./cmd/products
```

Run these from `notifications/` after notifications changes:

```sh
gofmt -w cmd internal
go test ./...
./scripts/coverage.sh
golangci-lint run --timeout=5m
go build ./cmd/notifications
```

When SQL queries changed, also run:

```sh
sqlc generate
```

When deployment files or env paths changed, run from the repository root:

```sh
docker compose -f deployment/docker-compose.yml config
```

Run e2e tests from `e2e/` when cross-service behavior changes:

```sh
go test -tags=e2e ./...
```

Remove local build artifacts after `go build` if they are created in the service directory.

// Package clickhouse contains ClickHouse repository adapters.
package clickhouse

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/config"
	"github.com/godvlpr/universe-group-test/notifications/internal/events"
)

const (
	maxUInt16Status              = 65535
	minUInt16Status              = 0
	insertHTTPRequestQueryFormat = `
INSERT INTO %s.%s
(
	id,
	event_type,
	trace_id,
	source_service,
	method,
	path,
	route,
	status,
	success,
	duration_ms,
	ip,
	user_agent,
	error,
	occurred_at,
	stored_at
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`
)

var errStatusOutOfRange = errors.New("http status is outside clickhouse UInt16 range")

// Repository stores notification events in ClickHouse.
type Repository struct {
	connection   *sql.DB
	database     string
	table        string
	queryTimeout time.Duration
}

// New creates a ClickHouse repository.
func New(connection *sql.DB, clickHouseConfig config.ClickHouseConfig) Repository {
	return Repository{
		connection:   connection,
		database:     quoteIdentifier(clickHouseConfig.Database),
		table:        quoteIdentifier(clickHouseConfig.HTTPRequestTable),
		queryTimeout: clickHouseConfig.QueryTimeout,
	}
}

// StoreHTTPRequestCompleted stores a processed HTTP request notification event.
func (r Repository) StoreHTTPRequestCompleted(
	ctx context.Context,
	event events.HTTPRequestCompleted,
) error {
	ctx, cancel := context.WithTimeout(ctx, r.queryTimeout)
	defer cancel()

	status, err := clickHouseStatus(event.Status)
	if err != nil {
		return err
	}

	_, err = r.connection.ExecContext(
		ctx,
		fmt.Sprintf(insertHTTPRequestQueryFormat, r.database, r.table),
		event.ID,
		event.Type,
		event.TraceID,
		event.Service,
		event.Method,
		event.Path,
		event.Route,
		status,
		event.Success,
		event.DurationMS,
		event.IP,
		event.UserAgent,
		event.Error,
		event.OccurredAt.UTC(),
		time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("send clickhouse http request insert: %w", err)
	}

	return nil
}

func quoteIdentifier(identifier string) string {
	return "`" + identifier + "`"
}

func clickHouseStatus(status int) (uint16, error) {
	if status < minUInt16Status || status > maxUInt16Status {
		return 0, fmt.Errorf("%w: %d", errStatusOutOfRange, status)
	}

	return uint16(status), nil
}

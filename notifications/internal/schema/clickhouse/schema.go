// Package clickhouse owns ClickHouse schema initialization.
package clickhouse

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/godvlpr/universe-group-test/notifications/internal/config"
)

const (
	createDatabaseQueryFormat = "CREATE DATABASE IF NOT EXISTS %s"
	createTableQueryFormat    = `
CREATE TABLE IF NOT EXISTS %s.%s
(
	id String,
	event_type LowCardinality(String),
	trace_id String,
	source_service LowCardinality(String),
	method LowCardinality(String),
	path String,
	route String,
	status UInt16,
	success Bool,
	duration_ms Int64,
	ip String,
	user_agent String,
	error String,
	occurred_at DateTime64(3, 'UTC'),
	stored_at DateTime64(3, 'UTC')
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(occurred_at)
ORDER BY (occurred_at, trace_id, id)
`
)

// Migrator initializes ClickHouse schema objects.
type Migrator struct {
	connection   *sql.DB
	database     string
	table        string
	queryTimeout time.Duration
}

// NewMigrator creates a ClickHouse schema migrator.
func NewMigrator(connection *sql.DB, clickHouseConfig config.ClickHouseConfig) Migrator {
	return Migrator{
		connection:   connection,
		database:     quoteIdentifier(clickHouseConfig.Database),
		table:        quoteIdentifier(clickHouseConfig.HTTPRequestTable),
		queryTimeout: clickHouseConfig.QueryTimeout,
	}
}

// Ensure creates required ClickHouse database objects when absent.
func (m Migrator) Ensure(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, m.queryTimeout)
	defer cancel()

	_, err := m.connection.ExecContext(ctx, fmt.Sprintf(createDatabaseQueryFormat, m.database))
	if err != nil {
		return fmt.Errorf("create clickhouse database: %w", err)
	}

	_, err = m.connection.ExecContext(ctx, fmt.Sprintf(createTableQueryFormat, m.database, m.table))
	if err != nil {
		return fmt.Errorf("create clickhouse http request table: %w", err)
	}

	return nil
}

func quoteIdentifier(identifier string) string {
	return "`" + identifier + "`"
}

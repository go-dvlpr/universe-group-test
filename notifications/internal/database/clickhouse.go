// Package database contains database connection helpers.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	clickhousego "github.com/ClickHouse/clickhouse-go/v2"
	"github.com/godvlpr/universe-group-test/notifications/internal/config"
)

const pingClickHouseErrorFormat = "ping clickhouse: %w"

// NewClickHouseConnection opens and verifies a ClickHouse connection.
func NewClickHouseConnection(
	ctx context.Context,
	clickHouseConfig config.ClickHouseConfig,
) (*sql.DB, error) {
	options := new(clickhousego.Options)
	options.Addr = clickHouseConfig.Addresses
	options.Auth = clickhousego.Auth{
		Database: clickHouseConfig.Database,
		Username: clickHouseConfig.Username,
		Password: clickHouseConfig.Password,
	}
	options.Compression = new(clickhousego.Compression)
	options.Compression.Method = clickhousego.CompressionLZ4
	options.DialTimeout = clickHouseConfig.DialTimeout

	connection := clickhousego.OpenDB(options)

	err := connection.PingContext(ctx)
	if err != nil {
		closeErr := connection.Close()
		if closeErr != nil {
			return nil, errors.Join(
				fmt.Errorf(pingClickHouseErrorFormat, err),
				fmt.Errorf("close clickhouse connection: %w", closeErr),
			)
		}

		return nil, fmt.Errorf(pingClickHouseErrorFormat, err)
	}

	return connection, nil
}

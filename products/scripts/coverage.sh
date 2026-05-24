#!/bin/sh
set -eu

threshold="80.0"
coverage_file="${COVERAGE_FILE:-coverage.out}"

packages=$(go list ./... | grep -Ev '/(cmd/products|docs|internal/app|internal/database|internal/messaging/nats|internal/repository/postgres|internal/storage/postgres/sqlc)$')

go test ${packages} -coverprofile="${coverage_file}"

coverage=$(go tool cover -func="${coverage_file}" | awk '/^total:/ { sub(/%/, "", $3); print $3 }')

if ! awk -v coverage="${coverage}" -v threshold="${threshold}" 'BEGIN { exit !(coverage + 0 >= threshold + 0) }'; then
	printf 'unit coverage %s%% is below required %s%%\n' "${coverage}" "${threshold}"
	exit 1
fi

printf 'unit coverage: %s%%\n' "${coverage}"

set dotenv-load
set shell := ["bash", "-euo", "pipefail", "-c"]

[private]
default:
    @just --list

[private]
check-env:
    #!/usr/bin/env bash
    set -euo pipefail
    if [[ ! -f .env ]]; then
        echo ".env is missing: run 'cp .env.example .env'" >&2
        exit 1
    fi

[group('stack')]
up: check-env
    docker compose up -d --wait

[group('stack')]
down: check-env
    docker compose down

[group('app')]
build:
    go build -trimpath -o bin/nofreelunch ./cmd/nofreelunch

[group('app')]
run: migrate
    go run ./cmd/nofreelunch

[group('app')]
openapi:
    go run ./cmd/nofreelunch openapi

[group('app')]
image:
    docker build -f build/Dockerfile -t nofreelunch:dev .

[group('checks')]
test pkgs="./...":
    go test -race -count=1 {{ pkgs }}

[group('checks')]
test-short pkgs="./...":
    go test -short -race -count=1 {{ pkgs }}

[group('checks')]
lint pkgs="./...":
    golangci-lint run {{ pkgs }}

[group('checks')]
fmt:
    golangci-lint fmt

[group('checks')]
chart:
    helm repo add bjw-s https://bjw-s-labs.github.io/helm-charts/ --force-update
    helm dependency build deploy/chart
    helm lint deploy/chart
    helm template ci deploy/chart --set ingress.main.enabled=true > /dev/null

[group('database')]
migrate: check-env
    go run ./cmd/nofreelunch migrate

[group('database')]
migrate-down: (_migrate "down")

[group('database')]
migrate-status: (_migrate "status")

[private]
_migrate action: check-env
    #!/usr/bin/env bash
    set -euo pipefail
    goose_version="$(go list -m -f '{{{{.Version}}' github.com/pressly/goose/v3)"
    export PGHOST="${POSTGRES_HOST}" PGPORT="${POSTGRES_PORT}" PGUSER="${POSTGRES_USER}"
    export PGPASSWORD="${POSTGRES_PASSWORD}" PGDATABASE="${POSTGRES_DB}" PGSSLMODE="${POSTGRES_SSLMODE:-require}"
    go run "github.com/pressly/goose/v3/cmd/goose@${goose_version}" \
        -dir internal/postgres/migrations postgres "" {{ action }}

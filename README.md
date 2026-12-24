# NoFreeLunch

Billing application for one company: products and stock, orders, invoices and payments.

The work is tracked in the [issues](https://github.com/Orfeo42/NoFreeLunch/issues), in build order. At this stage only the base of the application exists.

## Prerequisites

- Go 1.27.5
- Docker with Compose
- [just](https://github.com/casey/just)
- [golangci-lint](https://golangci-lint.run) 2.16.0
- [Helm](https://helm.sh), only for `just chart`

## Setup

```sh
cp .env.example .env
just up
just run
```

`just up` starts PostgreSQL. `just run` applies the pending migrations, then serves the application.

## Check that it runs

| Command | Expected result |
| --- | --- |
| `curl -i http://localhost:8101/healthz` | 200, the process is up |
| `curl -i http://localhost:8101/readyz` | 200, the database is reachable (503 otherwise) |
| `curl -i http://localhost:8100/api/v1/version` | 200, the version (`dev` locally) |

The ports are the ones set in `.env.example`.

The health port must not be exposed publicly.

## Environment variables

| Variable | Required | Default | Meaning |
| --- | --- | --- | --- |
| `HTTP_PORT` | no | `8080` | Port of the API, under `/api/v1` |
| `HEALTH_PORT` | no | `8081` | Port of `/healthz` and `/readyz` |
| `APP_VERSION` | no | `dev` | Version returned by the API |
| `POSTGRES_HOST` | yes | | Database host |
| `POSTGRES_PORT` | yes | | Database port |
| `POSTGRES_USER` | yes | | Database user |
| `POSTGRES_PASSWORD` | yes | | Database password |
| `POSTGRES_DB` | yes | | Database name |
| `POSTGRES_SSLMODE` | no | `require` | TLS mode of the database connection |

## Commands

The binary takes one optional argument:

- none or `serve`: serves the application, and exits with an error when the database has pending migrations
- `migrate`: waits up to 2 minutes for the database, applies the pending migrations and exits (0 on success, 1 on failure); it needs only the `POSTGRES_*` variables
- `openapi`: prints the OpenAPI document as YAML, without any environment

## Recipes

| Recipe | What it does |
| --- | --- |
| `just up` | Starts PostgreSQL and waits until it is healthy |
| `just down` | Stops it, the data volume is kept |
| `just build` | Builds `bin/nofreelunch` |
| `just run` | Applies the pending migrations, then runs the application |
| `just openapi` | Prints the OpenAPI document |
| `just image` | Builds the container image `nofreelunch:dev` |
| `just test [pkgs]` | All tests with the race detector, database tests included (needs Docker) |
| `just test-short [pkgs]` | Tests without the database tests |
| `just lint [pkgs]` | Runs the linters |
| `just fmt` | Formats the code |
| `just chart` | Builds the chart dependencies, lints and renders the chart |
| `just migrate` | Applies the pending migrations |
| `just migrate-down` | Reverts the last migration |
| `just migrate-status` | Shows the state of the migrations |

## Migrations

Migrations are [goose](https://github.com/pressly/goose) SQL files in `internal/postgres/migrations`. The `migrate` argument of the binary applies the pending ones, also when several instances run it at once. The application does not apply them when it serves. `just migrate` runs that argument; `just migrate-down` and `just migrate-status` use goose and are for development.

To add one, create a file in that directory with the next number as prefix, for example `00002_add_something.sql`:

```sql
-- +goose Up
CREATE TABLE IF NOT EXISTS something (id bigint PRIMARY KEY);

-- +goose Down
DROP TABLE IF EXISTS something;
```

Both directions must be idempotent.

## Deploy

The chart in `deploy/chart` runs:

- the application: one replica, replaced with the `Recreate` strategy, so an old version never runs against a newer schema
- PostgreSQL 19.0 as a StatefulSet with a 2Gi volume

An init container runs `migrate` with the same image as the application. The application starts only after it succeeds.

The cluster must provide:

- a namespace for the release
- in that namespace, the Secret `nofreelunch-secrets` with the key `db-password`
- an Ingress controller, only if the Ingress is enabled with `ingress.main.enabled=true`; set `host` to the host name. The annotations and class are for Traefik.

The health port is in no Service. The application has no login yet, so access to it must be restricted.

The database volume is kept on uninstall. The chart makes no backups.

After the first release the GHCR packages (image and chart) must be public, or the cluster needs pull credentials.

## Release

1. Merge the changes into `main`.
2. Publish a GitHub release with a `vX.Y.Z` tag on a commit of `main`.

The publish workflow runs the CI checks, then pushes the image `ghcr.io/orfeo42/nofreelunch:X.Y.Z` (linux/amd64) and then the chart `oci://ghcr.io/orfeo42/charts/nofreelunch` version `X.Y.Z`. No `latest` tag is pushed. The chart uses the image tag equal to its version unless `image.tag` is set.

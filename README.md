# NoFreeLunch

Billing application for one company: products and stock, orders, invoices and payments.

The work is tracked in the [issues](https://github.com/Orfeo42/NoFreeLunch/issues), in build order.

## Prerequisites

- Go 1.27.5
- Node 26
- Docker with Compose
- [just](https://github.com/casey/just)
- [golangci-lint](https://golangci-lint.run) 2.16.0
- [Helm](https://helm.sh), only for `just chart` and the kind recipes
- [kind](https://kind.sigs.k8s.io), `kubectl` and `openssl`, only for the kind recipes

## Setup

```sh
cp .env.example .env
just up
just run
```

`just up` starts PostgreSQL and [Garage](https://garagehq.deuxfleurs.fr), the S3 object storage of the images. Garage creates its layout, and the key and bucket of the `S3_*` variables, when it starts. A `.env` made before the `S3_*` and `GARAGE_*` variables needs them copied from `.env.example`. `just run` applies the pending migrations, then serves the application. With `WEB_DIR` unset, as in `.env.example`, only the API is served.

## Web interface

The interface is the React and Vite project in `web/`. Install its dependencies once with `just web-install`, then run these in two terminals:

```sh
just run
```

```sh
just web-dev
```

Open <http://localhost:5173>. Requests to `/api` are forwarded to the application on <http://localhost:8100>, or to the address in `API_URL`. In development only, <http://localhost:5173/dev/components> shows an overview of the components.

The interface is in Italian or English, following the first language of the device; any other first language gets Italian. The API answers errors with a code and no translated text, and the interface turns the code into a message.

`api/openapi.yaml` and `web/src/api/schema.d.ts` are generated and committed. After a change to the API run `just generate`; CI fails when they are out of date.

The container image contains the built interface and the application serves it.

## Check that it runs

| Command | Expected result |
| --- | --- |
| `curl -i http://localhost:8101/healthz` | 200, the process is up |
| `curl -i http://localhost:8101/readyz` | 200, the database answers and a connection is free within 2 seconds (503 otherwise) |
| `curl -i http://localhost:8100/api/v1/version` | 200, the version (`dev` locally) |

The ports are the ones set in `.env.example`.

The health port must not be exposed publicly.

## Environment variables

| Variable | Required | Default | Meaning |
| --- | --- | --- | --- |
| `HTTP_PORT` | no | `8080` | Port of the API, under `/api/v1`, and of the interface when `WEB_DIR` is set |
| `HEALTH_PORT` | no | `8081` | Port of `/healthz` and `/readyz` |
| `APP_VERSION` | no | `dev` | Version returned by the API |
| `WEB_DIR` | no | | Directory of the built interface; without it only the API is served. The image sets `/srv/web` |
| `POSTGRES_HOST` | yes | | Database host |
| `POSTGRES_PORT` | yes | | Database port |
| `POSTGRES_USER` | yes | | Database user |
| `POSTGRES_PASSWORD` | yes | | Database password |
| `POSTGRES_DB` | yes | | Database name |
| `POSTGRES_SSLMODE` | no | `require` | TLS mode of the database connection |
| `POSTGRES_MAX_CONNECTIONS` | no | `20` | Most database connections one instance opens, at least 1; idle ones are closed after 5 minutes |
| `S3_HOST` | yes | | Object storage host, reached over plain HTTP with path-style addresses |
| `S3_PORT` | yes | | Object storage port |
| `S3_REGION` | yes | | Object storage region |
| `S3_ACCESS_KEY_ID` | yes | | Access key of the object storage |
| `S3_SECRET_ACCESS_KEY` | yes | | Secret of the access key |
| `S3_BUCKET` | yes | | Bucket of the images |

`GARAGE_RPC_SECRET` is read by Garage in the compose stack, not by the application. The values in `.env.example` are for local use only.

## Images

The company logo is stored in the object storage; the database keeps its key, type and checksum. The browser never talks to the storage, the application reads and writes the images. Without a reachable storage the application still starts and works, and only the logo fails.

Images are not in a database backup: back up the bucket separately. The application never deletes images, so replaced and removed logos stay in the bucket.

## Commands

The binary takes one optional argument:

- none or `serve`: serves the application, and exits with an error when the database has pending migrations
- `migrate`: waits up to 2 minutes for the database, applies the pending migrations and exits (0 on success, 1 on failure); it needs only the `POSTGRES_*` variables, not the `S3_*` ones
- `openapi`: prints the OpenAPI document as YAML, without any environment
- `import [--confirm]`: imports the bookkeeping spreadsheet read from standard input, see [Import](#import); it needs only the `POSTGRES_*` variables

## Recipes

| Recipe | What it does |
| --- | --- |
| `just up` | Starts PostgreSQL and Garage and waits until they are healthy and the bucket exists |
| `just down` | Stops them, the data volumes are kept |
| `just build` | Builds `bin/nofreelunch` |
| `just run` | Applies the pending migrations, then runs the application |
| `just openapi` | Prints the OpenAPI document |
| `just import <file> [--confirm]` | Reports on, or imports, the bookkeeping spreadsheet; a relative path starts from the repository root |
| `just image` | Builds the container image `nofreelunch:dev` |
| `just generate` | Writes `api/openapi.yaml` and the TypeScript types of the API |
| `just web-install` | Installs the interface dependencies from the lock file |
| `just web-dev` | Runs the interface development server on port 5173 |
| `just web-check` | Type check, lint, tests and build of the interface |
| `just web-fmt` | Formats the interface code |
| `just test [pkgs]` | All Go tests with the race detector, database tests included (needs Docker) |
| `just test-short [pkgs]` | Go tests without the database tests |
| `just lint [pkgs]` | Runs the Go linters |
| `just fmt` | Formats the Go code |
| `just chart` | Builds the chart dependencies, lints and renders the chart |
| `just migrate` | Applies the pending migrations |
| `just migrate-down` | Reverts the last migration |
| `just migrate-status` | Shows the state of the migrations |

## Import

A one-time import of customers, invoices, credit notes, payments and cash receipts from the bookkeeping spreadsheet: the visible sheets named by a year from 2000 to the current one, and the sheet `Totale per Cliente`. The report names the other sheets. Without `--confirm` it only prints the report and writes nothing. With `--confirm` it writes everything in one transaction, and a second import is refused. The database must be migrated.

```sh
just import path/to/file.xlsx
just import path/to/file.xlsx --confirm
```

On the cluster, check the current context with `kubectl config current-context`, then send the file over standard input:

```sh
kubectl -n nofreelunch exec -i deployment/nofreelunch-app -c app -- /usr/local/bin/nofreelunch import < file.xlsx
kubectl -n nofreelunch exec -i deployment/nofreelunch-app -c app -- /usr/local/bin/nofreelunch import --confirm < file.xlsx
```

The command runs in the container of the application and shares its memory limit. An invented file of 56,000 rows used about 170 MiB of it, the running application included.

Once imported, do not go back to a release from before the import: it cannot read documents without a due date.

A release from before the numberings refuses to import a file that needs a prefix missing from the `numberings` table, for example `ter`. It writes nothing in that case.

## Migrations

Migrations are [goose](https://github.com/pressly/goose) SQL files in `internal/postgres/migrations`. The `migrate` argument of the binary applies the pending ones, also when several instances run it at once. The application does not apply them when it serves. `just migrate` runs that argument; `just migrate-down` and `just migrate-status` use goose and are for development.

To add one, create a file in that directory with the next number as prefix, for example `00042_add_something.sql`:

```sql
-- +goose Up
CREATE TABLE IF NOT EXISTS something (id bigint PRIMARY KEY);

-- +goose Down
DROP TABLE IF EXISTS something;
```

Both directions must be idempotent.

## Settings

Settings change how the application behaves without a restart. They are defined in `internal/settings/definition.go` and edited on the settings page. The database stores only the values that differ from the default, and a history of the changes.

To add one, add its key and definition there, run `just generate`, then add its texts to `web/src/i18n/it.ts` and `web/src/i18n/en.ts`: `just web-check` fails until they exist. Passwords, keys and connection details are environment variables, not settings.

## VAT rates and payment terms

VAT rates and payment terms are two lists edited on the settings page. Each has one default, which cannot be archived. Only a database whose VAT rates were all archived when the default was introduced has no default rate until one is chosen. Archived entries stay on the records that already use them. A customer without a payment term gets the default one when a due date is proposed. A payment term can be end of month: 30 days then count as one calendar month and the invoice is due on the last day of the month reached, so the days must be a multiple of 30.

## Deploy

The chart in `deploy/chart` runs:

- the application: one replica, replaced with the `Recreate` strategy, so during an upgrade the old and the new version never run together
- PostgreSQL 19.0 as a StatefulSet with a 2Gi volume

An init container runs `migrate` with the same image as the application. The application starts only after it succeeds.

A rollback does not revert migrations: the older version then runs on the newer schema. Keep every migration compatible with the previous release.

The cluster must provide:

- a namespace for the release
- in that namespace, the Secret `nofreelunch-secrets` with the keys `db-password`, `s3-access-key-id` and `s3-secret-access-key`
- an S3 object storage (Garage) with a bucket and a key that can read and write it; the chart values `s3.host`, `s3.port`, `s3.region` and `s3.bucket` point to it, by default `garage.garage.svc.cluster.local:3900`, region `garage`, bucket `nofreelunch-images`
- network access from the application pod to Garage on port 3900
- a default StorageClass, or set `persistence.pgdata.storageClass`
- an Ingress controller, only if the Ingress is enabled with `ingress.main.enabled=true`; set `host` to the host name. The annotations and class are for Traefik.
- a login proxy is optional. If there is one, it must answer 401, not a redirect, on `/api/` when the session has ended (oauth2-proxy: `api-route: ^/api/`), and serve `/oauth2/auth` on the host of the application

The health port is in no Service. The application has no login yet, so access to it must be restricted.

The database volume is kept on uninstall. The chart makes no backups.

After the first release the GHCR packages (image and chart) must be public, or the cluster needs pull credentials.

### Database roles

The application connects as `nofreelunch`, which is not a superuser, cannot create roles or databases, and owns only its own database.

The `postgres` superuser has no password, so it cannot log in from another pod. From inside the PostgreSQL pod it needs none, through the local socket or the loopback address: whoever may `exec` or `port-forward` into that pod is a superuser. The commands below assume that the release and the namespace are both named `nofreelunch`. They act on the current `kubectl` context, so check it first with `kubectl config current-context`:

```sh
kubectl -n nofreelunch exec -it nofreelunch-postgres-0 -- psql -U postgres -d postgres
```

The role and the database are created by `deploy/chart/files/create-app-role.sql`, only when the database volume is first initialised. If that first initialisation fails, PostgreSQL skips it at the next start: delete the volume, which holds no data yet, and install again.

Changing the Secret later does not change the password of the role. To change it:

1. Change `db-password` in the Secret `nofreelunch-secrets`.
2. Restart PostgreSQL, so that it sees the new value:

   ```sh
   kubectl -n nofreelunch rollout restart statefulset nofreelunch-postgres
   kubectl -n nofreelunch rollout status statefulset nofreelunch-postgres
   ```

3. Set the new password on the role, reading it from the mounted Secret:

   ```sh
   kubectl -n nofreelunch exec -i nofreelunch-postgres-0 -- psql -U postgres -d postgres -v ON_ERROR_STOP=1 <<'SQL'
   \set app_password `cat /secrets/db-password`
   ALTER ROLE nofreelunch PASSWORD :'app_password';
   SQL
   ```

4. Restart the application:

   ```sh
   kubectl -n nofreelunch rollout restart deployment nofreelunch-app
   ```

## Test the chart locally

A local [kind](https://kind.sigs.k8s.io) cluster named `nofreelunch`, with its own kubeconfig so the current `kubectl` context does not change:

| Recipe | What it does |
| --- | --- |
| `just kind-up` | Creates the cluster if it is missing |
| `just kind-deploy` | Builds the image, loads it, and installs or upgrades the chart |
| `just kind-down` | Deletes the cluster and its data |

`just kind-deploy` creates the Secret with random values the first time, and adds the two object storage keys to a Secret that lacks them. There is no Garage in the kind cluster, so images do not work there.

To use `kubectl` or `helm` on this cluster, set its kubeconfig in that shell:

```sh
export KUBECONFIG=~/.kube/kind-nofreelunch.yaml
kubectl -n nofreelunch get pods
```

## Release

1. Merge the changes into `main`.
2. Publish a GitHub release with a `vX.Y.Z` tag on a commit of `main`.

The publish workflow runs the CI checks, then pushes the image `ghcr.io/orfeo42/nofreelunch:X.Y.Z` (linux/amd64) and then the chart `oci://ghcr.io/orfeo42/charts/nofreelunch` version `X.Y.Z`. No `latest` tag is pushed. The chart uses the image tag equal to its version unless `image.tag` is set.

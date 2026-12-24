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
up: check-env && garage-bootstrap
    docker compose up -d --wait

[group('stack')]
down: check-env
    docker compose down

[private]
garage-bootstrap: check-env
    #!/usr/bin/env bash
    set -euo pipefail
    access_key_id="${S3_ACCESS_KEY_ID:?}"
    secret_access_key="${S3_SECRET_ACCESS_KEY:?}"
    bucket="${S3_BUCKET:?}"
    garage=(docker compose exec -T garage /garage)
    layout="$("${garage[@]}" layout show)"
    if [[ "${layout}" == *"Current cluster layout version: 0"* ]]; then
        node_id="$("${garage[@]}" node id -q)"
        "${garage[@]}" layout assign -z dev -c 1G "${node_id}"
        "${garage[@]}" layout apply --version 1
    fi
    if ! "${garage[@]}" key info "${access_key_id}" >/dev/null 2>&1; then
        "${garage[@]}" key import --yes -n "${bucket}-key" "${access_key_id}" "${secret_access_key}" >/dev/null
    fi
    if ! "${garage[@]}" bucket info "${bucket}" >/dev/null 2>&1; then
        "${garage[@]}" bucket create "${bucket}"
    fi
    "${garage[@]}" bucket allow --read --write "${bucket}" --key "${access_key_id}"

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

[group('app')]
generate:
    #!/usr/bin/env bash
    set -euo pipefail
    spec="api/openapi.yaml"
    mkdir -p api
    tmp="$(mktemp "${spec}.XXXXXX")"
    trap 'rm -f "${tmp}"' EXIT
    go run ./cmd/nofreelunch openapi >"${tmp}"
    chmod 644 "${tmp}"
    mv "${tmp}" "${spec}"
    npm --prefix web run generate

[group('web')]
web-install:
    npm --prefix web ci

[group('web')]
web-dev:
    npm --prefix web run dev

[group('web')]
web-check:
    npm --prefix web run typecheck
    npm --prefix web run lint
    npm --prefix web run test
    npm --prefix web run build

[group('web')]
web-fmt:
    npm --prefix web run format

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
    export PGHOST="${POSTGRES_HOST:?}" PGPORT="${POSTGRES_PORT:?}" PGUSER="${POSTGRES_USER:?}"
    export PGPASSWORD="${POSTGRES_PASSWORD:?}" PGDATABASE="${POSTGRES_DB:?}" PGSSLMODE="${POSTGRES_SSLMODE:-require}"
    go run "github.com/pressly/goose/v3/cmd/goose@${goose_version}" \
        -dir internal/postgres/migrations postgres "" {{ action }}

kind_cluster := "nofreelunch"
kind_node := "kindest/node:v1.37.0"
kind_kubeconfig := home_directory() / ".kube/kind-nofreelunch.yaml"

[group('kind')]
kind-up:
    #!/usr/bin/env bash
    set -euo pipefail
    cluster="{{ kind_cluster }}"
    kubeconfig="{{ kind_kubeconfig }}"
    clusters="$(kind get clusters)"
    if grep -qx "${cluster}" <<<"${clusters}"; then
        kind export kubeconfig --name "${cluster}" --kubeconfig "${kubeconfig}"
        exit 0
    fi
    kind create cluster --name "${cluster}" --image "{{ kind_node }}" --kubeconfig "${kubeconfig}" --wait 90s

[group('kind')]
kind-deploy: kind-up image
    #!/usr/bin/env bash
    set -euo pipefail
    cluster="{{ kind_cluster }}"
    export KUBECONFIG="{{ kind_kubeconfig }}"
    namespace="nofreelunch"
    secret="nofreelunch-secrets"
    kind load docker-image nofreelunch:dev --name "${cluster}"
    kubectl create namespace "${namespace}" --dry-run=client -o yaml | kubectl apply -f -
    if ! kubectl -n "${namespace}" get secret "${secret}" >/dev/null 2>&1; then
        password="$(openssl rand -hex 24)"
        kubectl -n "${namespace}" create secret generic "${secret}" --from-literal=db-password="${password}"
    fi
    key_id="$(kubectl -n "${namespace}" get secret "${secret}" -o jsonpath='{.data.s3-access-key-id}')"
    key="$(kubectl -n "${namespace}" get secret "${secret}" -o jsonpath='{.data.s3-secret-access-key}')"
    if [[ -z "${key_id}" || -z "${key}" ]]; then
        key_id="GK$(openssl rand -hex 12)"
        key="$(openssl rand -hex 32)"
        kubectl -n "${namespace}" patch secret "${secret}" --type merge \
            -p "{\"stringData\":{\"s3-access-key-id\":\"${key_id}\",\"s3-secret-access-key\":\"${key}\"}}"
    fi
    helm repo add bjw-s https://bjw-s-labs.github.io/helm-charts/ --force-update
    helm dependency build deploy/chart
    image_id="$(docker image inspect nofreelunch:dev --format '{{{{.Id}}')"
    helm upgrade --install nofreelunch deploy/chart -n "${namespace}" \
        --set image.repository=nofreelunch --set image.tag=dev \
        --set-string controllers.app.pod.annotations.image-id="${image_id}" \
        --wait --timeout 2m
    kubectl -n "${namespace}" get pods

[confirm("Delete the kind cluster nofreelunch and its data?")]
[group('kind')]
kind-down:
    kind delete cluster --name {{ kind_cluster }} --kubeconfig {{ kind_kubeconfig }}

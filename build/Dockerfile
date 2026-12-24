FROM --platform=$BUILDPLATFORM node:26.15.1-trixie-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine3.25 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /out/nofreelunch ./cmd/nofreelunch

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/nofreelunch /usr/local/bin/nofreelunch
COPY --from=web /src/web/dist /srv/web
ENV WEB_DIR=/srv/web
ARG APP_VERSION=dev
ENV APP_VERSION=$APP_VERSION
USER 65532:65532
EXPOSE 8080 8081
ENTRYPOINT ["/usr/local/bin/nofreelunch"]

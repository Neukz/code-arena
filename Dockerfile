# Go service images. Each target is a separate image:
#   docker build --target api .     -> codearena/api
#   docker build --target worker .  -> codearena/worker
#   docker build --target migrate . -> codearena/migrate

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/ cmd/
COPY internal/ internal/

FROM build AS build-api
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM build AS build-worker
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/worker ./cmd/worker

FROM golang:1.27-alpine AS build-goose
# goose version is pinned in tools/go.mod.
WORKDIR /src/tools
COPY tools/go.mod tools/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /go/bin/goose github.com/pressly/goose/v3/cmd/goose

FROM alpine:3 AS api
RUN addgroup -S app && adduser -S -G app app
COPY --from=build-api /out/api /usr/local/bin/api
USER app
EXPOSE 8080
ENTRYPOINT ["api"]

# Runs as root: it drives the host Docker daemon through the mounted socket, which is root-equivalent anyway.
FROM alpine:3 AS worker
COPY --from=build-worker /out/worker /usr/local/bin/worker
ENTRYPOINT ["worker"]

FROM alpine:3 AS migrate
RUN addgroup -S app && adduser -S -G app app
COPY --from=build-goose /go/bin/goose /usr/local/bin/goose
COPY sql/schema/ /migrations/
ENV GOOSE_DRIVER=postgres \
    GOOSE_MIGRATION_DIR=/migrations
USER app
# GOOSE_DBSTRING is supplied at runtime.
CMD ["goose", "up"]

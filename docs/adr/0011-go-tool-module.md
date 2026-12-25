# 0011. Pin Go dev tools in a tool module

- **Status:** Accepted
- **Date:** 2026-12-25
- **Introduced in:** #23

## Context

goose, sqlc and swag were installed in different ways: goose pinned separately in CI and the Dockerfile, sqlc installed by hand and unpinned, swag through the root module's `tool` directive. Integration tests ran whatever `goose` binary was on `PATH`. Generated code could also be committed out of date without anything noticing.

## Decision

- Pin goose, sqlc and swag in a separate tool module, `tools/go.mod`, and run them with `go tool -modfile=tools/go.mod <tool>` from the Taskfiles. The `migrate` image builds goose from the same pin.
- Integration tests migrate with goose's library (`goose.NewProvider`), whose version in the root `go.mod` must equal the tool's.
- CI and `task ci` fail when sqlc output, the OpenAPI spec or the frontend API types are out of date.
- golangci-lint stays a standalone binary, pinned in CI, as its maintainers recommend.

## Alternatives considered

- **`tool` directives in the root `go.mod`** (the single module from [0001](0001-single-go-module.md)): one file, but the tools' dependencies (every SQL driver goose's CLI supports, sqlc's C-based Postgres parser) join the application's dependency graph and can raise the versions it uses.
- **`go install` per tool:** versions live in scripts and CI, not in one file.

## Consequences

- Only Go is needed to run every tool; each version is in one place.
- The first sqlc build compiles a C parser and takes about a minute; later runs use the build cache.
- Two goose versions (library and CLI) must be bumped together.

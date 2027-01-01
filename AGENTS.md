# AGENTS.md

Guidance for contributors and coding agents working in this repository.

CodeArena is a sandboxed code execution platform: a Next.js frontend submits code to a Go API, which stores it in Postgres and queues a job on RabbitMQ; a Go worker runs the code in a locked-down Docker container against the test cases and writes the verdicts back. Read [`docs/architecture.md`](docs/architecture.md) for how it works, [`docs/threat-model.md`](docs/threat-model.md) before touching the sandbox, and [`docs/adr/`](docs/adr/README.md) for why things are the way they are.

## Setup

Prerequisites: Go (the version in [`go.mod`](go.mod)), Docker with Compose, [Task](https://taskfile.dev), golangci-lint v2 (CI uses the version in [`.github/workflows/ci.yml`](.github/workflows/ci.yml)), and pnpm (the version in [`apps/web/package.json`](apps/web/package.json)'s `packageManager`; pnpm downloads the pinned Node runtime itself).

```bash
cp .env.example .env
git config blame.ignoreRevsFile .git-blame-ignore-revs   # git blame skips reformat-only commits
cd apps/web && pnpm install && cd -
task go:images
```

## Commands

All commands go through [Task](https://taskfile.dev). The root [`Taskfile.yml`](Taskfile.yml) loads `.env` (create it with `cp .env.example .env`) and includes [`cmd/Taskfile.yml`](cmd/Taskfile.yml) as `go:` and [`apps/web/Taskfile.yml`](apps/web/Taskfile.yml) as `web:` (run in [`apps/web`](apps/web)).

```bash
task ci                  # full local CI gate: build, generated-code check, lint, images, tests, web checks, compose config
task build | test | lint
task web:format          # format the frontend with Prettier (task web:format:check only checks)
task check:generated     # fail if sqlc output, the OpenAPI spec or the frontend API types are stale
task go:images           # build the executor images (needed by sandbox and worker tests)
task web:e2e             # end-to-end tests against a running stack started with raised rate limits (see Testing)
task go:run:api          # run the API on the host
task go:run:worker       # run the worker on the host
task go:generate:api     # swag: handler annotations -> openapi/swagger.yaml
task web:generate:api    # openapi/swagger.yaml -> openapi/openapi.yaml -> apps/web/types/api.ts
task web:dev             # Next.js dev server
task sqlc-generate       # sql/ -> internal/db
task migrate-up | migrate-down
docker compose up --build -d             # full stack: web :3000, api :8080, worker, migrations
docker compose up -d postgres rabbitmq   # dependencies only, for running services on the host
```

Single tests:

```bash
go test ./internal/worker/ -run TestProcess_ -v
go test ./internal/sandbox/ -run 'Test_Sandbox_.*Security' -v
cd apps/web && pnpm vitest run __tests__/submit-form.test.tsx
cd apps/web && pnpm exec playwright test e2e/api/verdicts.spec.ts --project=api
```

## Testing

- Integration tests in [`internal/db`](internal/db), [`internal/queue`](internal/queue), [`internal/worker`](internal/worker) and [`internal/sandbox`](internal/sandbox) use `testcontainers-go` and the real Docker daemon. They fail, not skip, when Docker is unavailable.
- Sandbox and worker tests need the executor images: run `task go:images` first.
- Tests migrate with goose's library from `GOOSE_MIGRATION_DIR` (default [`sql/schema`](sql/schema)); no `goose` binary is needed. `DOCKER_HOST` is auto-detected when unset.
- The sandbox security tests (`Test_Sandbox_*Security`) run in CI on every PR.
- Frontend tests use Vitest and Testing Library in [`apps/web/__tests__/`](apps/web/__tests__).
- End-to-end tests use Playwright in [`apps/web/e2e/`](apps/web/e2e) and run against a running stack: `RATE_LIMIT_PER_MINUTE=10000 RATE_LIMIT_BURST=1000 docker compose up --build -d --wait` (the suite sends many submissions from one address, more than the default submission rate limit allows; `--wait` returns once every service with a healthcheck is healthy and the rest, such as the worker, are running), then `task web:e2e` (pass Playwright flags after `--`, e.g. `task web:e2e -- --project=api --grep @smoke`). The `api` project calls the API over HTTP; `chromium` runs every browser test, and `firefox` and `webkit` run the ones tagged `@core`. `@smoke` tests check the critical path after a deploy. `E2E_API_URL` and `E2E_WEB_URL` point them at another deployment. Install the browsers once with `pnpm exec playwright install --with-deps chromium firefox webkit`. CI runs the whole suite in the `e2e` job; it does not block merging until it is added as a required check, once it has passed reliably on a few PRs.
- Test each behaviour at the lowest layer that can show it: logic and edge cases in unit tests (handlers, processor, `lib/`), behaviour against Postgres, RabbitMQ or Docker in integration tests, what a component shows in component tests, and only wiring, configuration and critical journeys end to end, with a few cases per path.
- Go tests use the external `<pkg>_test` package and test the exported API; they use `package <pkg>` only when they need unexported names. Test-only hooks for external tests go in an `export_test.go` (see [`internal/worker`](internal/worker)).
- Write tests for new behaviour; write the failing test first when fixing a bug.

## Code map

| Path | Contents |
|---|---|
| [`cmd/api`](cmd/api), [`cmd/worker`](cmd/worker) | Thin mains: config, wiring, shutdown |
| [`internal/api`](internal/api) | HTTP handlers, routes, middleware, response models (with swag annotations) |
| [`internal/config`](internal/config) | Environment configuration shared by api and worker |
| [`internal/db`](internal/db) | sqlc-generated data access; never edit by hand |
| [`internal/models`](internal/models) | `SubmissionJob`, the queue message |
| [`internal/queue`](internal/queue) | RabbitMQ topology, publisher, consumer with retries and dead-lettering |
| [`internal/sandbox`](internal/sandbox) | Docker runner: container lifecycle, limits, exec, memory measurement |
| [`internal/worker`](internal/worker) | Job processing and verdicts |
| [`sql/schema`](sql/schema), [`sql/queries`](sql/queries) | goose migrations (`NNN_name.sql`, including seed data) and sqlc queries |
| [`openapi/`](openapi) | Generated API contract |
| [`apps/web`](apps/web) | Next.js frontend |
| [`executor-images/`](executor-images) | Per-language sandbox images |
| [`tools/`](tools) | Pinned Go dev tools (goose, sqlc, swag), run as `go tool -modfile=tools/go.mod <tool>` |
| [`docs/`](docs) | Architecture, security, ADRs, roadmap |

## Conventions

- **Commits:** Conventional Commits without a scope (`feat: ...`, never `feat(api): ...`), using `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore` or `revert`. A single lowercase title line with no body; proper names keep their case (`fix: remove RabbitMQ URL from worker startup log`). Mark breaking changes with `!`.
- **Branches and PRs:** `feature/<area>`, `fix/<area>`, `docs/<area>`, `ci/<area>` or `build/<area>`; one PR per change, merged to `main` after CI passes. Don't split one file's changes across commits.
- **Generated code** ([`internal/db`](internal/db), [`openapi/`](openapi), [`apps/web/types/api.ts`](apps/web/types/api.ts)) is committed. Regenerate it in the same change as the query, model or annotation that affects it; CI fails when it is stale.
- **Versions:** prefer the latest stable or LTS releases and don't hard-pin, except Postgres (`postgres:18.6-alpine`), the tools in [`tools/go.mod`](tools/go.mod), and golangci-lint in CI, which match the maintainer's local versions. Keep the goose library version in [`go.mod`](go.mod) equal to the one in `tools/go.mod`.
- **Dependencies and config files** are added with their official commands (`go get`, `pnpm add`, `create-*`), not by hand.
- **Formatting:** Go code is formatted by `gofmt` (checked by `golangci-lint`), frontend code by Prettier (checked by `task web:format:check`, with Tailwind classes sorted). A commit that only reformats is listed in [`.git-blame-ignore-revs`](.git-blame-ignore-revs).
- **Lint:** `golangci-lint` with `gosec` for Go, ESLint for the frontend. Silence a finding only with a justified `// #nosec Gxxx` comment.
- **Comments:** short, and only where the code does not explain itself.
- **API:** JSON fields are snake_case; errors use `{"error":{"code","message"}}`; input is validated before any database write.
- **Docs:** update [`docs/architecture.md`](docs/architecture.md) or [`docs/threat-model.md`](docs/threat-model.md) in the same PR when behaviour they describe changes. Record significant decisions as a new ADR; never rewrite an accepted one.

## Work tracking

Open work is in [`docs/roadmap.md`](docs/roadmap.md), in priority order. New ideas that come up during a change are added there rather than folded into the change. The PR that finishes an item removes it from the roadmap.

## Boundaries

- **Always:** run `task ci` before opening a PR; keep [`.env.example`](.env.example) in sync with the configuration; give every migration a working `Down`; acknowledge a queue message only after its database writes succeed; remove each sandbox container when its submission finishes; render user content safely (no `dangerouslySetInnerHTML`).
- **Ask first:** schema changes (tables, columns, enums, seed data); new top-level directories; new CI jobs; changes to the root [`Taskfile.yml`](Taskfile.yml) orchestration; new external dependencies; new public endpoints or a change to the error envelope; queue names, prefetch or retry policy; how verdicts are computed; relaxing any sandbox control or resource default; adding a language image; linter configuration.
- **Never:** commit secrets, binaries or `node_modules`; edit generated code by hand; change the schema outside migrations; call Docker from the API; auto-acknowledge messages; reuse a sandbox container across submissions or give one the Docker socket; log source code or credentials; return hidden test cases' input or output; remove failing tests without approval.

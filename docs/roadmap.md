# Roadmap

Open work, highest priority first. Each item says what done means. When a change finishes an item, the same PR removes it from this file; new ideas are added here in priority order. Items marked **ask first** touch something that needs agreement before work starts (see [`AGENTS.md`](../AGENTS.md)).

## Next

### README as the project's front page

Turn the README into what a visitor reads first.

- [ ] It covers what the project is, the quickstart (`docker compose up --build`, under 5 minutes), a short architecture summary linking [architecture](architecture.md), tech choices linking the [ADRs](adr/README.md), known limitations linking [security](security.md#residual-risks), and what would change at scale.
- [ ] Badges show the CI status, the Go version and the main framework versions (e.g. Next.js), and test coverage once it is published ([CI structure and test coverage](#ci-structure-and-test-coverage)). Version badges are read from [`go.mod`](../go.mod) and [`package.json`](../apps/web/package.json) by shields.io, so they never need hand edits.

**Verify:** read it on GitHub; every badge and link resolves.
**Files:** `README.md`

## Correctness and security

### Confirm retry republishes

To retry a job, the worker publishes a copy with `x-retry-count + 1` and then acks the original (`handleError` in [`internal/queue/consumer.go`](../internal/queue/consumer.go)). The consumer's channel is not in confirm mode and the publish uses `mandatory=false`, so the worker acks the original without knowing whether the broker stored the copy. If the broker crashes before the copy is persisted, or the copy cannot be routed, the job disappears: the original is acked, the copy never arrives, and nothing reaches the DLQ. The submission stays `running` with no trace in RabbitMQ.

- [ ] The consumer channel is in confirm mode; the worker waits for the republished copy's confirmation (`PublishWithDeferredConfirm`) before acking the original, and requeues the original (`nack` with requeue) on a negative or missing confirmation.
- [ ] Republishes are `mandatory`; a returned, unroutable copy is treated like a failed confirmation.
- [ ] Requeueing after a failed confirmation or a returned copy is delayed and capped: after a few consecutive failures the job is dead-lettered (or, if that also fails, logged and dropped), so an unhealthy broker or a broken topology cannot make a worker spin on one job.
- [ ] A queue test covers a failed confirmation: the original is requeued, not lost.

Behaviour change to accept: retries become at-least-once instead of at-most-once. When the worker cannot tell whether the copy was stored (a confirmation times out, or the ack of the original is lost), both copies survive and the job can run twice, possibly on two workers at once, with more attempts than the retry limit. Results stay correct (upserts, a single `completed` transition) but the sandbox work is wasted. Claiming the submission atomically before running it would prevent parallel duplicates, but a status check alone cannot do it: a retry finds the row already `running` (see [ADR 0014](adr/0014-mark-failed-on-dead-letter.md)), so the claim needs its own column, such as the claiming attempt's id or a lease expiry (schema change, **ask first**).

Alternative to weigh: quorum queues with a `delivery-limit` count redeliveries in the broker and dead-letter after the limit, so the worker could `nack` with requeue instead of republishing, and the custom retry header goes away. They also support at-least-once dead-lettering, which classic queues do not. This changes the topology, so decide it together with [Dedicated dead-letter exchange](#dedicated-dead-letter-exchange).

**Verify:** `go test ./internal/queue/...`
**Files:** `internal/queue/consumer.go`, `internal/queue/queue_test.go`

### Rate limiting on submissions

Every submission costs a sandbox container, so `POST /api/v1/submissions` needs abuse protection: a per-IP token bucket on that route only (e.g. `golang.org/x/time/rate`, a new dependency, **ask first**).

- [ ] Over the limit, the API returns `429 Too Many Requests` with the standard error envelope and a `Retry-After` header.
- [ ] The limit is configurable via `RATE_LIMIT_RPS` and `RATE_LIMIT_BURST`, with defaults documented in [`.env.example`](../.env.example).
- [ ] Idle per-IP buckets are evicted, so memory stays bounded.
- [ ] Docs state that the limit is per API instance. With several replicas, limiting moves to the reverse proxy or ingress for per-IP limits, or to a shared store such as Redis once limits depend on the user (after authentication).

**Verify:** `go test ./internal/api/... -run RateLimit`
**Files:** `internal/api/middleware.go`, `internal/api/routes.go`, `internal/api/handlers_test.go`, `internal/config/config.go`, `.env.example`

### Dedicated dead-letter exchange

Today the `jobs` queue dead-letters back into the main `jobs` exchange with routing key `jobs.dlq` (see [architecture](architecture.md#job-queue)). It works, but anything that can publish to `jobs` can also put messages straight into the DLQ, and the dead-letter route is mixed into the main exchange's bindings. Route dead letters through their own exchange, `jobs.dlx`, bound only to `jobs.dlq`.

Trade-offs: one more exchange, and RabbitMQ does not allow changing a queue's arguments in place (declaring `jobs` with a different `x-dead-letter-exchange` fails with `PRECONDITION_FAILED`). Either recreate the queue on a drained broker, or set the dead-letter exchange through a RabbitMQ policy instead of queue arguments, which RabbitMQ recommends because policies can change without redeclaring.

- [ ] Dead-lettered messages reach `jobs.dlq` through `jobs.dlx`; publishing to `jobs` with routing key `jobs.dlq` no longer reaches the DLQ.
- [ ] Upgrading an existing broker is documented and tested (policy, or drain and recreate).
- [ ] The DLQ routing test passes against the new topology.

**Verify:** `go test ./internal/queue/...`
**Files:** `internal/queue/topology.go`, `internal/queue/queue_test.go`, `docs/architecture.md`, a new ADR

## CI and delivery

### Format the frontend with Prettier

Go formatting is enforced: `golangci-lint` runs `gofmt` (see [`.golangci.yml`](../.golangci.yml)), so an unformatted Go file fails CI. The frontend has ESLint but no formatter, so its formatting depends on each editor. Add Prettier (a new dependency, **ask first**) as the formatter and keep ESLint for code quality, the same split as `gofmt` and `golangci-lint`. Biome would be faster and could replace both, but it does not cover `eslint-config-next`'s Next.js and React Compiler rules (such as `react-hooks/set-state-in-effect`), so it would replace the formatter only, and Prettier is the standard for that.

- [ ] Prettier is configured in `apps/web` with `eslint-config-prettier`, so ESLint and Prettier never disagree; `prettier-plugin-tailwindcss` sorts Tailwind classes.
- [ ] One commit reformats every frontend file and nothing else, and is listed in `.git-blame-ignore-revs` so `git blame` skips it.
- [ ] `pnpm format` writes and `pnpm format:check` checks; `task web:format` and a check in `task ci` run them.
- [ ] The `web` CI job runs `pnpm format:check` as a step (no new job).

**Verify:** `cd apps/web && pnpm format:check`; an unformatted file fails the `web` job.
**Files:** `apps/web/package.json`, `apps/web/.prettierrc`, `apps/web/.prettierignore`, `apps/web/eslint.config.mjs`, `apps/web/Taskfile.yml`, `Taskfile.yml`, `.github/workflows/ci.yml`, `.git-blame-ignore-revs`
**Ask first:** new dependencies; a change to the root `task ci`.

### CI structure and test coverage

The `go` job runs build, generated-code checks, lint, image builds and tests one after another; `web`, `e2e` and `docker-compose` run beside it.

- [ ] Independent checks run as parallel jobs (lint, generated code, Go tests, web checks), so a failure is reported as early as possible. Jobs depend on each other (`needs`) only where one uses the other's output, such as images used by tests.
- [ ] The separate `docker-compose` validation job is dropped once [images are built in CI](#build-every-image-in-ci), since building the Compose services validates the file.
- [ ] Go coverage (`go test -coverprofile`, with `-coverpkg=./...` so integration tests count) and frontend coverage (Vitest with v8) are reported separately per component. Go statement coverage and JavaScript line coverage measure different things, so a single combined figure would mislead. A coverage service with per-component flags (e.g. Codecov, an external service, **ask first**) shows both, or the job summary does.
- [ ] Total CI time does not grow.
- [ ] Jobs run only when their area changed, decided by a first `changes` job (a `git diff --name-only` script, or `dorny/paths-filter`, a third-party action, **ask first**) and job-level `if:` conditions. Workflow-level `paths` filters are not used: a skipped workflow never reports its required checks, so auto-merge would wait forever.
- [ ] Changes to `.github/workflows/`, `Taskfile.yml` or `cmd/Taskfile.yml`, shared inputs such as `openapi/`, unknown paths, and every push to `main` run all jobs.
- [ ] A docs-only PR skips the Go, web, image and e2e jobs and still merges through auto-merge.

**Verify:** a PR's checks page shows the new jobs and both coverage figures.
**Files:** `.github/workflows/ci.yml`, `apps/web/vitest.config.*`
**Ask first:** new CI jobs.

### Build every image in CI

CI builds only the executor images today, for the tests. Build all service images (`api`, `worker`, `migrate`, `web`) and the executor images on every PR, with the BuildKit cache shared through GitHub Actions, so a broken Dockerfile fails the PR instead of the next `docker compose up`.

- [ ] Every image builds on each PR, through `docker compose build` or `docker buildx bake`.
- [ ] Unchanged layers come from the cache, so the job stays fast.

**Verify:** a PR that breaks one Dockerfile fails this job.
**Files:** `.github/workflows/ci.yml`
**Ask first:** new CI jobs.

### Versioned releases

Nothing marks a released state today. Conventional Commits already carry what a release tool needs: `feat` bumps the minor version, `fix` the patch version, `!` the major version.

- [ ] A release tool (e.g. release-please, which opens a release PR with the version bump and a changelog from commit titles) creates SemVer tags and GitHub Releases.
- [ ] Each release publishes the service images to GitHub Container Registry, tagged with the version.
- [ ] The README links the latest release.

**Verify:** merging the release PR creates a tag, a release and versioned images.
**Files:** `.github/workflows/release.yml`, release tool config, `CHANGELOG.md`
**Depends on:** [Build every image in CI](#build-every-image-in-ci)
**Ask first:** new CI workflow and an external action.

## Contract cleanup

### Explicit source path and editor id per language

Two language facts are derived by code today. The worker's `sourcePath()` takes the last argument of the compile or run command as the file path, which breaks for any command whose last argument is not the file. The frontend's `monacoLanguage` switch in [`apps/web/components/submit-form.tsx`](../apps/web/components/submit-form.tsx) hard-codes the editor language. Store both as `languages` columns in one migration (schema change, **ask first**).

- [ ] A migration adds `source_file_path` and `editor_language_id`, fills them for `python`, `javascript` and `go`, and has a working `Down`.
- [ ] The worker reads `source_file_path`; `sourcePath()` is removed.
- [ ] `GET /api/v1/languages` returns `editor_language_id`; the frontend switch is removed.

**Verify:** `task sqlc-generate`; `go test ./internal/worker/... ./internal/api/...`; `task go:generate:api && task web:generate:api && pnpm typecheck`
**Files:** `sql/schema/`, `sql/queries/languages.sql`, `internal/worker/processor.go`, `internal/api/models.go`, `internal/api/handlers.go`, `apps/web/components/submit-form.tsx`

### Enum types in the OpenAPI contract

`difficulty`, submission `status`, `overall_verdict` and test-result `verdict` are plain `string` in the generated TypeScript, so frontend helpers need `as` casts. Declare their allowed values in the OpenAPI spec. swag's enum support on struct fields is limited: named Go string types may work, otherwise post-process the spec; investigate first.

- [ ] [`apps/web/types/api.ts`](../apps/web/types/api.ts) has union types for these fields (e.g. `"easy" | "medium" | "hard"`).
- [ ] Frontend helpers take the union types with no `as` casts at call sites, and still fall back gracefully on unknown values.
- [ ] Regeneration stays fully automated; no generated file is edited by hand.

**Verify:** `task go:generate:api && task web:generate:api && pnpm typecheck`; `go test ./...`
**Files:** `internal/api/models.go`, `openapi/`, `apps/web/types/api.ts`, `apps/web/lib/difficulty.ts`, `apps/web/lib/verdict.ts`
**Depends on:** best after [Explicit source path and editor id per language](#explicit-source-path-and-editor-id-per-language), so the contract is regenerated once.

## Judge model

### Starter code per language

Move from "write a full stdin/stdout program" to a function the user fills in. Each problem stores, per language, a starter snippet and a hidden driver (schema change, **ask first**). Problem detail returns only the starter; the editor opens on it unless a saved draft exists.

- [ ] A migration adds starter code and a hidden driver per (problem, language).
- [ ] `GET /api/v1/problems/{slug}` returns the starter code per language and never the driver.
- [ ] The problem page opens the editor on the starter code when no draft exists.

**Verify:** `go test ./internal/api/...`; `pnpm test`
**Files:** `sql/schema/`, `sql/queries/problems.sql`, `internal/api/handlers.go`, `internal/api/models.go`, `apps/web/components/submit-form.tsx`

### Judge harness that calls the user function

The worker combines the hidden driver with the submitted function before running it. The driver reads the test input from stdin, calls the function and prints the result; test cases stay `input` / `expected_output` text.

- [ ] Python, JavaScript and Go each accept a function-only solution for at least one problem.
- [ ] The stored submission source is the user's function, not the combined program.
- [ ] Hidden test cases still compare stdout and still hide their output in the API.

**Verify:** `go test ./internal/worker/... ./internal/sandbox/...`
**Files:** `internal/worker/processor.go`, `internal/sandbox/runner.go`, `internal/worker/worker_test.go`
**Depends on:** [Explicit source path and editor id per language](#explicit-source-path-and-editor-id-per-language), [Starter code per language](#starter-code-per-language)

### Ten problems with starters and drivers

Grow the catalog to 10 problems (easy, medium and hard) in a new data migration, each with sample and hidden test cases and a starter and driver for every language.

- [ ] After `goose up` there are exactly 10 problems with sample and hidden cases and per-language starters and drivers.
- [ ] The migration's `Down` deletes its problems' submissions before the problems (see [ADR 0012](adr/0012-no-cascade-from-problems.md)).

**Verify:** `task migrate-up`; `go test ./internal/db/... ./internal/worker/...`
**Files:** `sql/schema/`, `internal/db/db_test.go`
**Depends on:** [Judge harness that calls the user function](#judge-harness-that-calls-the-user-function)

## Scale and observability

### Worker health endpoints

The worker is the only long-running service without a healthcheck. It exits on fatal errors and is restarted, but it can also hang without exiting (a blocked Docker call, a stalled consumer loop), and `docker compose up --wait` only checks that it is running. Give it a small HTTP server; the metrics item then adds `/metrics` to the same server.

- [ ] `/healthz` is liveness: it checks only that the consumer loop is alive (a heartbeat timestamp updated by the loop and while a job runs), never a dependency, so a broker or database outage does not make an orchestrator restart every worker.
- [ ] `/readyz` is readiness: connected to RabbitMQ with a consumer registered, and Docker and Postgres reachable.
- [ ] The listen port is configurable (`WORKER_HEALTH_PORT`) and documented in [`.env.example`](../.env.example); it is not published to the host.
- [ ] `docker-compose.yml` gives the worker a healthcheck on `/readyz`, so `--wait` covers it.

**Verify:** `go test ./internal/worker/... ./cmd/worker/...`; `docker compose up --build -d --wait` reports the worker healthy.
**Files:** `cmd/worker/main.go`, `internal/worker/health.go`, `internal/config/config.go`, `.env.example`, `docker-compose.yml`, `docs/architecture.md`

### Metrics and scaling notes

Expose Prometheus metrics and document how the system scales.

- [ ] `/metrics` on api, and on the worker's health server ([Worker health endpoints](#worker-health-endpoints)), exposes queue depth, job duration, container failures, per-language throughput, retries, and dead-lettered jobs split into transient and permanent.
- [ ] `docs/scaling.md` explains workers as competing consumers and autoscaling on queue depth.

**Verify:** `curl localhost:8080/metrics`
**Files:** `internal/api/metrics.go`, `internal/worker/metrics.go`, `docs/scaling.md`
**Depends on:** [Worker health endpoints](#worker-health-endpoints)

### Concurrent jobs inside one worker

A worker runs one submission at a time (prefetch 1, a constant in [`cmd/worker/main.go`](../cmd/worker/main.go)). Add a fixed pool so one worker runs several submissions at once, capped by a configurable limit that also sets the prefetch, and by how many containers the host can run. `amqp091` channels are not safe for concurrent ack, nack or publish: give each goroutine its own channel or serialize channel calls. More worker replicas already add capacity, so measure with the metrics first.

- [ ] One worker runs up to the configured number of submissions concurrently; prefetch equals that number.
- [ ] Ack, nack and retry republish never race on a shared channel.
- [ ] Test cases within one submission still run sequentially.
- [ ] Graceful shutdown stops consuming, then waits for in-flight jobs.

**Verify:** `go test ./internal/queue/... ./internal/worker/...` with a test that two jobs overlap.
**Files:** `internal/queue/consumer.go`, `cmd/worker/main.go`, `internal/config/config.go`
**Depends on:** [Metrics and scaling notes](#metrics-and-scaling-notes), for measurement

### Kubernetes sandbox backend

Run each submission in a Kubernetes Pod instead of a Docker container, behind the same runner interface (create, start, exec, remove); Docker stays the default. The Pod keeps today's hardening: a dedicated `sandbox` namespace, a default-deny NetworkPolicy, no service account token, a non-root read-only `securityContext` with all capabilities dropped, memory-backed `emptyDir` for `/sandbox` and `/tmp`, and CPU and memory limits. The worker's RBAC allows only create, get, delete and `pods/exec` in that namespace, which replaces the Docker socket. An optional `runtimeClassName` selects gVisor or Kata. Needs `client-go` (**ask first**).

- [ ] `SANDBOX_BACKEND=docker|kubernetes` chooses the backend; Docker is the default and existing tests pass unchanged.
- [ ] The Kubernetes backend passes the happy-path tests and the five `Test_Sandbox_*Security` tests against a `kind` cluster.
- [ ] Sandbox Pods are deleted on success, failure and timeout.
- [ ] A new ADR records the runtime choice and that PID limits apply per node, not per Pod.

**Verify:** `go test ./internal/sandbox/...` with `SANDBOX_BACKEND=kubernetes` against `kind`.
**Files:** `internal/sandbox/`, `internal/config/config.go`, `cmd/worker/main.go`, `docs/adr/`

### Deploy the stack to Kubernetes (kind)

Kustomize manifests that run everything on a local `kind` cluster: Deployments and Services for api and web, the worker with its ServiceAccount and Role, the migration as a Job that api and worker wait for, and Postgres and RabbitMQ as StatefulSets. Executor images are loaded with `kind load docker-image`; a Taskfile target creates the cluster and applies everything. A CI job against `kind` is optional (**ask first**).

- [ ] One command brings the stack up on a fresh cluster; the migration Job completes before api and worker are ready.
- [ ] The end-to-end smoke tests pass against the cluster with more than one worker.
- [ ] No Docker socket is mounted anywhere in the cluster.
- [ ] Probes follow the split Compose cannot express: readiness may check dependencies, liveness never does. The API's readiness is `/readyz` and liveness `/healthz`; web uses `/healthz` for both; the worker uses its `/readyz` and `/healthz`; RabbitMQ's readiness is `rabbitmq-diagnostics check_port_connectivity` and liveness `ping`; Postgres's readiness is `pg_isready`. The migration Job has no probes.
- [ ] `task ci` still passes without a cluster.

**Verify:** the Taskfile target, then `pnpm exec playwright test --project=api --grep @smoke` against the cluster.
**Files:** `deploy/k8s/`, `Taskfile.yml`, `README.md`
**Depends on:** [Kubernetes sandbox backend](#kubernetes-sandbox-backend), [Worker health endpoints](#worker-health-endpoints)

### Autoscale workers on queue depth with KEDA

Install KEDA on the `kind` cluster and scale the worker Deployment on the length of the `jobs` queue, between a minimum and maximum replica count.

- [ ] A burst of submissions scales workers up, and they scale down once the queue drains.
- [ ] Every job still runs once: no duplicate `submission_results` rows.
- [ ] `docs/scaling.md` covers the trigger, the bounds and the sandbox capacity per node.

**Verify:** a burst of submissions while watching `kubectl get hpa,pods -w`.
**Files:** `deploy/k8s/`, `docs/scaling.md`
**Depends on:** [Metrics and scaling notes](#metrics-and-scaling-notes), [Deploy the stack to Kubernetes (kind)](#deploy-the-stack-to-kubernetes-kind)

## Polish

### Live status updates with SSE

Push status changes to the status page instead of polling (see [ADR 0007](adr/0007-polling-for-status.md)). The API needs a completion signal from the worker, e.g. Postgres `LISTEN/NOTIFY` or a RabbitMQ fanout, so this touches api, worker and web.

- [ ] The status page receives updates without polling.
- [ ] Polling remains as a fallback.

**Verify:** manual check plus a test of the event stream handler.
**Files:** `internal/api/`, `internal/worker/`, `apps/web/components/submission-status.tsx`

### Serve the Monaco editor from the app

`@monaco-editor/react` loads Monaco from the jsDelivr CDN at runtime, because the app never configures a local copy. The editor therefore depends on a third-party service for every user, and so do the end-to-end editor tests. Bundle `monaco-editor` (a new dependency, **ask first**) and point the loader at it with `loader.config({ monaco })`.

- [ ] The problem page loads the editor with no request to a CDN.
- [ ] Language modes still switch, and the editor still renders only in the browser.
- [ ] The production build's size increase is measured and acceptable; workers are loaded on demand.

**Verify:** the browser's network panel shows no CDN request; `task web:e2e -- --project=chromium`
**Files:** `apps/web/components/code-editor.tsx`, `apps/web/package.json`, `apps/web/next.config.ts`

### Mark test cases that never ran

After a timeout the remaining test cases are stored as `time_limit_exceeded` with no time or memory, so the page shows them as timeouts with an empty output. Report them as not run: either a new `verdict` value such as `skipped` (schema change, **ask first**) or a `skipped` flag in the result model. Investigate both; the enum is simpler for the frontend but widens a contract other code switches on.

- [ ] `GET /api/v1/submissions/{id}` distinguishes a case that never ran from one that timed out.
- [ ] The status page shows "Not run" for those cases and hides their output section.
- [ ] The overall verdict and the cases that did run are unchanged.

**Verify:** `go test ./internal/worker/... ./internal/api/...`; regenerate the API types; `pnpm test`
**Files:** `internal/worker/processor.go`, `internal/api/models.go`, `apps/web/components/submission-status.tsx`, `apps/web/lib/verdict.ts`, possibly `sql/schema/`

### Show compile output once per submission

A compile error is copied into every test case's stderr with the internal prefix `compile failed:`, so the page repeats it under each visible case. Store the compiler output once on the submission, e.g. a `compile_output` column (schema change, **ask first**), drop the prefix, and show it in one block above the results.

- [ ] The status API returns the compiler output once, at submission level, without the prefix.
- [ ] The status page shows it in one block; test case cards show only the verdict.
- [ ] Redelivery stays idempotent.

**Verify:** `go test ./internal/worker/... ./internal/api/...`; regenerate the API types; `pnpm test`
**Files:** `sql/schema/`, `sql/queries/submissions.sql`, `internal/worker/processor.go`, `internal/api/models.go`, `internal/api/handlers.go`, `apps/web/components/submission-status.tsx`

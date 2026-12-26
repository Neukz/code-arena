# Roadmap

Open work, highest priority first. Each item says what done means. When a change finishes an item, the same PR removes it from this file; new ideas are added here in priority order. Items marked **ask first** touch something that needs agreement before work starts (see [`AGENTS.md`](../AGENTS.md)).

## Next

### End-to-end tests

A standard end-to-end suite for the whole stack: every user journey in a real browser, and every public endpoint over HTTP, against a running deployment. Lower-level tests prove each part works; this suite proves the deployed parts work together (configuration, images, seed data, CORS, the Docker socket). Written with Playwright (a new dependency, **ask first**) in `apps/web/e2e/`, as three projects:

- `api`: HTTP requests through Playwright's `request` fixture, no browser, typed with the generated [`apps/web/types/api.ts`](../apps/web/types/api.ts), so a contract change breaks the tests at compile time.
- `chromium`: every browser journey.
- `firefox` and `webkit`: the core submit journey, for cross-browser coverage.

Tests tagged `@smoke` (in `api`) check the critical path after any deploy: one `accepted` and one `wrong_answer` submission per language.

**API (`api`):**

- [ ] Health: `/healthz` and `/readyz` return `200` on a healthy stack.
- [ ] Catalog: the problem list, problem detail (sample cases only) and language list match the seed data; an unknown slug returns `404` with the error envelope.
- [ ] Verdicts: every verdict (`accepted`, `wrong_answer`, `runtime_error`, `time_limit_exceeded`, `memory_limit_exceeded`, `compile_error`) is reached in every language that can produce it (`compile_error` in Go), through the real queue, worker and executor images, with time and memory reported where measured.
- [ ] Lifecycle: a submission moves `pending` → `running` → `completed`, and polling sees only valid transitions.
- [ ] Hidden test cases: their input, expected output and actual output are absent from every response.
- [ ] Validation: a missing or unknown problem or language, empty or too-long source code, and a malformed or unknown submission id return `400` or `404` with the error envelope, and create nothing.
- [ ] CORS: the web origin is allowed, another origin is not.
- [ ] Sandbox in the deployed stack: a submission that opens a network connection or writes outside `/sandbox` and `/tmp` fails rather than succeeding, so the deployed worker's configuration keeps the controls.
- [ ] Concurrency: a burst of submissions (e.g. 10) all reach `completed` with correct verdicts and no duplicate results.

**Browser (`chromium`, core journey also in `firefox` and `webkit`):**

- [ ] Core journey: open the problem list, open a problem, see its description and sample cases, choose a language, write a solution in the editor, submit, land on the status page, and watch it reach `accepted` with per-case results.
- [ ] Every verdict renders with its label and per-case details; hidden cases show no output.
- [ ] Editor: switching language changes the editor mode, and a draft survives a reload.
- [ ] Errors: an unknown problem or submission shows the not-found page; a submission the API rejects shows the error message on the form.
- [ ] Accessibility: each page has no serious or critical axe violations (`@axe-core/playwright`, a new dependency, **ask first**).

**Suite:**

- [ ] Tests are independent and run in parallel: each creates its own submissions and relies only on seed data, never on another test's state.
- [ ] No fixed sleeps: waits use Playwright's auto-waiting assertions and `expect.poll` with timeouts derived from the language limits.
- [ ] The API and web base URLs are configurable (defaults `http://localhost:8080` and `http://localhost:3000`), so the same suite runs against Compose or a cluster; `--project=api --grep @smoke` needs only the API and finishes in under a minute.
- [ ] Failures keep a trace, screenshot and video; CI retries a failed test once and reports it as flaky if the retry passes.
- [ ] `pnpm test` (Vitest) does not pick them up.
- [ ] CI runs the suite in its own job against `docker compose up --build`, waiting on the health checks, and uploads the HTML report as an artifact (new CI job, **ask first**).

**Verify:** `docker compose up --build -d && task web:e2e`
**Files:** `apps/web/e2e/`, `apps/web/playwright.config.ts`, `apps/web/vitest.config.*`, `apps/web/package.json`, `apps/web/Taskfile.yml` (an `e2e` task), `.github/workflows/ci.yml`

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

### CI structure and test coverage

The `go` job runs build, generated-code checks, lint, image builds and tests one after another; `web` and `docker-compose` run beside it.

- [ ] Independent checks run as parallel jobs (lint, generated code, Go tests, web checks), so a failure is reported as early as possible. Jobs depend on each other (`needs`) only where one uses the other's output, such as images used by tests.
- [ ] The separate `docker-compose` validation job is dropped once [images are built in CI](#build-every-image-in-ci), since building the Compose services validates the file.
- [ ] Go coverage (`go test -coverprofile`, with `-coverpkg=./...` so integration tests count) and frontend coverage (Vitest with v8) are reported separately per component. Go statement coverage and JavaScript line coverage measure different things, so a single combined figure would mislead. A coverage service with per-component flags (e.g. Codecov, an external service, **ask first**) shows both, or the job summary does.
- [ ] Total CI time does not grow.
- [ ] Jobs run only when their area changed, decided by a first `changes` job (a `git diff --name-only` script, or `dorny/paths-filter`, a third-party action, **ask first**) and job-level `if:` conditions. Workflow-level `paths` filters are not used: a skipped workflow never reports its required checks, so auto-merge would wait forever.
- [ ] Changes to `.github/workflows/`, `Taskfile.yml` or `cmd/Taskfile.yml`, shared inputs such as `openapi/`, unknown paths, and every push to `main` run all jobs.
- [ ] A docs-only PR skips the Go, web and image jobs and still merges through auto-merge.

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

### Metrics and scaling notes

Expose Prometheus metrics and document how the system scales.

- [ ] `/metrics` on api and worker exposes queue depth, job duration, container failures, per-language throughput, retries, and dead-lettered jobs split into transient and permanent.
- [ ] `docs/scaling.md` explains workers as competing consumers and autoscaling on queue depth.

**Verify:** `curl localhost:8080/metrics`
**Files:** `internal/api/metrics.go`, `internal/worker/metrics.go`, `docs/scaling.md`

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
- [ ] `task ci` still passes without a cluster.

**Verify:** the Taskfile target, then `pnpm exec playwright test --project=api --grep @smoke` against the cluster.
**Files:** `deploy/k8s/`, `Taskfile.yml`, `README.md`
**Depends on:** [Kubernetes sandbox backend](#kubernetes-sandbox-backend), [End-to-end tests](#end-to-end-tests)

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

# Architecture

CodeArena is a sandboxed code execution platform. A Next.js frontend sends a submission to a Go API, which stores it and queues a job. A Go worker runs the code in a locked-down Docker container against the problem's test cases and writes a verdict per test case. The frontend polls until the submission finishes. The API never runs code and never talks to Docker, so it stays responsive however long the queue is.

```mermaid
flowchart LR
    browser[Browser] -->|HTTP| web[web: Next.js]
    browser -->|HTTP /api/v1| api[api: Go]
    web -->|initial page data, server components| api
    api -->|SQL| pg[(PostgreSQL)]
    api -->|publish job| mq[(RabbitMQ)]
    mq -->|consume| worker[worker: Go]
    worker -->|SQL| pg
    worker -->|Docker API| sandbox[sandbox container per submission]
```

Out of scope by design: user accounts, leaderboards and contests, and languages beyond Python, JavaScript and Go.

Code layout: thin mains in [`cmd/api`](../cmd/api) and [`cmd/worker`](../cmd/worker); logic in [`internal/`](../internal) (`api`, `config`, `db`, `models`, `queue`, `sandbox`, `worker`); SQL in [`sql/schema`](../sql/schema) (goose migrations) and [`sql/queries`](../sql/queries) (sqlc); the frontend in [`apps/web`](../apps/web); executor images in [`executor-images/`](../executor-images).

## Submission lifecycle

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as API
    participant P as PostgreSQL
    participant Q as RabbitMQ
    participant W as Worker
    participant S as Sandbox
    B->>A: POST /api/v1/submissions
    A->>P: insert submission (pending)
    A->>Q: publish job, wait for confirm
    A-->>B: 202 {submission_id}
    Q->>W: deliver job
    W->>P: mark running
    W->>S: create container, write source, compile, run each test case
    W->>P: upsert result per test case, mark completed
    W->>Q: ack
    loop every 1.5 s until completed or failed
        B->>A: GET /api/v1/submissions/{id}
    end
```

A submission's `status` moves `pending → running → completed`, or to `failed` when the job cannot be judged (an infrastructure error, or the queue publish failed). `overall_verdict` is set only on `completed`. A submission stays `running` while its job is retried; see [Job queue](#job-queue).

## Data model

Defined in [`sql/schema/001_init.sql`](../sql/schema/001_init.sql); languages and the sample problems are data migrations ([`002_seed_languages.sql`](../sql/schema/002_seed_languages.sql), [`003_seed_problems.sql`](../sql/schema/003_seed_problems.sql)).

| Table | Holds |
|---|---|
| `languages` | Executor image, optional compile command, run command, CPU cores, memory limit (MB), timeout (s) |
| `problems` | Slug, title, Markdown description, difficulty (`easy`, `medium`, `hard`) |
| `test_cases` | Input and expected output per problem; `is_hidden` cases never expose input or output through the API |
| `submissions` | Source, language, `status`, `overall_verdict`, `error_message` |
| `submission_results` | One row per (submission, test case): verdict, stdout, stderr, time (ms), peak memory (MB) |

Verdicts: `accepted`, `wrong_answer`, `runtime_error`, `time_limit_exceeded`, `memory_limit_exceeded`, `compile_error`, `internal_error`.

Deleting a problem deletes its test cases, and deleting a submission deletes its results. Problems do not cascade to submissions: a problem with submissions cannot be deleted, so user history is never removed as a side effect.

## Job queue

Topology ([`internal/queue/topology.go`](../internal/queue/topology.go)): a direct exchange `jobs` with the durable queue `jobs` (routing key `jobs`), and a direct dead-letter exchange `jobs.dlx` with the durable queue `jobs.dlq` (routing key `jobs.dlq`). The `jobs` queue dead-letters to `jobs.dlx` with routing key `jobs.dlq`, so nothing published to `jobs` can reach the DLQ directly ([ADR 0015](adr/0015-dedicated-dead-letter-exchange.md)). The message is `models.SubmissionJob`.

```mermaid
flowchart LR
    api[api] -->|publish, key jobs| ex{{exchange jobs}}
    ex -->|key jobs| q[queue jobs]
    q -->|deliver| w[worker]
    w -->|handled: ack| done((done))
    w -->|transient, retries left: republish with x-retry-count + 1, then ack| ex
    w -->|permanent, retries used up, or malformed body: nack, no requeue| q
    w -->|republish failed: nack, requeue| q
    q -->|dead-letter, key jobs.dlq| dlx{{exchange jobs.dlx}}
    dlx -->|key jobs.dlq| dlq[queue jobs.dlq]
```

A retry is a republish of a copy plus an ack of the original, not a requeue: the copy carries the retry count and goes to the back of the queue. The original is requeued (`nack` with requeue) only if that republish fails. "Up to 3 retries" means up to 4 attempts in all. The republish is not confirmed by the broker yet, so a retry can be lost ([roadmap](roadmap.md#confirm-retry-republishes)).

- **Publishing (API):** publisher confirms. If the publish or its confirm fails, the API marks the submission `failed` and returns `503`, so no row is left in `pending`.
- **Consuming (worker):** manual ack, prefetch 1, one job at a time.
  - Success, including any verdict: ack.
  - Transient error (database, Docker): the message is republished with `x-retry-count + 1`, up to 3 retries, then dead-lettered. The submission stays `running` during retries.
  - Permanent error (`queue.Permanent`, e.g. a language with no run command, a result-count mismatch, a recovered panic): dead-lettered at once, without retries.
- **Dead-lettering:** just before a job goes to the DLQ, the consumer's dead-letter callback (`RecordDeadLetter` in [`internal/worker/processor.go`](../internal/worker/processor.go)) marks its submission `failed` with the job's last error ([ADR 0014](adr/0014-mark-failed-on-dead-letter.md)). If that write fails, the error is logged and the job is dead-lettered anyway. A malformed message has no submission to mark.
- **Idempotency:** a redelivered job for an already `completed` submission is skipped; results are upserted per (submission, test case).
- **Known gap:** if the database is unavailable when a job is dead-lettered, the submission stays `pending` or `running` while the job sits in the DLQ.

## Sandbox

[`internal/sandbox`](../internal/sandbox) runs one container per submission and removes it at the end, whatever the outcome.

1. Create and start the container from the language's image with the limits in [Security](security.md#controls).
2. Stream the source over an exec's stdin into the `/sandbox` tmpfs (`cat > <path>`). Nothing from the host is mounted, so the worker itself can run in a container.
3. If the language has a compile command, run it once. A non-zero exit ends the run as a compile error. So does a compile that hits the language timeout: the run ends with "compilation timed out after Ns", and removing the container kills the compiler.
4. For each test case, exec the run command with the test input on stdin, wrapped in BusyBox `time -v`. A second exec reads its report for peak memory. `time` reports a signal as its bare number, so the runner restores `128 + N` (137 for an out-of-memory kill).
5. Each exec has the language's timeout. When a test case times out, the runner kills the program, reads its memory report, and stops: later test cases are not run.

stdout and stderr are capped at 64 KB each per exec.

## Verdicts

The worker ([`internal/worker/processor.go`](../internal/worker/processor.go)) decides each test case in this order:

1. Timed out → `time_limit_exceeded`
2. Exit code 137 → `memory_limit_exceeded`
3. Any other non-zero exit → `runtime_error`
4. Trimmed stdout equals trimmed expected output → `accepted`, else `wrong_answer`

A compile error, including a compile timeout, marks every test case `compile_error`. Test cases skipped after a timeout are stored as `time_limit_exceeded` with no time or memory. The overall verdict is the first non-accepted test case verdict, or `accepted`.

## Frontend

[`apps/web`](../apps/web) is a Next.js App Router app with three pages:

| Route | Shows |
|---|---|
| `/` | The problem list |
| `/problems/[slug]` | The problem statement (Markdown), sample test cases, and a Monaco editor with a language picker and Submit |
| `/submissions/[id]` | Status and per-test-case results; polls every 1.5 seconds until the submission finishes |

Pages fetch their first data on the server (through `API_INTERNAL_URL` when set); the browser then calls the Go API directly for submits and polling. The editor keeps an unsent draft per problem, and the chosen language, in `sessionStorage` ([`lib/session-storage.ts`](../apps/web/lib/session-storage.ts)). The server renders the defaults; the stored values replace them right after hydration, so the server and browser renders match. API calls go through [`lib/api.ts`](../apps/web/lib/api.ts), which turns the error envelope into an `ApiError`.

## Configuration

All configuration is environment variables; [`.env.example`](../.env.example) documents them.

| Variable | Used by | Notes |
|---|---|---|
| `DATABASE_URL` | api, worker | Required |
| `RABBITMQ_URL` | api, worker | Required |
| `API_PORT` | api | Default `8080` |
| `LOG_LEVEL` | api, worker | `debug`, `info` (default), `warn`, `error` |
| `CORS_ALLOWED_ORIGINS` | api | Comma-separated or `*`; unset allows no origin |
| `DOCKER_HOST` | worker | Docker endpoint for sandbox containers |
| `NEXT_PUBLIC_API_URL` | web | API URL used by the browser; inlined at build time |
| `API_INTERNAL_URL` | web | Optional server-side API URL (Compose: `http://api:8080`) |

## Deployment

[`docker-compose.yml`](../docker-compose.yml) runs the whole stack with `docker compose up --build`:

- `postgres` and `rabbitmq`, with health checks that pass only once they accept connections (`pg_isready`, and `rabbitmq-diagnostics check_port_connectivity` rather than `ping`, which passes before the AMQP listener is up).
- `migrate`: one-shot `goose up`; `api` and `worker` start only after it succeeds.
- `executor-python`, `executor-javascript`, `executor-go`: one-shot services that only build the executor images the worker needs.
- `api` (port 8080), `worker` (mounts the host Docker socket), `web` (port 3000).

Compose has a single health check per service, used by `depends_on: service_healthy` and `docker compose up --wait`, so each one means "ready for what depends on it". The API's checks `/readyz` (the database answers); the web app's checks its own [`/healthz`](../apps/web/app/healthz/route.ts), which calls nothing else, so its health does not depend on the API. Every service built from this repository has `pull_policy: build`: Compose builds it from source (reusing the build cache) and never pulls an image of the same name from a registry.

The worker has no fixed container name, so `docker compose up --scale worker=N` runs N competing consumers on one queue. The root [`Dockerfile`](../Dockerfile) builds the `api`, `worker` and `migrate` images as separate targets.

## API contract and codegen

The REST contract is [`openapi/openapi.yaml`](../openapi/openapi.yaml), generated, never written by hand:

1. swag reads the handler annotations in [`internal/api`](../internal/api) → [`openapi/swagger.yaml`](../openapi/swagger.yaml) (`task go:generate:api`).
2. swagger2openapi converts it to OpenAPI 3 → [`openapi/openapi.yaml`](../openapi/openapi.yaml), and openapi-typescript generates [`apps/web/types/api.ts`](../apps/web/types/api.ts) (`task web:generate:api`).

The frontend uses only these generated types; there is no generated client. Database access code in [`internal/db`](../internal/db) is generated by sqlc from [`sql/queries`](../sql/queries) and [`sql/schema`](../sql/schema). CI and `task ci` fail when any generated file is out of date.

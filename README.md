# CodeArena

[![CI](https://github.com/Neukz/code-arena/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Neukz/code-arena/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/Neukz/code-arena?logo=go)](go.mod)
[![Next.js](https://img.shields.io/github/package-json/dependency-version/Neukz/code-arena/next?filename=apps%2Fweb%2Fpackage.json&logo=nextdotjs&label=Next.js)](apps/web/package.json)

CodeArena is a sandboxed code execution platform. Pick a problem, write a solution in Python, JavaScript or Go in the browser, and get a verdict for every test case: accepted, wrong answer, runtime error, time or memory limit exceeded, or compile error. Submissions are queued and run asynchronously, each in its own locked-down, resource-limited Docker container, so the API stays fast and untrusted code stays contained.

## Quickstart with Docker

```bash
docker compose up --build
```

Open http://localhost:3000, pick a problem and submit a solution. The API is at http://localhost:8080 (try `curl localhost:8080/api/v1/problems`), and RabbitMQ's management UI at http://localhost:15672 (user and password `codearena`). The stack uses ports 3000, 8080, 5432, 5672 and 15672.

`docker compose down` stops everything; add `-v` to also delete the database. To run services on the host, run the tests or work on the code, see [`AGENTS.md`](AGENTS.md).

## How it works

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

1. The API validates the submission, stores it as `pending` and publishes a job to RabbitMQ, waiting for the broker's confirmation before it answers `202`. It never runs code and never talks to Docker.
2. A worker takes the job, marks the submission `running`, and creates a fresh container for it: no network, read-only root filesystem, non-root user, no capabilities, and memory, CPU, process and time limits. It writes the source in over stdin, compiles if the language needs it, runs every test case and removes the container.
3. The worker stores a verdict per test case and an overall verdict, then acknowledges the job. The page polls the API until the submission is finished.

When something breaks, the submission still ends in a final state. A job that hits an infrastructure error is retried up to 3 times by the broker, which counts deliveries itself, so a job that keeps crashing workers is counted too. After the last attempt it goes to a dead-letter queue and the submission is marked `failed`. A submission whose worker disappears is failed by a heartbeat sweep within about 1.5 minutes. Hidden test cases are run but never returned by the API.

The details are in [architecture](docs/architecture.md), and the sandbox controls in the [threat model](docs/threat-model.md#controls).

## Tech choices

| Area | Choice | Why |
|---|---|---|
| API and worker | Go, one module with two binaries | [ADR 0001](docs/adr/0001-single-go-module.md) |
| Database | PostgreSQL with sqlc-generated queries and goose migrations, seed data included | [ADR 0002](docs/adr/0002-sqlc-instead-of-orm.md), [ADR 0009](docs/adr/0009-seed-data-as-migrations.md) |
| Job queue | RabbitMQ quorum queues, publisher confirms, manual acks, a dedicated dead-letter exchange | [ADR 0004](docs/adr/0004-rabbitmq-job-queue.md), [ADR 0015](docs/adr/0015-dedicated-dead-letter-exchange.md), [ADR 0016](docs/adr/0016-quorum-queues-and-broker-counted-retries.md) |
| Failure handling | Fail fast on publish, dead-letter permanent errors, mark failed on dead-letter, heartbeat sweep | [ADR 0003](docs/adr/0003-fail-fast-on-publish.md), [ADR 0010](docs/adr/0010-dead-letter-permanent-failures.md), [ADR 0014](docs/adr/0014-mark-failed-on-dead-letter.md), [ADR 0017](docs/adr/0017-heartbeat-sweep-for-stuck-submissions.md) |
| Sandbox | One Docker container per submission, source over exec stdin, memory from BusyBox `time` | [ADR 0005](docs/adr/0005-docker-sandbox.md), [ADR 0008](docs/adr/0008-source-via-exec-stdin.md), [ADR 0013](docs/adr/0013-memory-via-busybox-time.md) |
| API contract | OpenAPI generated from Go annotations, TypeScript types generated from it | [ADR 0006](docs/adr/0006-openapi-from-go-annotations.md) |
| Frontend | Next.js with React, Tailwind CSS and the Monaco editor; status by polling | [ADR 0007](docs/adr/0007-polling-for-status.md) |
| Tests | Go unit tests, integration tests against real Postgres, RabbitMQ and Docker (testcontainers), Vitest and Testing Library, Playwright end to end in Chromium, Firefox and WebKit | [`AGENTS.md`](AGENTS.md#testing) |

All decisions are listed in the [ADR index](docs/adr/README.md).

## Known limitations

- **Containers are not a hard boundary.** Sandboxes share the host kernel, and the worker controls Docker through its socket, which is equivalent to root on the host.
- **No authentication, and only a per-IP rate limit.** Anyone who can reach the API can submit code, up to 10 submissions a minute per address by default; each submission costs a container.
- **Hidden test inputs can leak.** Submitted code reads them on stdin and can encode them in the verdict, time or memory the API returns.
- **Internal error text is returned** in a failed submission's error message.
- **Retries are immediate.** An outage longer than a moment uses up a job's retries at once.
- **A hung worker hides its submission** from the stuck-submission sweep until the worker is restarted.

The full list, with what production would need, is in the [threat model](docs/threat-model.md#residual-risks) and [architecture](docs/architecture.md#job-queue).

## What would change at scale

- **More workers.** Workers are competing consumers on one queue, so capacity grows by adding them: `docker compose up --scale worker=3` works today. In production they would autoscale on queue depth.
- **A stronger sandbox.** Sandboxes would run as Kubernetes Pods in a locked-down namespace instead of through the Docker socket, under gVisor or Kata Containers to take the shared kernel out of the attack surface, on nodes that run nothing else.
- **Admission control.** Rate limits at the ingress, which sees real client addresses, or per user in a shared store once there are user accounts, plus authentication.
- **Pushed status instead of polling**, through server-sent events, to cut the read load that polling puts on the API and database.
- **Observability.** Metrics for queue depth, job duration, retries and dead letters, which autoscaling and alerting need.
- **Delayed retries** with growing, jittered waits, so a short outage does not fail jobs.

These are planned in the [roadmap](docs/roadmap.md), in priority order.

## Documentation

- [`docs/architecture.md`](docs/architecture.md): how the system works, from submission to verdict
- [`docs/threat-model.md`](docs/threat-model.md): what submitted code may attempt, the sandbox controls against it, and the remaining risks
- [`docs/adr/`](docs/adr/README.md): architecture decision records
- [`docs/roadmap.md`](docs/roadmap.md): open work in priority order
- [`AGENTS.md`](AGENTS.md): setup, commands and conventions for contributors and coding agents

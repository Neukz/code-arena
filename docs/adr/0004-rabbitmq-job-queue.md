# 0004. RabbitMQ as the job queue

- **Status:** Accepted
- **Amended by:** [ADR 0015](0015-dedicated-dead-letter-exchange.md), [ADR 0016](0016-quorum-queues-and-broker-counted-retries.md)
- **Date:** 2026-10-08
- **Introduced in:** #5

## Context

Running a submission takes seconds, so the api must hand jobs to workers and return at once. A job must not be lost if the api, broker or worker restarts, must be retried when a worker hits a transient error, and must end up somewhere inspectable when it keeps failing. Several workers must be able to share the load. Everything must run locally with Docker Compose.

## Decision

Use RabbitMQ: a direct exchange `jobs`, a durable queue `jobs` that dead-letters to `jobs.dlq`, persistent messages, publisher confirms on the api side, and manual acknowledgement with prefetch on the worker side. Retries are counted in a message header.

## Alternatives considered

- **Redis lists or streams:** light, but delivery guarantees and dead-lettering are left to the application.
- **A Postgres table as a queue (`SELECT … FOR UPDATE SKIP LOCKED`):** no extra service, but polling, retries and dead-lettering all become application code.

## Consequences

- Workers are competing consumers: `docker compose up --scale worker=N` adds capacity without code changes.
- One more service to run and monitor; the management UI (port 15672) shows queue depth and the DLQ.
- Publishing is a separate step from the database insert, so the api must handle a publish failure (see [0003](0003-fail-fast-on-publish.md)).

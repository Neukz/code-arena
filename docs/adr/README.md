# Architecture decision records

Records use [Michael Nygard's format](https://cognitect.com/blog/2011/11/15/documenting-architecture-decisions) (Status, Context, Decision, Consequences) with an Alternatives considered section borrowed from [MADR](https://adr.github.io/madr/). They are numbered in the order the decisions were made, and a record links only to earlier ones, except in the lines that point to a newer record replacing or changing it. When a decision is replaced, the new record supersedes the old one, and the old one's status becomes "Superseded by NNNN". When only part of a decision changes, the new record amends the old one: the old one stays "Accepted" and gains an "Amended by NNNN" line.

Each record explains one significant decision: the situation, what was chosen, what else was considered, and what follows from it. Records are not edited once accepted, apart from typo fixes, link fixes, the status line and the "Amended by" line.

| # | Decision | Status |
|---|---|---|
| [0001](0001-single-go-module.md) | One Go module for api and worker | Accepted |
| [0002](0002-sqlc-instead-of-orm.md) | sqlc and goose instead of an ORM | Accepted |
| [0003](0003-fail-fast-on-publish.md) | Fail fast when a job cannot be queued | Accepted |
| [0004](0004-rabbitmq-job-queue.md) | RabbitMQ as the job queue | Accepted |
| [0005](0005-docker-sandbox.md) | Docker containers as the sandbox | Accepted |
| [0006](0006-openapi-from-go-annotations.md) | OpenAPI and TypeScript types generated from Go | Accepted |
| [0007](0007-polling-for-status.md) | Polling for submission status | Accepted |
| [0008](0008-source-via-exec-stdin.md) | Write the source into the sandbox over exec stdin | Accepted |
| [0009](0009-seed-data-as-migrations.md) | Seed data as migrations, run by a one-shot job | Accepted |
| [0010](0010-dead-letter-permanent-failures.md) | Dead-letter permanent failures without retrying | Accepted |
| [0011](0011-go-tool-module.md) | Pin Go dev tools in a tool module | Accepted |
| [0012](0012-no-cascade-from-problems.md) | Problems do not cascade to submissions | Accepted |
| [0013](0013-memory-via-busybox-time.md) | Measure memory with BusyBox `time` | Accepted |
| [0014](0014-mark-failed-on-dead-letter.md) | Mark a submission failed only when its job is dead-lettered | Accepted |
| [0015](0015-dedicated-dead-letter-exchange.md) | Dead-letter through a dedicated exchange | Accepted |
| [0016](0016-quorum-queues-and-broker-counted-retries.md) | Quorum queues with retries counted by the broker | Accepted |
| [0017](0017-heartbeat-sweep-for-stuck-submissions.md) | Fail stuck submissions by heartbeat | Accepted |
| [0018](0018-per-ip-submission-rate-limit.md) | Rate-limit submissions per client IP in the API | Accepted |

## Template

```markdown
# NNNN. Title

- **Status:** Proposed | Accepted | Superseded by NNNN
- **Supersedes:** NNNN (optional)
- **Amends:** NNNN (optional)
- **Amended by:** NNNN (optional, added later)
- **Date:** YYYY-MM-DD
- **Introduced in:** #PR

## Context
## Decision
## Alternatives considered
## Consequences
```

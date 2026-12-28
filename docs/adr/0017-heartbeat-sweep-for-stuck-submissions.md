# 0017. Fail stuck submissions by heartbeat

- **Status:** Accepted
- **Date:** 2026-12-27
- **Introduced in:** #35

## Context

A submission is marked `failed` by the dead-letter callback when its job goes to the DLQ ([ADR 0014](0014-mark-failed-on-dead-letter.md)). Some jobs end without that callback: the broker dead-letters a job that keeps crashing workers ([ADR 0016](0016-quorum-queues-and-broker-counted-retries.md)), the callback cannot write while the database is down, or a message is removed by hand. Their submissions stayed `running` for good, and the status page polled forever. A legitimate job can run for minutes (Go allows 30 seconds for compiling and for each test case, over up to 4 attempts), so an age limit on `running` alone would have to wait out the slowest job before catching any stuck one.

## Decision

While a worker runs a job, it refreshes the submission's `heartbeat_at` column at once and then every 10 seconds. Every worker runs a sweep at start and every 30 seconds that marks `failed` each `running` submission whose heartbeat is more than a minute old. The sweep is one idempotent `UPDATE`, so it runs in every worker with no leader election. `pending` rows are not swept, because their age includes time waiting in the queue, which grows without bound under a backlog. `completed` and `failed` are both final: status writes only change `pending` or `running` rows, and a redelivered job for a `failed` submission is skipped.

## Alternatives considered

- **Fail `running` rows older than a fixed age:** no writes while a job runs, but the age must exceed the slowest legitimate job (about 30 minutes), so every stuck submission waits that long.
- **Fail `running` rows by an age computed per submission** from the language's time limit and the number of test cases: tighter, but the query has to mirror how the worker runs jobs and change with it.
- **Consume `jobs.dlq` and mark its submissions `failed`:** immediate for dead-lettered jobs, but misses jobs removed by hand, and consuming the DLQ removes the messages it keeps for inspection.
- **Reuse `updated_at` as the heartbeat:** no schema change, but `updated_at` would stop meaning the last status change.
- **Let a late result replace a swept `failed`:** the stored result would be the real one, but the status page has already stopped polling at `failed`, and a final status that can still change is harder to reason about.

## Consequences

- A submission whose worker crashed is failed within about 1.5 minutes, however long its job could have run.
- Each running job writes its row every 10 seconds.
- A worker that hangs without exiting keeps refreshing the heartbeat, so its submission stays `running` until the worker is restarted; detecting hangs is left to the worker's own health checks.
- A job lost before any worker marked it `running` leaves its submission `pending`.
- A delay between retries must not outlast the staleness limit without a heartbeat, or the sweep fails a job that is only waiting.

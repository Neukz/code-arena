# 0014. Mark a submission failed only when its job is dead-lettered

- **Status:** Accepted
- **Amends:** [ADR 0010](0010-dead-letter-permanent-failures.md)
- **Amended by:** [ADR 0016](0016-quorum-queues-and-broker-counted-retries.md)
- **Date:** 2026-12-25
- **Introduced in:** #27

## Context

The worker retries a job after a transient error (see [ADR 0010](0010-dead-letter-permanent-failures.md)), but the processor marked the submission `failed` on every such error, before the retry. The retry could not move the row back to `running`, and the status page stops polling at `failed`, so a retry that succeeded was never shown. A job dead-lettered because a status write itself failed left the row `pending` or `running` for good. Only the consumer knows whether an error will be retried.

## Decision

The submission stays `running` while its job is retried. The processor never writes `failed`: it returns the error, wrapped as permanent when a retry cannot fix it. The consumer calls a dead-letter callback just before it sends a job to the DLQ (a permanent error or the last retry), and the worker's callback marks the submission `failed` with the job's last error. If that write fails, the worker logs it and dead-letters the job anyway.

## Alternatives considered

- **Mark `failed` after each attempt and set it back to `running` on the retry:** the status page would show a `failed` that may not be final, and it would need to keep polling `failed` submissions.
- **Tell the processor the attempt number and mark `failed` on the last one:** splits the retry policy between consumer and processor, and still misses jobs dead-lettered because a status write failed.
- **Requeue the job when the final `failed` write fails:** the status would end up right once the database recovers, but the worker could loop on one job while it is down.

## Consequences

- Every job that reaches the DLQ marks its submission `failed`, unless the database is unavailable at that moment; then the row can stay `pending` or `running` while the job sits in the DLQ.
- A malformed message has no submission ID, so it is dead-lettered without a status change.
- `queue.Permanent` keeps the wrapped error's message, so the stored `error_message` has no internal marker.

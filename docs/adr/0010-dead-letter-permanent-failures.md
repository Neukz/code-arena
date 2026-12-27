# 0010. Dead-letter permanent failures without retrying

- **Status:** Accepted
- **Amended by:** [ADR 0014](0014-mark-failed-on-dead-letter.md), [ADR 0016](0016-quorum-queues-and-broker-counted-retries.md)
- **Date:** 2026-12-23
- **Introduced in:** #21

## Context

The worker retried every failed job up to three times before dead-lettering it. Some failures cannot be fixed by a retry: a language with no run command, results that do not match the test cases, a panic in the processor. Retrying those wasted a worker for each attempt and delayed the final `failed` status. A timeout was also mis-handled as such a failure, which is how this surfaced.

## Decision

Classify handler errors into three outcomes:

- **Handled**, including every verdict: acknowledge the message.
- **Transient** (database or Docker trouble): record the failure, republish with `x-retry-count + 1`, and dead-letter after 3 retries.
- **Permanent:** the processor wraps the error with `queue.Permanent`; the consumer dead-letters it immediately. Recovered panics are permanent.

## Alternatives considered

- **Retry everything:** simple, but spends retries on errors that will recur and delays the result.
- **Acknowledge permanent failures and drop them:** frees the queue, but loses the message, so the failure cannot be inspected or replayed from the DLQ.

## Consequences

- Permanent failures reach `failed` and the DLQ after one attempt.
- Each new error path must decide whether it is permanent; the default is transient.
- The DLQ holds both kinds; the worker log says which path a message took.

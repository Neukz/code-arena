# 0016. Quorum queues with retries counted by the broker

- **Status:** Accepted
- **Amends:** [ADR 0004](0004-rabbitmq-job-queue.md), [ADR 0010](0010-dead-letter-permanent-failures.md), [ADR 0014](0014-mark-failed-on-dead-letter.md)
- **Date:** 2026-12-27
- **Introduced in:** #34

## Context

The worker retried a job by publishing a copy with `x-retry-count + 1` and then acking the original (see [ADR 0010](0010-dead-letter-permanent-failures.md)). The republish was not confirmed, so if the broker lost the copy, the original was already acked and the job disappeared with its submission left `running`. The counter also moved only when the worker's own error handling ran: a job that killed the worker (out of memory, a panic outside the recovered handler, a hang ended by a restart) was redelivered with the same count to the next worker, without end.

## Decision

`jobs` and `jobs.dlq` are quorum queues. `jobs` has a delivery limit of `queue.MaxRetries` (3): the broker counts failed deliveries and dead-letters a message once it has been retried that many times. A retry is a reject with requeue, a single broker operation, so there is no copy to lose. The worker reads the count from the `x-delivery-count` header to know when an attempt is the last one, and on that attempt, or on a permanent error, it runs the dead-letter callback and rejects without requeue, as before. Dead-lettering is at-least-once (`x-dead-letter-strategy: at-least-once`, which requires `x-overflow: reject-publish`), so a message is not lost between `jobs` and `jobs.dlq`.

## Alternatives considered

- **Keep the republish and confirm it:** put the consumer channel in confirm mode, publish the copy as mandatory, and ack the original only after the copy is confirmed. It closes the lost-copy gap, but adds confirm and return handling, leaves duplicates when a confirmation times out, and still never counts crashes.
- **Nack with requeue:** RabbitMQ 4.3 no longer counts a nack towards the delivery limit, so a failing job would be retried forever. Only a reject counts.
- **At-most-once dead-lettering (the default):** simpler and cheaper for the broker, but a message can be lost on its way to the DLQ.

## Consequences

- A retry cannot lose the job, and the custom retry header and republish code are gone.
- A job that keeps crashing workers reaches the DLQ after 4 deliveries. The dead-letter callback does not run in that case, so its submission stays `running`.
- A worker restarted in the middle of a job, for example during a deploy, uses up one of that job's attempts.
- The retry limit is a queue argument, so the API and worker must declare the same value, and changing it means recreating the `jobs` queue. A queue's type cannot change in place either: an existing broker needs `jobs` and `jobs.dlq` recreated once.
- Quorum queues keep a Raft log even on a single node, which costs some broker memory and disk; at this volume that is negligible, and the queues need no change if RabbitMQ is ever clustered.

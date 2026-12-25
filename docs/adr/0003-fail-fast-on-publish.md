# 0003. Fail fast when a job cannot be queued

- **Status:** Accepted
- **Date:** 2026-10-03
- **Introduced in:** #4

## Context

Creating a submission is two steps against two systems: insert the row in Postgres, then publish the job to RabbitMQ. They cannot be one transaction. If the publish fails after the insert, the row would stay `pending` forever and the user's status page would never finish.

## Decision

Publish with publisher confirms and wait for the broker's confirmation before answering. If the publish or the confirm fails, mark the submission `failed` with the error message and return `503 Service Unavailable`. Otherwise return `202 Accepted` with the submission id.

## Alternatives considered

- **Transactional outbox:** write the job to an outbox table in the same transaction as the submission, and publish it from a relay. No submission is ever lost, but it needs a relay process and more moving parts.
- **Return `202` and let a sweeper re-publish stuck `pending` rows:** the user gets a fast answer, but needs a background job and makes "pending" ambiguous.

## Consequences

- No submission is left `pending` because of a lost publish; the client sees the failure at once and can retry.
- Accepting a submission waits for a broker round trip.
- If marking the row `failed` also fails (database down), the row can still be left `pending`; this is logged.

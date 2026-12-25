# 0007. Polling for submission status

- **Status:** Accepted
- **Date:** 2026-11-29
- **Introduced in:** #14

## Context

After submitting, the user waits on the status page until the worker finishes, usually a few seconds. The page needs `pending`, `running` and the final verdicts. The api does not currently learn when a worker finishes; the worker only writes to Postgres.

## Decision

The status page polls `GET /api/v1/submissions/{id}` every 1.5 seconds with TanStack Query and stops once the status is `completed` or `failed`. The first render uses data fetched on the server.

## Alternatives considered

- **Server-Sent Events:** pushes updates over one HTTP response and fits one-way status updates, but the api would need a completion signal from the worker (Postgres `LISTEN/NOTIFY` or a RabbitMQ fanout) and long-lived connections.
- **WebSocket:** two-way, which this page does not need, with the same completion-signal requirement and more moving parts.

## Consequences

- No extra infrastructure; any api replica can answer any poll.
- Each open status page sends a request every 1.5 seconds, and results appear up to 1.5 seconds late.
- Moving to SSE later only changes how the page learns about updates; the endpoint and its data stay the same.

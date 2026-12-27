# 0015. Dead-letter through a dedicated exchange

- **Status:** Accepted
- **Amends:** [ADR 0004](0004-rabbitmq-job-queue.md)
- **Date:** 2026-12-27
- **Introduced in:** #33

## Context

The `jobs` queue dead-lettered back into the main `jobs` exchange with routing key `jobs.dlq` (see [ADR 0004](0004-rabbitmq-job-queue.md)). Anything that could publish to `jobs` could also put a message straight into the DLQ, so the DLQ could hold jobs that never failed, and the dead-letter route was mixed into the main exchange's bindings.

## Decision

Dead letters go through their own direct exchange, `jobs.dlx`, which has a single binding: `jobs.dlq` with routing key `jobs.dlq`. The `jobs` queue's `x-dead-letter-exchange` argument names `jobs.dlx`, and `jobs.dlq` is no longer bound to `jobs`. The whole topology stays in queue arguments declared by [`internal/queue/topology.go`](../../internal/queue/topology.go).

## Alternatives considered

- **Set the dead-letter exchange through a RabbitMQ policy:** a policy can change without recreating the queue, but it cannot be set over AMQP. It would live in a definitions file loaded by Compose and by the integration tests, which splits the topology between Go and broker configuration.
- **A fanout dead-letter exchange:** it would need no routing key, but a direct exchange with an explicit key keeps the route visible in the bindings and leaves room for more dead-letter queues.

## Consequences

- Publishing to `jobs` with routing key `jobs.dlq` is now unroutable, so only rejected messages reach the DLQ.
- RabbitMQ cannot change a queue's arguments in place, so changing the dead-letter arguments of an existing `jobs` queue means recreating it.

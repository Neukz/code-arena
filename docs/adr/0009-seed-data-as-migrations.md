# 0009. Seed data as migrations, run by a one-shot job

- **Status:** Accepted
- **Date:** 2026-12-08
- **Introduced in:** #18

## Context

A fresh stack needs its languages and sample problems before anyone can submit. The sample problems used to live in a separate SQL script that had to be run by hand and failed on a second run. With several api and worker replicas, nobody should race to apply schema changes at startup.

## Decision

Ship the seed data as goose data migrations (`002_seed_languages.sql`, `003_seed_problems.sql`), each with a working `Down`. In Compose, a one-shot `migrate` service runs `goose up`; `api` and `worker` start only after it completes successfully. Integration tests load the same migrations.

## Alternatives considered

- **Migrate on application startup:** no extra service, but every replica races to migrate, and the long-running services need DDL rights.
- **A separate seed script:** keeps data out of the schema history, but is easy to forget and not idempotent without extra work.

## Consequences

- `docker compose up` produces a usable app from a clean checkout; goose's version table makes re-runs no-ops.
- Changing seed data means adding a migration, not editing an old one.
- The `migrate` service maps directly to a Kubernetes Job or init container later.

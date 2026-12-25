# 0002. sqlc and goose instead of an ORM

- **Status:** Accepted
- **Date:** 2026-09-21
- **Introduced in:** #3

## Context

The api and worker need a handful of well-defined queries: list and fetch problems, create and update submissions, upsert results. The schema uses Postgres-specific features (enums, `gen_random_uuid()`, `ON CONFLICT` upserts). Queries must be type-checked and easy to review.

## Decision

Write SQL by hand in `sql/queries/`, generate type-safe Go code with sqlc (pgx/v5 driver) into `internal/db`, and manage the schema with goose migrations in `sql/schema/`. Generated code is committed and never edited.

## Alternatives considered

- **GORM or ent:** less SQL to write, but queries are built at runtime or through a code-first schema, Postgres features need escape hatches, and the SQL that actually runs is harder to see in review.
- **Plain `database/sql` or pgx with hand-written scanning:** no generator, but every query needs manual row mapping that the compiler cannot check against the schema.

## Consequences

- Queries are plain SQL, checked against the schema at generation time, and called through typed functions.
- A schema or query change needs `task sqlc-generate`; CI fails if the generated code is stale.
- Dynamic queries (optional filters) are written with `sqlc.narg` rather than a query builder.

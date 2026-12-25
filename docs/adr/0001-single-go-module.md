# 0001. One Go module for api and worker

- **Status:** Accepted
- **Date:** 2026-09-21
- **Introduced in:** #3

## Context

The api and worker share code: configuration, the generated database layer, the queue message type and the queue topology. They are built and deployed as separate binaries and images, and are developed by one person in one repository.

## Decision

Use a single Go module at the repository root (`github.com/Neukz/code-arena`). Each binary has a thin `main` in `cmd/api` or `cmd/worker`; all logic lives in `internal/`, which nothing outside the module can import.

## Alternatives considered

- **A Go workspace with one module per service:** independent versioning and dependency sets, but shared code needs its own module and every change touches several `go.mod` files.
- **Separate repositories:** strongest separation, but shared types drift and a change to the queue message needs coordinated releases.

## Consequences

- One `go.mod`, one dependency graph, and cross-cutting changes land in one commit.
- Both binaries share dependency versions, so one service cannot pin a library differently.
- Separate deployables are still possible: the root `Dockerfile` builds `api`, `worker` and `migrate` as separate image targets.

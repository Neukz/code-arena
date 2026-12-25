# 0006. OpenAPI and TypeScript types generated from Go

- **Status:** Accepted
- **Date:** 2026-10-17
- **Introduced in:** #9

## Context

The Next.js frontend consumes the Go API. Hand-written TypeScript types for the responses drift from the Go structs, and a hand-written contract document drifts from both.

## Decision

The Go handlers carry swag annotations. swag generates `openapi/swagger.yaml`, swagger2openapi converts it to OpenAPI 3 (`openapi/openapi.yaml`), and openapi-typescript generates `apps/web/types/api.ts`. The frontend imports only these types, through friendly aliases in `apps/web/types/index.ts`, and calls the API with a small `fetch` wrapper; there is no generated client. The browser calls the Go API directly; Next.js does not proxy it.

## Alternatives considered

- **Contract first (write OpenAPI, generate Go server stubs):** the contract is the source of truth, but generated server code would shape the handlers around the generator.
- **A generated TypeScript client:** less hand-written code, but a heavier dependency for five endpoints.
- **A Next.js proxy or rewrites:** hides the API origin from the browser, but adds a hop and a second place to configure routing; CORS on the API was simpler.

## Consequences

- The Go structs are the single source of truth for response shapes; the frontend fails to typecheck when they change incompatibly.
- Annotations must be kept accurate; two generation steps must run after a model change. CI fails when any generated file is stale.
- The API must send CORS headers for the frontend's origin (`CORS_ALLOWED_ORIGINS`).

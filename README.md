# CodeArena

CodeArena is a sandboxed code execution platform. Write a solution in the browser, submit it, and get a verdict for each test case. Submissions are queued and run asynchronously in locked-down, resource-limited Docker containers, so the API stays fast and untrusted code stays contained.

## Status

Under active development.

## Quick links

- [`docs/architecture.md`](./docs/architecture.md): how the system works, from submission to verdict
- [`docs/security.md`](./docs/security.md): sandbox controls and known risks
- [`docs/adr/`](./docs/adr/README.md): architecture decision records
- [`docs/roadmap.md`](./docs/roadmap.md): open work in priority order
- [`AGENTS.md`](./AGENTS.md): commands and conventions for contributors and coding agents

## Quickstart

```bash
docker compose up --build
```

Then open http://localhost:3000, pick a problem and submit a solution. To run services on the host instead, see [`AGENTS.md`](./AGENTS.md).

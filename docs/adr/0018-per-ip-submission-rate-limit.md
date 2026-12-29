# 0018. Rate-limit submissions per client IP in the API

- **Status:** Accepted
- **Date:** 2026-12-29
- **Introduced in:** #38

## Context

Every submission costs a sandbox container, so one client could exhaust the workers and the host by submitting in a loop. The other endpoints are single small database reads. Page loads reach the API from the Next.js server, so all of them arrive from that one address, while submissions and status polling come straight from the browser. There are no user accounts, so the only identity a request has is its address.

## Decision

`POST /api/v1/submissions` is limited per client IP with a token bucket (`golang.org/x/time/rate`): `RATE_LIMIT_PER_MINUTE` tokens a minute (default 10), holding at most `RATE_LIMIT_BURST` (default 5). Over the limit the API answers `429` with the standard error envelope and a `Retry-After` header, before any database write. The client is the connection's peer address; `X-Forwarded-For` is not trusted. An IPv6 client is keyed by its /64 prefix: an IPv6 local network is a /64, and its devices rotate their addresses within it, so keyed by full address a client could take a new bucket at will. The /64 then plays the part an IPv4 address plays behind NAT. Buckets live in the API process. An idle bucket is dropped once it would have refilled completely, so forgetting it gives the client nothing extra, and at most 100,000 are kept, the least recently used being dropped past that, so memory stays bounded whatever addresses arrive. No other endpoint is limited. The end-to-end suite, which submits a lot from one address, raises both settings.

## Alternatives considered

- **Also limit the read endpoints:** reads are cheap, status polling alone sends about 40 a minute per open page, and page loads all share the web server's address, so a per-IP read limit would either throttle the web server or be too loose to matter. Floods of reads are generic HTTP abuse that a reverse proxy handles for every route.
- **Trust `X-Forwarded-For` from configured proxies:** correct behind a reverse proxy, but it needs a trusted-proxy setting and code to parse the header safely; trusting it from anyone would let a client pick its own bucket. With no proxy in front of the API today, the connection address is the honest choice.
- **A shared store such as Redis:** one limit across API replicas, but a new service and a network call per submission; per-instance buckets are enough for one replica.
- **Limiting at a reverse proxy only:** the right place in production, but the stack has no proxy, and the API would stay unprotected when run on its own.

## Consequences

- One client can submit 5 times at once and then once every 6 seconds, at most 15 in the first minute; the limited request costs no database write or container.
- Clients behind one NAT, or on one IPv6 local network, share a bucket.
- A client with many addresses gets many buckets.
- An attacker who sends from more than 100,000 addresses within the idle time pushes older buckets out, and their clients start again with a full burst.
- Behind a reverse proxy every client shares the proxy's bucket, so a deployment with a proxy should limit there instead, or the API needs trusted forwarded headers.
- Each API replica keeps its own buckets. If a load balancer spreads one client's requests over N replicas, the client can submit up to N times the limit; if it always sends a client to the same replica, the limit holds.
- Raising the limits is needed for load or end-to-end tests that submit from one address.

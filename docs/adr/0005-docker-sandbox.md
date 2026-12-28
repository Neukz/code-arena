# 0005. Docker containers as the sandbox

- **Status:** Accepted
- **Date:** 2026-10-15
- **Introduced in:** #6

## Context

Submitted code is untrusted. It must run with no network, a read-only filesystem, no privileges, and hard limits on memory, CPU, processes and time, and it must not see other submissions. The platform should run with `docker compose up` on a developer machine.

## Decision

Run each submission in its own Docker container, created through the Docker Engine API by the worker and removed afterwards. The container is locked down with network `none`, a read-only root filesystem with tmpfs scratch space, a non-root user, all capabilities dropped, `no-new-privileges`, Docker's default seccomp profile, and memory, swap, CPU and PID limits. The worker reaches Docker through the host's socket.

## Alternatives considered

- **gVisor (runsc):** intercepts syscalls in a user-space kernel, so a kernel exploit no longer reaches the host. Stronger, but needs a runtime installed on the host and is not available on every developer setup.
- **Firecracker or Kata microVMs:** a separate kernel per sandbox; the strongest isolation, but needs KVM and much more infrastructure.
- **Language-level sandboxes or seccomp-only processes:** cheap, but per-language and easy to get wrong.

## Consequences

- Works anywhere Docker does, and the controls are testable (`Test_Sandbox_*Security`).
- Containers share the host kernel; Docker is not a hard boundary against a kernel exploit.
- The worker holds the Docker socket, which is equivalent to root on the host. See the [threat model](../threat-model.md#residual-risks).
- A stronger runtime can be added later without changing the worker's logic, since it only sets container options.

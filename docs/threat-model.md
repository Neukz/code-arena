# Threat model

CodeArena runs code written by anyone who can reach the API. This page states what that code must not be able to do, how the sandbox prevents it, and what is still exposed.

## Attacker and assets

Submitted code is hostile. It may loop forever, exhaust memory or processes, flood output, try to reach the network, write to the filesystem, or try to read data it should not see.

What it must not reach:

- **The host**: CPU, memory, processes, filesystem and network of the machine running the worker.
- **Other submissions**: their source, output or results.
- **Hidden test cases**: their input and expected output must not be shown to users.
- **Credentials**: database and RabbitMQ URLs held by the api and worker.

## Controls

Each submission runs in its own container, created for that submission and removed when it finishes (success, error or timeout). The settings come from [`internal/sandbox/config.go`](../internal/sandbox/config.go) unless noted.

| Control | Value | Enforced in |
|---|---|---|
| Network | `none`: no interfaces besides loopback | [`config.go`](../internal/sandbox/config.go) |
| Root filesystem | Read-only | [`config.go`](../internal/sandbox/config.go) |
| Writable space | tmpfs only: `/sandbox` (512 MB, owned by uid 1001), `/tmp` (128 MB, `noexec`) and Docker's default `/dev/shm` (64 MB) | [`config.go`](../internal/sandbox/config.go) |
| User | Non-root uid 1001 | [`internal/sandbox/container.go`](../internal/sandbox/container.go), [`executor-images/*/Dockerfile`](../executor-images) |
| Capabilities | All dropped | [`config.go`](../internal/sandbox/config.go) |
| Privilege escalation | `no-new-privileges` | [`config.go`](../internal/sandbox/config.go) |
| Syscalls | Docker's default seccomp profile | Docker default |
| Memory | Per-language limit, swap equal to it (no swap) | [`config.go`](../internal/sandbox/config.go), `languages.memory_limit_mb` |
| CPU | Per-language cores (default 1.0) | [`config.go`](../internal/sandbox/config.go), `languages.cpu_cores` |
| Processes | 64 PIDs | [`internal/worker/processor.go`](../internal/worker/processor.go) |
| Wall-clock time | Per-language timeout per exec; a timed-out test case is killed, and a timed-out compile ends the run as a compile error and is killed with the container | [`internal/sandbox/container.go`](../internal/sandbox/container.go), [`rusage.go`](../internal/sandbox/rusage.go), [`runner.go`](../internal/sandbox/runner.go) |
| Output | stdout and stderr capped at 64 KB each | [`internal/sandbox/container.go`](../internal/sandbox/container.go) |
| Source size | 64 KB, rejected by the API with `400` | [`internal/api/handlers.go`](../internal/api/handlers.go) |
| Hidden test cases | Input, expected output, stdout and stderr are never returned by the API | [`internal/api/handlers.go`](../internal/api/handlers.go) |
| Image provenance | Every image the stack builds, including the executors and the worker that holds the Docker socket, has `pull_policy: build`, so Compose never pulls a same-named image (such as `codearena/worker` on Docker Hub, a namespace this project does not own) | [`docker-compose.yml`](../docker-compose.yml) |

The security tests `Test_Sandbox_*Security` in [`internal/sandbox/sandbox_test.go`](../internal/sandbox/sandbox_test.go) cover timeouts, fork bombs, network access, filesystem writes and memory exhaustion against a real Docker daemon, and run in CI on every PR.

## Residual risks

- **Shared kernel.** Containers share the host kernel. A kernel exploit from inside the sandbox could escape it. Docker isolation is not a hard boundary against a determined attacker.
- **The worker is host root.** The worker creates containers through the Docker socket, which is equivalent to root on the host, and runs as root in Compose. A compromised worker process compromises the host.
- **Self-reported memory.** Peak memory comes from a report file inside the submission's own container. Code that leaves a background process running can overwrite it. This only changes that submission's own memory figure or makes it look killed by a signal; it cannot turn a wrong answer into an accepted one.
- **No rate limiting.** Every submission costs a container. Nothing yet limits how many submissions a client can send.
- **No authentication.** Anyone who can reach the API can submit code and read any submission by its id.
- **Hidden test cases leak through side channels.** Submitted code receives every hidden input on stdin. The API never returns it, but the code can encode it in the verdict, run time or memory it produces, which the API does return for hidden cases. Enough submissions can reconstruct hidden inputs.
- **Internal error text is returned.** A `failed` submission's `error_message` contains the raw database, broker or Docker error, and any client can read it.

## Production hardening

- Run sandboxes under a stronger runtime, such as gVisor or Kata Containers, to take the shared kernel out of the attack surface.
- Replace the Docker socket with a Kubernetes sandbox backend whose worker may only create, exec into and delete pods in one namespace ([roadmap](roadmap.md#kubernetes-sandbox-backend)).
- Add per-client rate limiting on `POST /api/v1/submissions` ([roadmap](roadmap.md#rate-limiting-on-submissions)).
- Keep the worker on dedicated hosts that run nothing else.

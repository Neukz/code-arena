# 0008. Write the source into the sandbox over exec stdin

- **Status:** Accepted
- **Date:** 2026-12-08
- **Introduced in:** #17

## Context

The sandbox originally received the source as a file the worker wrote to a host temp directory and mounted into the container. That only works while the worker runs directly on the host: once the worker runs in a container itself, the Docker daemon resolves the mount path on the host, where the file does not exist.

## Decision

After starting the sandbox container, the worker runs an exec of `sh -c 'cat > "$0"' <path>` and streams the source over its stdin into the `/sandbox` tmpfs. The path is passed as `$0`, so it is never interpolated into the shell script. Nothing from the host is mounted.

## Alternatives considered

- **Keep the host mount and share a volume between worker and sandbox:** works in Compose, but couples the worker's filesystem layout to the host and leaks paths across containers.
- **`CopyToContainer` (the API behind `docker cp`):** needs a tar stream, and it writes to the container's own filesystem, which is read-only here, rather than into the tmpfs mounts.

## Consequences

- The worker can run in a container (as it does in Compose) or on the host, unchanged.
- One extra exec per submission before compiling.
- Executor images must provide `sh` and `cat`; the Alpine bases do.

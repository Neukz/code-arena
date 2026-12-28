# 0013. Measure memory with BusyBox `time`

- **Status:** Accepted
- **Date:** 2026-12-25
- **Introduced in:** #25

## Context

Each test case should report its peak memory. One container serves all of a submission's test cases, after compiling, so the measurement must cover one run, not the container's lifetime. The host uses cgroup v2.

## Decision

Wrap each run command in BusyBox `time -v -o /tmp/.codearena-rusage` and read the report with a second exec. `time` gets the peak resident memory of the program from the kernel when it exits. Because `time` exits with a bare signal number, the runner maps a signal back to `128 + N`, so an out-of-memory kill is still exit code 137. On a timeout, the runner kills the program, waits for `time` to write its report, and reads it.

## Alternatives considered

- **Docker stats `max_usage`:** not reported under cgroup v2.
- **The container cgroup's `memory.peak`:** covers the whole container, compile included, and cannot be reset because the cgroup filesystem is read-only inside the container.
- **Sampling Docker stats during the run:** misses short spikes and adds load.

## Consequences

- Memory is reported for every test case that ran, including timed-out ones.
- One extra exec per test case to read the report; after a timeout, that exec also kills the program and waits for the report.
- Executor images must ship BusyBox `time`, `pgrep` and `pkill`; the Alpine bases do.
- The figure is the program's peak resident memory, so it can exceed the cgroup limit slightly for a killed program.
- The report lives inside the submission's container, so the submission can falsify its own figure (see the [threat model](../threat-model.md#residual-risks)).

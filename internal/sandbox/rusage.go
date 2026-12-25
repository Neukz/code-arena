package sandbox

import (
	"bufio"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// rusagePath is where `time -v` writes the report for the test case that just ran.
const rusagePath = "/tmp/.codearena-rusage"

// rusage is the resource usage (getrusage(2)) of one run, as reported by BusyBox `time -v`.
type rusage struct {
	maxRSSKB int64
	signal   int
}

// withRusage wraps a run command in BusyBox `time`, which every executor image must provide.
func withRusage(cmd []string) []string {
	return append([]string{"time", "-v", "-o", rusagePath}, cmd...)
}

// rusageReadTimeout bounds the exec that reads (or, after a timeout, waits for) the report.
const rusageReadTimeout = 5 * time.Second

// killAndReadReport kills the timed-out program, waits for `time` to write its report, then prints it.
const killAndReadReport = `p=$(pgrep -o -x time) || exit 1
pkill -KILL -P "$p"
while kill -0 "$p" 2>/dev/null; do sleep 0.05; done
cat "$0"`

// applyRusage reads the report of the last run into res. A missing or unreadable report leaves res unchanged.
func (r *Runner) applyRusage(ctx context.Context, cid string, res *TestResult) error {
	cmd := []string{"cat", rusagePath}
	if res.TimeLimitExceeded {
		cmd = []string{"sh", "-c", killAndReadReport, rusagePath}
	}
	out, err := r.mgr.exec(ctx, cid, cmd, "", rusageReadTimeout)
	if err != nil {
		return fmt.Errorf("read rusage: %w", err)
	}
	if out.TimeLimitExceeded || out.ExitCode != 0 {
		return nil
	}
	u := parseRusage(out.Stdout)
	res.MemoryUsedMB = kbToMB(u.maxRSSKB)
	// `time` exits with the bare signal number; restore the shell convention the verdicts rely on (137 = OOM kill).
	// A timed-out run was killed by the runner, so its exit code stays as reported.
	if u.signal > 0 && !res.TimeLimitExceeded {
		res.ExitCode = 128 + u.signal
	}
	return nil
}

func parseRusage(report string) rusage {
	var u rusage
	sc := bufio.NewScanner(strings.NewReader(report))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if v, ok := strings.CutPrefix(line, "Maximum resident set size (kbytes):"); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				u.maxRSSKB = n
			}
		}
		if v, ok := strings.CutPrefix(line, "Command terminated by signal"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				u.signal = n
			}
		}
	}
	return u
}

// kbToMB rounds up so a measured run never reports 0 MB.
func kbToMB(kb int64) int {
	return int((kb + 1023) / 1024)
}

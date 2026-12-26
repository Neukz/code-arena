package sandbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/moby/moby/client"
)

// ErrCompileFailed indicates the source code did not compile successfully.
var ErrCompileFailed = errors.New("compile failed")

// Runner orchestrates sandbox container execution for a single submission.
type Runner struct {
	client client.APIClient
	mgr    *containerManager
}

// NewRunner creates a Runner from an existing Docker API client.
func NewRunner(client client.APIClient) *Runner {
	return &Runner{
		client: client,
		mgr:    newContainerManager(client),
	}
}

// TestCase describes one test input to run against the submitted code.
type TestCase struct {
	Input string
}

// TestResult captures the raw output of running one test case inside the sandbox.
// The worker compares Stdout with the expected output to determine the verdict.
type TestResult struct {
	Stdout            string
	Stderr            string
	ExitCode          int
	Duration          time.Duration
	TimeLimitExceeded bool
	MemoryUsedMB      int // Peak resident memory of the run, rounded up; 0 when not measured.
}

// RunRequest describes a single submission run.
type RunRequest struct {
	Image       string
	SandboxPath string   // Target path inside the container for the source file.
	CompileCmd  []string // Optional; executed once before test cases.
	RunCmd      []string // Executed once per test case with stdin feeding.
	SourceCode  string
	TestCases   []TestCase
	Timeout     time.Duration
	Resources   Resources
}

// Run creates a fresh sandbox container, writes the source into it, compiles once if a compile
// command is provided, executes every test case sequentially, and removes the
// container. It returns partial results if a test case times out.
func (r *Runner) Run(ctx context.Context, req RunRequest) ([]TestResult, error) {
	cid, err := r.mgr.create(ctx, req.Image, req.Resources)
	if err != nil {
		return nil, fmt.Errorf("create sandbox: %w", err)
	}
	defer r.mgr.remove(context.WithoutCancel(ctx), cid)

	if err := r.mgr.start(ctx, cid); err != nil {
		return nil, fmt.Errorf("start sandbox: %w", err)
	}

	if err := r.writeSource(ctx, cid, req); err != nil {
		return nil, err
	}

	// Compile once, then reuse the artifact for every test case.
	if len(req.CompileCmd) > 0 {
		compileRes, err := r.mgr.exec(ctx, cid, req.CompileCmd, "", req.Timeout)
		if err != nil {
			return nil, fmt.Errorf("compile: %w", err)
		}
		// Returning removes the container, which kills the still-running compiler.
		if compileRes.TimeLimitExceeded {
			return nil, fmt.Errorf("%w: compilation timed out after %s", ErrCompileFailed, req.Timeout)
		}
		if compileRes.ExitCode != 0 {
			return nil, fmt.Errorf("%w: %s", ErrCompileFailed, compileRes.Stderr)
		}
	}

	runCmd := withRusage(req.RunCmd)
	results := make([]TestResult, 0, len(req.TestCases))
	for _, tc := range req.TestCases {
		res, err := r.mgr.exec(ctx, cid, runCmd, tc.Input, req.Timeout)
		if err != nil {
			return results, fmt.Errorf("exec test case: %w", err)
		}
		if err := r.applyRusage(ctx, cid, &res); err != nil {
			return results, err
		}
		results = append(results, res)
		if res.TimeLimitExceeded {
			return results, nil
		}
	}
	return results, nil
}

// writeSource streams the source code over exec stdin into the container's /sandbox tmpfs.
// No host path is involved, so it works when the worker itself runs in a container.
func (r *Runner) writeSource(ctx context.Context, cid string, req RunRequest) error {
	// The path is passed as $0 so it is never interpolated into the shell script.
	cmd := []string{"sh", "-c", `cat > "$0"`, req.SandboxPath}
	res, err := r.mgr.exec(ctx, cid, cmd, req.SourceCode, req.Timeout)
	if err != nil {
		return fmt.Errorf("write source: %w", err)
	}
	if res.TimeLimitExceeded {
		return errors.New("write source: timed out")
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("write source: exit code %d: %s", res.ExitCode, res.Stderr)
	}
	return nil
}

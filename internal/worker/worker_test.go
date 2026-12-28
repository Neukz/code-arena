package worker_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Neukz/code-arena/internal/db"
	"github.com/Neukz/code-arena/internal/models"
	"github.com/Neukz/code-arena/internal/queue"
	"github.com/Neukz/code-arena/internal/sandbox"
	"github.com/Neukz/code-arena/internal/worker"
	"github.com/jackc/pgx/v5/pgtype"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testUUID(n byte) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte{n, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, Valid: true}
}

type stubRepository struct {
	submission         db.Submission
	language           db.Language
	problem            db.Problem
	testCases          []db.TestCase
	err                error
	markRunningID      pgtype.UUID
	results            []db.UpsertSubmissionResultParams
	completed          *db.MarkSubmissionCompletedParams
	failed             *db.MarkSubmissionFailedParams
	markFailedErr      error
	getSubmissionCalls int
	heartbeats         atomic.Int32
}

func (s *stubRepository) GetSubmissionByID(ctx context.Context, id pgtype.UUID) (db.Submission, error) {
	s.getSubmissionCalls++
	if s.err != nil {
		return db.Submission{}, s.err
	}
	return s.submission, nil
}

func (s *stubRepository) MarkSubmissionRunning(ctx context.Context, id pgtype.UUID) error {
	s.markRunningID = id
	return nil
}

func (s *stubRepository) RefreshSubmissionHeartbeat(ctx context.Context, id pgtype.UUID) error {
	s.heartbeats.Add(1)
	return nil
}

func (s *stubRepository) GetLanguageByID(ctx context.Context, id string) (db.Language, error) {
	if s.err != nil {
		return db.Language{}, s.err
	}
	return s.language, nil
}

func (s *stubRepository) GetProblemByID(ctx context.Context, id pgtype.UUID) (db.Problem, error) {
	if s.err != nil {
		return db.Problem{}, s.err
	}
	return s.problem, nil
}

func (s *stubRepository) GetTestCasesByProblemID(ctx context.Context, problemID pgtype.UUID) ([]db.TestCase, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.testCases, nil
}

func (s *stubRepository) UpsertSubmissionResult(ctx context.Context, arg db.UpsertSubmissionResultParams) error {
	s.results = append(s.results, arg)
	return nil
}

func (s *stubRepository) MarkSubmissionCompleted(ctx context.Context, arg db.MarkSubmissionCompletedParams) error {
	s.completed = &arg
	return nil
}

func (s *stubRepository) MarkSubmissionFailed(ctx context.Context, arg db.MarkSubmissionFailedParams) error {
	if s.markFailedErr != nil {
		return s.markFailedErr
	}
	s.failed = &arg
	return nil
}

type stubRunner struct {
	results []sandbox.TestResult
	err     error
	delay   time.Duration
}

func (s *stubRunner) Run(ctx context.Context, req sandbox.RunRequest) ([]sandbox.TestResult, error) {
	time.Sleep(s.delay)
	return s.results, s.err
}

func TestProcess_AcceptedAll(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "python",
			DockerImage:    "codearena/executor-python:latest",
			RunCmd:         "python3 /sandbox/main.py",
			MemoryLimitMb:  256,
			TimeoutSeconds: 10,
		},
		testCases: []db.TestCase{
			{ID: testUUID(1), Input: "hello", ExpectedOutput: "olleh"},
			{ID: testUUID(2), Input: "world", ExpectedOutput: "dlrow"},
		},
	}
	runner := &stubRunner{
		results: []sandbox.TestResult{
			{Stdout: "olleh", ExitCode: 0, Duration: 100 * time.Millisecond, MemoryUsedMB: 12},
			{Stdout: "dlrow", ExitCode: 0, Duration: 150 * time.Millisecond},
		},
	}

	p := worker.NewProcessor(repo, runner, discardLogger())
	job := models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a12",
		LanguageID:   "python",
		SourceCode:   "print(input()[::-1])",
	}

	if err := p.Process(context.Background(), job); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	var wantID pgtype.UUID
	_ = wantID.Scan(job.SubmissionID)
	if repo.markRunningID != wantID {
		t.Errorf("MarkSubmissionRunning id = %v, want %v", repo.markRunningID, wantID)
	}
	if len(repo.results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(repo.results))
	}
	if repo.results[0].Verdict != db.VerdictAccepted {
		t.Errorf("result[0] verdict = %v, want accepted", repo.results[0].Verdict)
	}
	if repo.results[1].Verdict != db.VerdictAccepted {
		t.Errorf("result[1] verdict = %v, want accepted", repo.results[1].Verdict)
	}
	if got := repo.results[0].MemoryUsedMb; !got.Valid || got.Int32 != 12 {
		t.Errorf("result[0] memory = %+v, want 12 MB", got)
	}
	if got := repo.results[1].MemoryUsedMb; got.Valid {
		t.Errorf("result[1] memory = %+v, want NULL when not measured", got)
	}
	if repo.completed == nil {
		t.Fatal("expected submission to be marked completed")
	}
	if !repo.completed.OverallVerdict.Valid || repo.completed.OverallVerdict.Verdict != db.VerdictAccepted {
		t.Errorf("overall verdict = %v, want accepted", repo.completed.OverallVerdict)
	}
}

func TestProcess_WrongAnswer(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "python",
			DockerImage:    "codearena/executor-python:latest",
			RunCmd:         "python3 /sandbox/main.py",
			MemoryLimitMb:  256,
			TimeoutSeconds: 10,
		},
		testCases: []db.TestCase{
			{ID: testUUID(1), Input: "2 7 11 15\n9", ExpectedOutput: "0 1"},
		},
	}
	runner := &stubRunner{
		results: []sandbox.TestResult{{Stdout: "1 0", ExitCode: 0, Duration: 100 * time.Millisecond}},
	}

	p := worker.NewProcessor(repo, runner, discardLogger())
	job := models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a21",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a22",
		LanguageID:   "python",
		SourceCode:   "print('1 0')",
	}

	if err := p.Process(context.Background(), job); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	if repo.results[0].Verdict != db.VerdictWrongAnswer {
		t.Errorf("verdict = %v, want wrong_answer", repo.results[0].Verdict)
	}
	if repo.completed == nil || !repo.completed.OverallVerdict.Valid || repo.completed.OverallVerdict.Verdict != db.VerdictWrongAnswer {
		t.Fatalf("expected overall verdict wrong_answer, got %v", repo.completed)
	}
}

func TestProcess_RuntimeError(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "python",
			DockerImage:    "codearena/executor-python:latest",
			RunCmd:         "python3 /sandbox/main.py",
			MemoryLimitMb:  256,
			TimeoutSeconds: 10,
		},
		testCases: []db.TestCase{{ID: testUUID(1), ExpectedOutput: "ok"}},
	}
	runner := &stubRunner{
		results: []sandbox.TestResult{{Stderr: "Traceback", ExitCode: 1, Duration: 50 * time.Millisecond}},
	}

	p := worker.NewProcessor(repo, runner, discardLogger())
	if err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a31",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a32",
		LanguageID:   "python",
	}); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	if repo.results[0].Verdict != db.VerdictRuntimeError {
		t.Errorf("verdict = %v, want runtime_error", repo.results[0].Verdict)
	}
	if repo.completed.OverallVerdict.Verdict != db.VerdictRuntimeError {
		t.Errorf("overall verdict = %v, want runtime_error", repo.completed.OverallVerdict)
	}
}

func TestProcess_TimeLimitExceeded(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "python",
			DockerImage:    "codearena/executor-python:latest",
			RunCmd:         "python3 /sandbox/main.py",
			MemoryLimitMb:  256,
			TimeoutSeconds: 10,
		},
		testCases: []db.TestCase{{ID: testUUID(1), ExpectedOutput: "ok"}},
	}
	runner := &stubRunner{
		results: []sandbox.TestResult{{TimeLimitExceeded: true, Duration: 10 * time.Second}},
	}

	p := worker.NewProcessor(repo, runner, discardLogger())
	if err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a41",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a42",
		LanguageID:   "python",
	}); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	if repo.results[0].Verdict != db.VerdictTimeLimitExceeded {
		t.Errorf("verdict = %v, want time_limit_exceeded", repo.results[0].Verdict)
	}
	if repo.completed.OverallVerdict.Verdict != db.VerdictTimeLimitExceeded {
		t.Errorf("overall verdict = %v, want time_limit_exceeded", repo.completed.OverallVerdict)
	}
}

func TestProcess_TimeLimitExceededRecordsSkippedCases(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "python",
			DockerImage:    "codearena/executor-python:latest",
			RunCmd:         "python3 /sandbox/main.py",
			MemoryLimitMb:  256,
			TimeoutSeconds: 10,
		},
		testCases: []db.TestCase{
			{ID: testUUID(1), ExpectedOutput: "ok"},
			{ID: testUUID(2), ExpectedOutput: "ok"},
			{ID: testUUID(3), ExpectedOutput: "ok"},
		},
	}
	// The runner stops after the timeout on case 2, so case 3 never runs.
	runner := &stubRunner{
		results: []sandbox.TestResult{
			{Stdout: "ok\n"},
			{TimeLimitExceeded: true, Duration: 10 * time.Second, MemoryUsedMB: 30},
		},
	}

	p := worker.NewProcessor(repo, runner, discardLogger())
	if err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a51",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a52",
		LanguageID:   "python",
	}); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	want := []db.Verdict{db.VerdictAccepted, db.VerdictTimeLimitExceeded, db.VerdictTimeLimitExceeded}
	if len(repo.results) != len(want) {
		t.Fatalf("got %d results, want %d", len(repo.results), len(want))
	}
	for i, w := range want {
		if repo.results[i].TestCaseID != repo.testCases[i].ID {
			t.Errorf("result %d test case = %v, want %v", i, repo.results[i].TestCaseID, repo.testCases[i].ID)
		}
		if repo.results[i].Verdict != w {
			t.Errorf("result %d verdict = %v, want %v", i, repo.results[i].Verdict, w)
		}
	}
	if got := repo.results[1].MemoryUsedMb; !got.Valid || got.Int32 != 30 {
		t.Errorf("timed-out case memory = %+v, want 30 MB", got)
	}
	// Case 3 never ran, so it has no time or memory.
	if got := repo.results[2]; got.ExecutionTimeMs.Valid || got.MemoryUsedMb.Valid {
		t.Errorf("skipped case time = %+v, memory = %+v, want both NULL", got.ExecutionTimeMs, got.MemoryUsedMb)
	}
	if repo.completed == nil || repo.completed.OverallVerdict.Verdict != db.VerdictTimeLimitExceeded {
		t.Fatalf("expected completed with time_limit_exceeded, got %+v", repo.completed)
	}
	if repo.failed != nil {
		t.Errorf("submission unexpectedly marked failed: %+v", repo.failed)
	}
}

func TestProcess_ResultCountMismatchIsPermanent(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "python",
			DockerImage:    "codearena/executor-python:latest",
			RunCmd:         "python3 /sandbox/main.py",
			MemoryLimitMb:  256,
			TimeoutSeconds: 10,
		},
		testCases: []db.TestCase{
			{ID: testUUID(1), ExpectedOutput: "ok"},
			{ID: testUUID(2), ExpectedOutput: "ok"},
		},
	}
	// Fewer results without a timeout cannot be fixed by a retry.
	runner := &stubRunner{results: []sandbox.TestResult{{Stdout: "ok"}}}

	p := worker.NewProcessor(repo, runner, discardLogger())
	err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a61",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a62",
		LanguageID:   "python",
	})
	if !errors.Is(err, queue.ErrPermanent) {
		t.Fatalf("expected permanent error so the job skips retries, got %v", err)
	}
	if got, want := err.Error(), "result count mismatch: got 1, want 2"; got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
	// The consumer marks the submission failed when it dead-letters the job.
	if repo.failed != nil {
		t.Errorf("submission marked failed before the job was dead-lettered: %+v", repo.failed)
	}
	if repo.completed != nil {
		t.Errorf("submission unexpectedly completed: %+v", repo.completed)
	}
}

func TestProcess_CompileError(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "go",
			DockerImage:    "codearena/executor-go:latest",
			CompileCmd:     pgtype.Text{String: "go build -o /sandbox/main /sandbox/main.go", Valid: true},
			RunCmd:         "/sandbox/main",
			MemoryLimitMb:  512,
			TimeoutSeconds: 30,
		},
		testCases: []db.TestCase{
			{ID: testUUID(1), ExpectedOutput: "ok"},
			{ID: testUUID(2), ExpectedOutput: "ok"},
		},
	}
	runner := &stubRunner{err: fmt.Errorf("%w: syntax error", sandbox.ErrCompileFailed)}

	p := worker.NewProcessor(repo, runner, discardLogger())
	if err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a51",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a52",
		LanguageID:   "go",
	}); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	if len(repo.results) != 2 {
		t.Fatalf("expected 2 compile_error results, got %d", len(repo.results))
	}
	for _, r := range repo.results {
		if r.Verdict != db.VerdictCompileError {
			t.Errorf("verdict = %v, want compile_error", r.Verdict)
		}
	}
	if repo.completed.OverallVerdict.Verdict != db.VerdictCompileError {
		t.Errorf("overall verdict = %v, want compile_error", repo.completed.OverallVerdict)
	}
}

func TestProcess_AlreadyCompleted(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusCompleted},
	}
	runner := &stubRunner{err: errors.New("should not run")}

	p := worker.NewProcessor(repo, runner, discardLogger())
	if err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a61",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a62",
		LanguageID:   "python",
	}); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	if repo.markRunningID.Valid {
		t.Error("expected MarkSubmissionRunning not to be called")
	}
	if len(repo.results) > 0 {
		t.Errorf("expected no results, got %d", len(repo.results))
	}
}

func TestProcess_SkipsFailedSubmission(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusFailed},
	}
	runner := &stubRunner{err: errors.New("should not run")}

	p := worker.NewProcessor(repo, runner, discardLogger())
	if err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a63",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a64",
		LanguageID:   "python",
	}); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	if repo.markRunningID.Valid {
		t.Error("expected MarkSubmissionRunning not to be called")
	}
	if repo.completed != nil {
		t.Error("expected MarkSubmissionCompleted not to be called")
	}
}

func TestProcess_RefreshesHeartbeatWhileRunning(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language:   db.Language{ID: "python", RunCmd: "python3 /sandbox/main.py", TimeoutSeconds: 10},
		testCases:  []db.TestCase{{ID: testUUID(1), Input: "a", ExpectedOutput: "a"}},
	}
	runner := &stubRunner{
		results: []sandbox.TestResult{{Stdout: "a"}},
		delay:   100 * time.Millisecond,
	}

	p := worker.NewProcessor(repo, runner, discardLogger())
	worker.SetHeartbeatInterval(p, 10*time.Millisecond)
	if err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a65",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a66",
		LanguageID:   "python",
	}); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	during := repo.heartbeats.Load()
	if during < 3 {
		t.Errorf("heartbeat refreshed %d times during a 100ms run with a 10ms interval, want at least 3", during)
	}
	time.Sleep(50 * time.Millisecond)
	if after := repo.heartbeats.Load(); after != during {
		t.Errorf("heartbeat refreshed %d more times after Process returned, want 0", after-during)
	}
}

func TestProcess_SandboxError(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "python",
			DockerImage:    "codearena/executor-python:latest",
			RunCmd:         "python3 /sandbox/main.py",
			MemoryLimitMb:  256,
			TimeoutSeconds: 10,
		},
		testCases: []db.TestCase{{ID: testUUID(1), ExpectedOutput: "ok"}},
	}
	runner := &stubRunner{err: errors.New("docker unavailable")}

	p := worker.NewProcessor(repo, runner, discardLogger())
	err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a71",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a72",
		LanguageID:   "python",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if errors.Is(err, queue.ErrPermanent) {
		t.Error("sandbox errors may be transient and must stay retryable")
	}
	if repo.failed != nil {
		t.Errorf("a retryable failure must leave the submission running, got marked failed: %+v", repo.failed)
	}
}

func TestProcess_TransientFailureThenRetrySucceeds(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "python",
			DockerImage:    "codearena/executor-python:latest",
			RunCmd:         "python3 /sandbox/main.py",
			MemoryLimitMb:  256,
			TimeoutSeconds: 10,
		},
		testCases: []db.TestCase{{ID: testUUID(1), ExpectedOutput: "ok"}},
	}
	calls := 0
	runner := &funcRunner{runFunc: func(req sandbox.RunRequest) ([]sandbox.TestResult, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("docker unavailable")
		}
		return []sandbox.TestResult{{Stdout: "ok"}}, nil
	}}
	job := models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a73",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a74",
		LanguageID:   "python",
	}

	p := worker.NewProcessor(repo, runner, discardLogger())
	if err := p.Process(context.Background(), job); err == nil {
		t.Fatal("expected the first attempt to fail")
	}
	// The retry sees the row as running, not failed.
	repo.submission.Status = db.SubmissionStatusRunning
	if err := p.Process(context.Background(), job); err != nil {
		t.Fatalf("retry failed: %v", err)
	}

	if repo.failed != nil {
		t.Errorf("submission marked failed during retries: %+v", repo.failed)
	}
	if repo.completed == nil || repo.completed.OverallVerdict.Verdict != db.VerdictAccepted {
		t.Errorf("completed = %+v, want accepted", repo.completed)
	}
}

func TestRecordDeadLetter_MarksSubmissionFailed(t *testing.T) {
	repo := &stubRepository{}
	p := worker.NewProcessor(repo, &stubRunner{}, discardLogger())

	p.RecordDeadLetter(context.Background(), models.SubmissionJob{SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a75"}, errors.New("mark completed: connection refused"))

	if repo.failed == nil {
		t.Fatal("expected submission to be marked failed")
	}
	want, _ := uuidFromString("a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a75")
	if repo.failed.ID != want {
		t.Errorf("marked id = %v, want %v", repo.failed.ID, want)
	}
	if got := repo.failed.ErrorMessage.String; got != "mark completed: connection refused" {
		t.Errorf("stored error = %q, want the dead-letter error", got)
	}
}

func TestRecordDeadLetter_BadSubmissionIDIsSkipped(t *testing.T) {
	repo := &stubRepository{}
	p := worker.NewProcessor(repo, &stubRunner{}, discardLogger())

	p.RecordDeadLetter(context.Background(), models.SubmissionJob{SubmissionID: "not-a-uuid"}, errors.New("invalid submission_id"))

	if repo.failed != nil {
		t.Errorf("expected MarkSubmissionFailed not to be called, got %+v", repo.failed)
	}
}

func TestRecordDeadLetter_MarkErrorIsLogged(t *testing.T) {
	repo := &stubRepository{markFailedErr: errors.New("database down")}
	var logs bytes.Buffer
	p := worker.NewProcessor(repo, &stubRunner{}, slog.New(slog.NewTextHandler(&logs, nil)))

	p.RecordDeadLetter(context.Background(), models.SubmissionJob{SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a76"}, errors.New("sandbox run: boom"))

	if !strings.Contains(logs.String(), "database down") || !strings.Contains(logs.String(), "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a76") {
		t.Errorf("expected the mark error and submission id in the log, got %q", logs.String())
	}
}

func uuidFromString(s string) (pgtype.UUID, error) {
	var u pgtype.UUID
	err := u.Scan(s)
	return u, err
}

func TestProcess_RespectsGoCompileCommand(t *testing.T) {
	repo := &stubRepository{
		submission: db.Submission{Status: db.SubmissionStatusPending},
		language: db.Language{
			ID:             "go",
			DockerImage:    "codearena/executor-go:latest",
			CompileCmd:     pgtype.Text{String: "go build -o /sandbox/main /sandbox/main.go", Valid: true},
			RunCmd:         "/sandbox/main",
			MemoryLimitMb:  512,
			TimeoutSeconds: 30,
		},
		testCases: []db.TestCase{{ID: testUUID(1), ExpectedOutput: "ok"}},
	}

	var captured sandbox.RunRequest
	runner := &funcRunner{
		runFunc: func(req sandbox.RunRequest) ([]sandbox.TestResult, error) {
			captured = req
			return []sandbox.TestResult{{Stdout: "ok", ExitCode: 0}}, nil
		},
	}

	p := worker.NewProcessor(repo, runner, discardLogger())
	if err := p.Process(context.Background(), models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a81",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a82",
		LanguageID:   "go",
		SourceCode:   "package main",
	}); err != nil {
		t.Fatalf("Process failed: %v", err)
	}

	if captured.SandboxPath != "/sandbox/main.go" {
		t.Errorf("SandboxPath = %q, want /sandbox/main.go", captured.SandboxPath)
	}
	if len(captured.CompileCmd) == 0 {
		t.Error("expected CompileCmd to be set for Go")
	}
	if captured.Image != "codearena/executor-go:latest" {
		t.Errorf("Image = %q, want codearena/executor-go:latest", captured.Image)
	}
}

type funcRunner struct {
	runFunc func(req sandbox.RunRequest) ([]sandbox.TestResult, error)
}

func (f *funcRunner) Run(ctx context.Context, req sandbox.RunRequest) ([]sandbox.TestResult, error) {
	return f.runFunc(req)
}

func TestRecover_PanicsAreConvertedToErrors(t *testing.T) {
	panicking := func(ctx context.Context, job models.SubmissionJob) error {
		panic("boom")
	}

	handler := worker.Recover(panicking, discardLogger())
	err := handler(context.Background(), models.SubmissionJob{SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a91"})
	if !errors.Is(err, queue.ErrPermanent) {
		t.Fatalf("expected permanent error after panic recovery, got %v", err)
	}
	// The dead-letter callback stores this message on the submission.
	if got := err.Error(); got != "panic: boom" {
		t.Errorf("error = %q, want panic: boom", got)
	}
}

func TestRecover_NoPanicPassesThrough(t *testing.T) {
	handler := worker.Recover(func(ctx context.Context, job models.SubmissionJob) error {
		return nil
	}, discardLogger())

	if err := handler(context.Background(), models.SubmissionJob{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

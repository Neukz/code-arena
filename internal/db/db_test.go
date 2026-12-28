package db_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Neukz/code-arena/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

var projectRoot string

func init() {
	_, b, _, _ := runtime.Caller(0)
	projectRoot = filepath.Join(filepath.Dir(b), "..", "..")

	if os.Getenv("DOCKER_HOST") == "" {
		for _, sock := range []string{"/var/run/docker.sock", "/run/docker.sock"} {
			if _, err := os.Stat(sock); err == nil {
				_ = os.Setenv("DOCKER_HOST", "unix://"+sock)
				break
			}
		}
	}
}

func startPostgres(t *testing.T) (*postgres.PostgresContainer, string) {
	t.Helper()
	ctx := context.Background()

	ctr, err := postgres.Run(
		ctx,
		"postgres:18.6-alpine",
		postgres.WithDatabase("codearena_test"),
		postgres.WithUsername("codearena_test"),
		postgres.WithPassword("codearena_test"),
	)
	if err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}

	connStr, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = ctr.Terminate(ctx)
		t.Fatalf("failed to get connection string: %v", err)
	}
	return ctr, connStr
}

func migrationDir() string {
	dir := os.Getenv("GOOSE_MIGRATION_DIR")
	if dir == "" {
		dir = "sql/schema"
	}
	if filepath.IsAbs(dir) {
		return dir
	}
	return filepath.Join(projectRoot, dir)
}

func runMigrations(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Closing this *sql.DB leaves the pool open.
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer func() { _ = sqlDB.Close() }()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(migrationDir()))
	if err != nil {
		t.Fatalf("failed to create migration provider: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("failed to run migrations: %v", err)
	}
}

func setup(t *testing.T) (*db.Queries, func()) {
	t.Helper()
	ctx := context.Background()

	ctr, connStr := startPostgres(t)

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		_ = ctr.Terminate(ctx)
		t.Fatalf("failed to create pool: %v", err)
	}

	if err := waitForPostgres(ctx, pool); err != nil {
		pool.Close()
		_ = ctr.Terminate(ctx)
		t.Fatalf("postgres did not become ready: %v", err)
	}

	runMigrations(t, pool)

	cleanup := func() {
		pool.Close()
		_ = ctr.Terminate(ctx)
	}
	return db.New(pool), cleanup
}

func waitForPostgres(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	for {
		if err := pool.Ping(ctx); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func TestLanguages(t *testing.T) {
	queries, cleanup := setup(t)
	defer cleanup()
	ctx := context.Background()

	langs, err := queries.ListLanguages(ctx)
	if err != nil {
		t.Fatalf("ListLanguages: %v", err)
	}
	if len(langs) != 3 {
		t.Fatalf("expected 3 seeded languages, got %d", len(langs))
	}

	py, err := queries.GetLanguageByID(ctx, "python")
	if err != nil {
		t.Fatalf("GetLanguageByID: %v", err)
	}
	if py.DisplayName != "Python 3" {
		t.Errorf("unexpected python display name: %s", py.DisplayName)
	}
	if !py.CpuCores.Valid {
		t.Errorf("expected python cpu_cores to be set")
	}
}

func TestProblems(t *testing.T) {
	queries, cleanup := setup(t)
	defer cleanup()
	ctx := context.Background()

	// Seed data contains two problems.
	problems, err := queries.ListProblems(ctx, db.NullProblemDifficulty{})
	if err != nil {
		t.Fatalf("ListProblems: %v", err)
	}
	if len(problems) != 2 {
		t.Fatalf("expected 2 seeded problems, got %d", len(problems))
	}

	twoSum, err := queries.GetProblemBySlug(ctx, "two-sum")
	if err != nil {
		t.Fatalf("GetProblemBySlug: %v", err)
	}
	if twoSum.Title != "Two Sum" {
		t.Errorf("unexpected problem title: %s", twoSum.Title)
	}
	if twoSum.Difficulty != db.ProblemDifficultyEasy {
		t.Errorf("unexpected difficulty: %v", twoSum.Difficulty)
	}

	filtered, err := queries.ListProblems(ctx, db.NullProblemDifficulty{
		ProblemDifficulty: db.ProblemDifficultyEasy,
		Valid:             true,
	})
	if err != nil {
		t.Fatalf("ListProblems with filter: %v", err)
	}
	if len(filtered) != 2 {
		t.Errorf("expected 2 easy problems, got %d", len(filtered))
	}
}

func TestTestCases(t *testing.T) {
	queries, cleanup := setup(t)
	defer cleanup()
	ctx := context.Background()

	problem, err := queries.GetProblemBySlug(ctx, "two-sum")
	if err != nil {
		t.Fatalf("GetProblemBySlug: %v", err)
	}

	sampleCases, err := queries.GetSampleTestCasesByProblemID(ctx, problem.ID)
	if err != nil {
		t.Fatalf("GetSampleTestCasesByProblemID: %v", err)
	}
	if len(sampleCases) != 2 {
		t.Errorf("expected 2 sample cases for two-sum, got %d", len(sampleCases))
	}

	allCases, err := queries.GetTestCasesByProblemID(ctx, problem.ID)
	if err != nil {
		t.Fatalf("GetTestCasesByProblemID: %v", err)
	}
	if len(allCases) != 3 {
		t.Errorf("expected 3 total cases for two-sum, got %d", len(allCases))
	}

}

func TestSubmissions(t *testing.T) {
	queries, cleanup := setup(t)
	defer cleanup()
	ctx := context.Background()

	problem, err := queries.GetProblemBySlug(ctx, "reverse-string")
	if err != nil {
		t.Fatalf("GetProblemBySlug: %v", err)
	}

	sub, err := queries.CreateSubmission(ctx, db.CreateSubmissionParams{
		ProblemID:  problem.ID,
		LanguageID: "python",
		SourceCode: "print(input()[::-1])",
	})
	if err != nil {
		t.Fatalf("CreateSubmission: %v", err)
	}
	if sub.Status != db.SubmissionStatusPending {
		t.Errorf("expected status pending, got %v", sub.Status)
	}

	if err := queries.MarkSubmissionRunning(ctx, sub.ID); err != nil {
		t.Fatalf("MarkSubmissionRunning: %v", err)
	}

	fetched, err := queries.GetSubmissionByID(ctx, sub.ID)
	if err != nil {
		t.Fatalf("GetSubmissionByID: %v", err)
	}
	if fetched.Status != db.SubmissionStatusRunning {
		t.Errorf("expected status running, got %v", fetched.Status)
	}

	if err := queries.MarkSubmissionCompleted(ctx, db.MarkSubmissionCompletedParams{
		ID:             sub.ID,
		OverallVerdict: db.NullVerdict{Verdict: db.VerdictAccepted, Valid: true},
	}); err != nil {
		t.Fatalf("MarkSubmissionCompleted: %v", err)
	}

	completed, err := queries.GetSubmissionByID(ctx, sub.ID)
	if err != nil {
		t.Fatalf("GetSubmissionByID after complete: %v", err)
	}
	if completed.Status != db.SubmissionStatusCompleted {
		t.Errorf("expected status completed, got %v", completed.Status)
	}
	if !completed.OverallVerdict.Valid || completed.OverallVerdict.Verdict != db.VerdictAccepted {
		t.Errorf("expected overall verdict accepted, got %v", completed.OverallVerdict)
	}
	if !completed.CompletedAt.Valid {
		t.Errorf("expected completed_at to be set")
	}
}

func TestSubmissionResults(t *testing.T) {
	queries, cleanup := setup(t)
	defer cleanup()
	ctx := context.Background()

	problem, err := queries.GetProblemBySlug(ctx, "two-sum")
	if err != nil {
		t.Fatalf("GetProblemBySlug: %v", err)
	}

	sub, err := queries.CreateSubmission(ctx, db.CreateSubmissionParams{
		ProblemID:  problem.ID,
		LanguageID: "go",
		SourceCode: "package main\nimport \"fmt\"\nfunc main() { fmt.Println(\"0 1\") }",
	})
	if err != nil {
		t.Fatalf("CreateSubmission: %v", err)
	}

	sampleCases, err := queries.GetSampleTestCasesByProblemID(ctx, problem.ID)
	if err != nil {
		t.Fatalf("GetSampleTestCasesByProblemID: %v", err)
	}
	if len(sampleCases) == 0 {
		t.Fatalf("expected sample test cases")
	}

	hiddenCases, err := queries.GetTestCasesByProblemID(ctx, problem.ID)
	if err != nil {
		t.Fatalf("GetTestCasesByProblemID: %v", err)
	}

	var foundHidden bool
	for _, tc := range hiddenCases {
		if tc.IsHidden {
			foundHidden = true
		}
		if err := queries.UpsertSubmissionResult(ctx, db.UpsertSubmissionResultParams{
			SubmissionID: sub.ID,
			TestCaseID:   tc.ID,
			Verdict:      db.VerdictAccepted,
			Stdout:       pgtype.Text{String: "0 1", Valid: true},
			Stderr:       pgtype.Text{String: "", Valid: true},
		}); err != nil {
			t.Fatalf("UpsertSubmissionResult: %v", err)
		}
	}
	if !foundHidden {
		t.Fatalf("expected at least one hidden test case")
	}

	results, err := queries.GetSubmissionResultsBySubmissionID(ctx, sub.ID)
	if err != nil {
		t.Fatalf("GetSubmissionResultsBySubmissionID: %v", err)
	}
	if len(results) != len(hiddenCases) {
		t.Errorf("expected %d results, got %d", len(hiddenCases), len(results))
	}

	for _, r := range results {
		var tc db.TestCase
		var found bool
		for _, candidate := range hiddenCases {
			if candidate.ID == r.TestCaseID {
				tc = candidate
				found = true
				break
			}
		}
		if !found {
			t.Errorf("result test case %v not found among problem test cases", r.TestCaseID)
			continue
		}
		if r.IsHidden != tc.IsHidden {
			t.Errorf("is_hidden = %v, want %v for test case %s", r.IsHidden, tc.IsHidden, tc.Name)
		}
		if r.Input != tc.Input {
			t.Errorf("input = %q, want %q for test case %s", r.Input, tc.Input, tc.Name)
		}
		if r.ExpectedOutput != tc.ExpectedOutput {
			t.Errorf("expected_output = %q, want %q for test case %s", r.ExpectedOutput, tc.ExpectedOutput, tc.Name)
		}
	}
}

func createSubmission(t *testing.T, queries *db.Queries, problemID pgtype.UUID) db.Submission {
	t.Helper()
	sub, err := queries.CreateSubmission(context.Background(), db.CreateSubmissionParams{
		ProblemID:  problemID,
		LanguageID: "python",
		SourceCode: "print(input()[::-1])",
	})
	if err != nil {
		t.Fatalf("CreateSubmission: %v", err)
	}
	return sub
}

func status(t *testing.T, queries *db.Queries, id pgtype.UUID) db.SubmissionStatus {
	t.Helper()
	sub, err := queries.GetSubmissionByID(context.Background(), id)
	if err != nil {
		t.Fatalf("GetSubmissionByID: %v", err)
	}
	return sub.Status
}

func TestMarkSubmissionRunningStartsHeartbeat(t *testing.T) {
	queries, cleanup := setup(t)
	defer cleanup()
	ctx := context.Background()

	problem, err := queries.GetProblemBySlug(ctx, "reverse-string")
	if err != nil {
		t.Fatalf("GetProblemBySlug: %v", err)
	}
	sub := createSubmission(t, queries, problem.ID)
	if sub.HeartbeatAt.Valid {
		t.Errorf("pending submission has heartbeat_at %v, want none", sub.HeartbeatAt.Time)
	}

	if err := queries.MarkSubmissionRunning(ctx, sub.ID); err != nil {
		t.Fatalf("MarkSubmissionRunning: %v", err)
	}
	running, err := queries.GetSubmissionByID(ctx, sub.ID)
	if err != nil {
		t.Fatalf("GetSubmissionByID: %v", err)
	}
	if !running.HeartbeatAt.Valid {
		t.Fatal("running submission has no heartbeat_at")
	}

	time.Sleep(10 * time.Millisecond)
	if err := queries.RefreshSubmissionHeartbeat(ctx, sub.ID); err != nil {
		t.Fatalf("RefreshSubmissionHeartbeat: %v", err)
	}
	refreshed, err := queries.GetSubmissionByID(ctx, sub.ID)
	if err != nil {
		t.Fatalf("GetSubmissionByID: %v", err)
	}
	if !refreshed.HeartbeatAt.Time.After(running.HeartbeatAt.Time) {
		t.Errorf("heartbeat_at = %v after refresh, want later than %v", refreshed.HeartbeatAt.Time, running.HeartbeatAt.Time)
	}
}

func TestFailStaleSubmissions(t *testing.T) {
	queries, cleanup := setup(t)
	defer cleanup()
	ctx := context.Background()

	problem, err := queries.GetProblemBySlug(ctx, "reverse-string")
	if err != nil {
		t.Fatalf("GetProblemBySlug: %v", err)
	}

	stale := createSubmission(t, queries, problem.ID)
	if err := queries.MarkSubmissionRunning(ctx, stale.ID); err != nil {
		t.Fatalf("MarkSubmissionRunning: %v", err)
	}
	pending := createSubmission(t, queries, problem.ID)
	completed := createSubmission(t, queries, problem.ID)
	if err := queries.MarkSubmissionRunning(ctx, completed.ID); err != nil {
		t.Fatalf("MarkSubmissionRunning: %v", err)
	}
	if err := queries.MarkSubmissionCompleted(ctx, db.MarkSubmissionCompletedParams{
		ID:             completed.ID,
		OverallVerdict: db.NullVerdict{Verdict: db.VerdictAccepted, Valid: true},
	}); err != nil {
		t.Fatalf("MarkSubmissionCompleted: %v", err)
	}

	time.Sleep(300 * time.Millisecond)
	alive := createSubmission(t, queries, problem.ID)
	if err := queries.MarkSubmissionRunning(ctx, alive.ID); err != nil {
		t.Fatalf("MarkSubmissionRunning: %v", err)
	}

	swept, err := queries.FailStaleSubmissions(ctx, db.FailStaleSubmissionsParams{
		ErrorMessage: pgtype.Text{String: "worker stopped", Valid: true},
		StaleAfter:   pgtype.Interval{Microseconds: (200 * time.Millisecond).Microseconds(), Valid: true},
	})
	if err != nil {
		t.Fatalf("FailStaleSubmissions: %v", err)
	}
	if len(swept) != 1 || swept[0] != stale.ID {
		t.Fatalf("swept %v, want only %v", swept, stale.ID)
	}

	got, err := queries.GetSubmissionByID(ctx, stale.ID)
	if err != nil {
		t.Fatalf("GetSubmissionByID: %v", err)
	}
	if got.Status != db.SubmissionStatusFailed || got.ErrorMessage.String != "worker stopped" || !got.CompletedAt.Valid {
		t.Errorf("stale submission = status %v, error %q, completed_at valid %v; want failed, %q, valid",
			got.Status, got.ErrorMessage.String, got.CompletedAt.Valid, "worker stopped")
	}
	for name, want := range map[string]struct {
		id     pgtype.UUID
		status db.SubmissionStatus
	}{
		"pending":   {pending.ID, db.SubmissionStatusPending},
		"completed": {completed.ID, db.SubmissionStatusCompleted},
		"alive":     {alive.ID, db.SubmissionStatusRunning},
	} {
		if got := status(t, queries, want.id); got != want.status {
			t.Errorf("%s submission status = %v, want %v", name, got, want.status)
		}
	}
}

func TestFailedSubmissionIsFinal(t *testing.T) {
	queries, cleanup := setup(t)
	defer cleanup()
	ctx := context.Background()

	problem, err := queries.GetProblemBySlug(ctx, "reverse-string")
	if err != nil {
		t.Fatalf("GetProblemBySlug: %v", err)
	}
	sub := createSubmission(t, queries, problem.ID)
	if err := queries.MarkSubmissionFailed(ctx, db.MarkSubmissionFailedParams{
		ID:           sub.ID,
		ErrorMessage: pgtype.Text{String: "first error", Valid: true},
	}); err != nil {
		t.Fatalf("MarkSubmissionFailed: %v", err)
	}

	// A late result or a second failure must not change a failed submission.
	if err := queries.MarkSubmissionCompleted(ctx, db.MarkSubmissionCompletedParams{
		ID:             sub.ID,
		OverallVerdict: db.NullVerdict{Verdict: db.VerdictAccepted, Valid: true},
	}); err != nil {
		t.Fatalf("MarkSubmissionCompleted: %v", err)
	}
	if err := queries.MarkSubmissionFailed(ctx, db.MarkSubmissionFailedParams{
		ID:           sub.ID,
		ErrorMessage: pgtype.Text{String: "second error", Valid: true},
	}); err != nil {
		t.Fatalf("MarkSubmissionFailed: %v", err)
	}
	if err := queries.MarkSubmissionRunning(ctx, sub.ID); err != nil {
		t.Fatalf("MarkSubmissionRunning: %v", err)
	}
	if err := queries.RefreshSubmissionHeartbeat(ctx, sub.ID); err != nil {
		t.Fatalf("RefreshSubmissionHeartbeat: %v", err)
	}

	got, err := queries.GetSubmissionByID(ctx, sub.ID)
	if err != nil {
		t.Fatalf("GetSubmissionByID: %v", err)
	}
	if got.Status != db.SubmissionStatusFailed || got.ErrorMessage.String != "first error" || got.OverallVerdict.Valid || got.HeartbeatAt.Valid {
		t.Errorf("submission = status %v, error %q, verdict valid %v, heartbeat valid %v; want failed, %q, no verdict, no heartbeat",
			got.Status, got.ErrorMessage.String, got.OverallVerdict.Valid, got.HeartbeatAt.Valid, "first error")
	}
}

func TestMarkSubmissionCompletedRequiresRunning(t *testing.T) {
	queries, cleanup := setup(t)
	defer cleanup()
	ctx := context.Background()

	problem, err := queries.GetProblemBySlug(ctx, "reverse-string")
	if err != nil {
		t.Fatalf("GetProblemBySlug: %v", err)
	}
	sub := createSubmission(t, queries, problem.ID)

	if err := queries.MarkSubmissionCompleted(ctx, db.MarkSubmissionCompletedParams{
		ID:             sub.ID,
		OverallVerdict: db.NullVerdict{Verdict: db.VerdictAccepted, Valid: true},
	}); err != nil {
		t.Fatalf("MarkSubmissionCompleted: %v", err)
	}
	if got := status(t, queries, sub.ID); got != db.SubmissionStatusPending {
		t.Errorf("status after completing a pending submission = %v, want pending", got)
	}
}

package worker_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Neukz/code-arena/internal/db"
	"github.com/Neukz/code-arena/internal/models"
	"github.com/Neukz/code-arena/internal/queue"
	"github.com/Neukz/code-arena/internal/sandbox"
	"github.com/Neukz/code-arena/internal/worker"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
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

func closeWithErrorCheck(t *testing.T, closer interface{ Close() error }) {
	t.Helper()
	if err := closer.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
}

func startPostgresForWorker(t *testing.T) (*postgres.PostgresContainer, string) {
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

func runMigrationsForWorker(t *testing.T, pool *pgxpool.Pool) {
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

func setupDBForWorker(t *testing.T) (*db.Queries, *pgxpool.Pool, func()) {
	t.Helper()
	ctx := context.Background()

	ctr, connStr := startPostgresForWorker(t)
	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		_ = ctr.Terminate(ctx)
		t.Fatalf("failed to create pool: %v", err)
	}

	if err := waitForPostgresForWorker(ctx, pool); err != nil {
		pool.Close()
		_ = ctr.Terminate(ctx)
		t.Fatalf("postgres did not become ready: %v", err)
	}

	runMigrationsForWorker(t, pool)

	cleanup := func() {
		pool.Close()
		_ = ctr.Terminate(ctx)
	}
	return db.New(pool), pool, cleanup
}

func waitForPostgresForWorker(ctx context.Context, pool *pgxpool.Pool) error {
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

func startRabbitMQForWorker(t *testing.T) (testcontainers.Container, string) {
	t.Helper()
	ctx := context.Background()

	req := testcontainers.ContainerRequest{
		Image:        "rabbitmq:4.3-management-alpine",
		ExposedPorts: []string{"5672/tcp"},
		WaitingFor:   wait.ForListeningPort("5672/tcp"),
		Env: map[string]string{
			"RABBITMQ_DEFAULT_USER": "codearena",
			"RABBITMQ_DEFAULT_PASS": "codearena",
		},
	}

	ctr, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		t.Fatalf("failed to start rabbitmq container: %v", err)
	}

	host, err := ctr.Host(ctx)
	if err != nil {
		_ = ctr.Terminate(ctx)
		t.Fatalf("failed to get container host: %v", err)
	}
	port, err := ctr.MappedPort(ctx, "5672")
	if err != nil {
		_ = ctr.Terminate(ctx)
		t.Fatalf("failed to get mapped port: %v", err)
	}

	url := fmt.Sprintf("amqp://codearena:codearena@%s:%s/", host, port.Port())
	return ctr, url
}

func waitForQueueEmptyForWorker(t *testing.T, conn *amqp.Connection, name string) error {
	t.Helper()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer closeWithErrorCheck(t, ch)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for {
		q, err := ch.QueueDeclarePassive(name, true, false, false, false, nil)
		if err != nil {
			return err
		}
		if q.Messages == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("queue %q was not empty after 10s (had %d messages)", name, q.Messages)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// fakeRunner returns reversed input as output, matching the reverse-string problem,
// without touching Docker.
type fakeRunner struct{}

func (f *fakeRunner) Run(ctx context.Context, req sandbox.RunRequest) ([]sandbox.TestResult, error) {
	results := make([]sandbox.TestResult, len(req.TestCases))
	for i, tc := range req.TestCases {
		reversed := reverseString(tc.Input)
		results[i] = sandbox.TestResult{Stdout: reversed, ExitCode: 0, Duration: 10 * time.Millisecond}
	}
	return results, nil
}

func reverseString(s string) string {
	runes := []rune(s)
	for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
		runes[i], runes[j] = runes[j], runes[i]
	}
	return string(runes)
}

func TestWorker_ProcessesQueuedSubmission(t *testing.T) {
	ctx := context.Background()

	queries, _, cleanupDB := setupDBForWorker(t)
	defer cleanupDB()

	rabbitCtr, amqpURL := startRabbitMQForWorker(t)
	defer func() { _ = rabbitCtr.Terminate(ctx) }()

	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	defer closeWithErrorCheck(t, conn)

	pub, err := queue.NewPublisher(conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	defer closeWithErrorCheck(t, pub)

	problem, err := queries.GetProblemBySlug(ctx, "reverse-string")
	if err != nil {
		t.Fatalf("failed to get problem: %v", err)
	}
	testCases, err := queries.GetTestCasesByProblemID(ctx, problem.ID)
	if err != nil {
		t.Fatalf("failed to get test cases: %v", err)
	}
	if len(testCases) == 0 {
		t.Fatal("expected test cases for reverse-string")
	}

	sub, err := queries.CreateSubmission(ctx, db.CreateSubmissionParams{
		ProblemID:  problem.ID,
		LanguageID: "python",
		SourceCode: "print(input()[::-1])",
	})
	if err != nil {
		t.Fatalf("failed to create submission: %v", err)
	}

	job := models.SubmissionJob{
		SubmissionID: sub.ID.String(),
		ProblemID:    problem.ID.String(),
		LanguageID:   "python",
		SourceCode:   sub.SourceCode,
	}

	pctx, pcancel := context.WithTimeout(ctx, 5*time.Second)
	defer pcancel()
	if err := pub.Publish(pctx, job); err != nil {
		t.Fatalf("failed to publish job: %v", err)
	}

	processor := worker.NewProcessor(queries, &fakeRunner{}, discardLogger())
	handler := worker.Recover(processor.Process, discardLogger())
	consumer, err := queue.NewConsumer(conn, handler, processor.RecordDeadLetter, discardLogger(), 1, 3)
	if err != nil {
		t.Fatalf("failed to create consumer: %v", err)
	}
	defer closeWithErrorCheck(t, consumer)

	consumerCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- consumer.Start(consumerCtx)
	}()

	if err := waitForQueueEmptyForWorker(t, conn, queue.QueueName); err != nil {
		cancel()
		<-errCh
		t.Fatalf("main queue not empty: %v", err)
	}

	cancel()
	select {
	case <-errCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for consumer to stop")
	}

	completed, err := queries.GetSubmissionByID(ctx, sub.ID)
	if err != nil {
		t.Fatalf("failed to get submission: %v", err)
	}
	if completed.Status != db.SubmissionStatusCompleted {
		t.Errorf("submission status = %v, want completed", completed.Status)
	}
	if !completed.OverallVerdict.Valid || completed.OverallVerdict.Verdict != db.VerdictAccepted {
		t.Errorf("overall verdict = %v, want accepted", completed.OverallVerdict)
	}

	results, err := queries.GetSubmissionResultsBySubmissionID(ctx, sub.ID)
	if err != nil {
		t.Fatalf("failed to get results: %v", err)
	}
	if len(results) != len(testCases) {
		t.Errorf("expected %d results, got %d", len(testCases), len(results))
	}
}

// workerEnv is a database and broker with a published reverse-string submission.
type workerEnv struct {
	queries *db.Queries
	conn    *amqp.Connection
	sub     db.Submission
	job     models.SubmissionJob
}

func setupWorkerEnv(t *testing.T) *workerEnv {
	t.Helper()
	ctx := context.Background()

	queries, _, cleanupDB := setupDBForWorker(t)
	t.Cleanup(cleanupDB)

	rabbitCtr, amqpURL := startRabbitMQForWorker(t)
	t.Cleanup(func() { _ = rabbitCtr.Terminate(ctx) })

	conn, err := amqp.Dial(amqpURL)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	t.Cleanup(func() { closeWithErrorCheck(t, conn) })

	problem, err := queries.GetProblemBySlug(ctx, "reverse-string")
	if err != nil {
		t.Fatalf("failed to get problem: %v", err)
	}
	sub, err := queries.CreateSubmission(ctx, db.CreateSubmissionParams{
		ProblemID:  problem.ID,
		LanguageID: "python",
		SourceCode: "print(input()[::-1])",
	})
	if err != nil {
		t.Fatalf("failed to create submission: %v", err)
	}
	return &workerEnv{
		queries: queries,
		conn:    conn,
		sub:     sub,
		job: models.SubmissionJob{
			SubmissionID: sub.ID.String(),
			ProblemID:    problem.ID.String(),
			LanguageID:   "python",
			SourceCode:   sub.SourceCode,
		},
	}
}

// run publishes the job and consumes it with the worker's production wiring until the test ends.
func (e *workerEnv) run(t *testing.T, repo worker.Repository, runner worker.SandboxRunner) {
	t.Helper()
	pub, err := queue.NewPublisher(e.conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	t.Cleanup(func() { closeWithErrorCheck(t, pub) })

	processor := worker.NewProcessor(repo, runner, discardLogger())
	consumer, err := queue.NewConsumer(e.conn, worker.Recover(processor.Process, discardLogger()), processor.RecordDeadLetter, discardLogger(), 1, 3)
	if err != nil {
		t.Fatalf("failed to create consumer: %v", err)
	}
	t.Cleanup(func() { closeWithErrorCheck(t, consumer) })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = consumer.Start(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pcancel()
	if err := pub.Publish(pctx, e.job); err != nil {
		t.Fatalf("failed to publish job: %v", err)
	}
}

func (e *workerEnv) waitForStatus(t *testing.T, want db.SubmissionStatus) db.Submission {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		sub, err := e.queries.GetSubmissionByID(context.Background(), e.sub.ID)
		if err != nil {
			t.Fatalf("failed to get submission: %v", err)
		}
		if sub.Status == want {
			return sub
		}
		if time.Now().After(deadline) {
			t.Fatalf("submission status = %v after 15s, want %v", sub.Status, want)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// flakyRunner fails its first run, then blocks the retry until release is closed.
type flakyRunner struct {
	calls    atomic.Int32
	retrying chan struct{}
	release  chan struct{}
}

func (f *flakyRunner) Run(ctx context.Context, req sandbox.RunRequest) ([]sandbox.TestResult, error) {
	if f.calls.Add(1) == 1 {
		return nil, errors.New("docker unavailable")
	}
	close(f.retrying)
	<-f.release
	return (&fakeRunner{}).Run(ctx, req)
}

func TestWorker_RetryKeepsSubmissionRunning(t *testing.T) {
	env := setupWorkerEnv(t)
	runner := &flakyRunner{retrying: make(chan struct{}), release: make(chan struct{})}
	env.run(t, env.queries, runner)

	select {
	case <-runner.retrying:
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for the retry")
	}
	during, err := env.queries.GetSubmissionByID(context.Background(), env.sub.ID)
	if err != nil {
		t.Fatalf("failed to get submission: %v", err)
	}
	if during.Status != db.SubmissionStatusRunning || during.ErrorMessage.Valid {
		t.Errorf("during retry: status = %v, error = %v; want running with no error", during.Status, during.ErrorMessage)
	}
	close(runner.release)

	done := env.waitForStatus(t, db.SubmissionStatusCompleted)
	if !done.OverallVerdict.Valid || done.OverallVerdict.Verdict != db.VerdictAccepted {
		t.Errorf("overall verdict = %v, want accepted", done.OverallVerdict)
	}
	if done.ErrorMessage.Valid {
		t.Errorf("error message = %q, want none", done.ErrorMessage.String)
	}
}

// failingStatusRepo makes one status write always fail.
type failingStatusRepo struct {
	*db.Queries
	failRunning, failCompleted bool
}

var errStatusWrite = errors.New("connection reset")

func (r *failingStatusRepo) MarkSubmissionRunning(ctx context.Context, id pgtype.UUID) error {
	if r.failRunning {
		return errStatusWrite
	}
	return r.Queries.MarkSubmissionRunning(ctx, id)
}

func (r *failingStatusRepo) MarkSubmissionCompleted(ctx context.Context, arg db.MarkSubmissionCompletedParams) error {
	if r.failCompleted {
		return errStatusWrite
	}
	return r.Queries.MarkSubmissionCompleted(ctx, arg)
}

func TestWorker_DeadLetterAfterStatusWriteErrorMarksFailed(t *testing.T) {
	tests := []struct {
		name      string
		repo      func(*db.Queries) *failingStatusRepo
		wantError string
	}{
		{
			name:      "mark running fails (row stays pending)",
			repo:      func(q *db.Queries) *failingStatusRepo { return &failingStatusRepo{Queries: q, failRunning: true} },
			wantError: "mark running: connection reset",
		},
		{
			name:      "mark completed fails (row stays running)",
			repo:      func(q *db.Queries) *failingStatusRepo { return &failingStatusRepo{Queries: q, failCompleted: true} },
			wantError: "mark completed: connection reset",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := setupWorkerEnv(t)
			env.run(t, tt.repo(env.queries), &fakeRunner{})

			failed := env.waitForStatus(t, db.SubmissionStatusFailed)
			if got := failed.ErrorMessage.String; got != tt.wantError {
				t.Errorf("error message = %q, want %q", got, tt.wantError)
			}
			if !failed.CompletedAt.Valid {
				t.Error("expected completed_at to be set")
			}
		})
	}
}

package queue_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Neukz/code-arena/internal/models"
	"github.com/Neukz/code-arena/internal/queue"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/testcontainers/testcontainers-go"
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

func startRabbitMQ(t *testing.T) (testcontainers.Container, string) {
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

func TestPublisherRoundTrip(t *testing.T) {
	ctr, url := startRabbitMQ(t)
	defer func() { _ = ctr.Terminate(context.Background()) }()

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	defer closeWithErrorCheck(t, conn)

	pub, err := queue.NewPublisher(conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	defer closeWithErrorCheck(t, pub)

	job := models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a12",
		LanguageID:   "python",
		SourceCode:   "print('hello')",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := pub.Publish(ctx, job); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}
	defer closeWithErrorCheck(t, ch)

	msgs, err := ch.Consume(queue.QueueName, "", true, false, false, false, nil)
	if err != nil {
		t.Fatalf("consume: %v", err)
	}

	select {
	case msg := <-msgs:
		var received models.SubmissionJob
		if err := json.Unmarshal(msg.Body, &received); err != nil {
			t.Fatalf("unmarshal message body: %v", err)
		}
		if received != job {
			t.Errorf("received job does not match: got %+v, want %+v", received, job)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for message")
	}
}

func TestPublisherDLQRouting(t *testing.T) {
	ctr, url := startRabbitMQ(t)
	defer func() { _ = ctr.Terminate(context.Background()) }()

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	defer closeWithErrorCheck(t, conn)

	pub, err := queue.NewPublisher(conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	defer closeWithErrorCheck(t, pub)

	job := models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a21",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a22",
		LanguageID:   "go",
		SourceCode:   "package main\nfunc main() {}",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := pub.Publish(ctx, job); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}
	defer closeWithErrorCheck(t, ch)

	msgs, err := ch.Consume(queue.QueueName, "", false, false, false, false, nil)
	if err != nil {
		t.Fatalf("consume: %v", err)
	}

	select {
	case msg := <-msgs:
		if err := msg.Nack(false, false); err != nil {
			t.Fatalf("nack message: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for message to nack")
	}

	dlqCh, err := conn.Channel()
	if err != nil {
		t.Fatalf("open dlq channel: %v", err)
	}
	defer closeWithErrorCheck(t, dlqCh)

	dlqMsgs, err := dlqCh.Consume(queue.DLQQueueName, "", true, false, false, false, nil)
	if err != nil {
		t.Fatalf("consume dlq: %v", err)
	}

	select {
	case msg := <-dlqMsgs:
		var received models.SubmissionJob
		if err := json.Unmarshal(msg.Body, &received); err != nil {
			t.Fatalf("unmarshal dlq message body: %v", err)
		}
		if received.SubmissionID != job.SubmissionID {
			t.Errorf("dlq message submission_id mismatch: got %s, want %s", received.SubmissionID, job.SubmissionID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for dlq message")
	}
}

func TestMainExchangeCannotReachDLQ(t *testing.T) {
	ctr, url := startRabbitMQ(t)
	defer func() { _ = ctr.Terminate(context.Background()) }()

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	defer closeWithErrorCheck(t, conn)

	pub, err := queue.NewPublisher(conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	defer closeWithErrorCheck(t, pub)

	ch, err := conn.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}
	defer closeWithErrorCheck(t, ch)

	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	if err := ch.Confirm(false); err != nil {
		t.Fatalf("enable confirms: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	confirm, err := ch.PublishWithDeferredConfirmWithContext(ctx, queue.ExchangeName, queue.DLQRoutingKey, true, false, amqp.Publishing{Body: []byte("{}")})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := confirm.WaitContext(ctx); err != nil {
		t.Fatalf("wait for confirm: %v", err)
	}

	// The broker sends a return before the confirm of an unroutable mandatory message.
	select {
	case <-returns:
	default:
		t.Fatalf("message published to exchange %q with key %q was routed; want it unroutable", queue.ExchangeName, queue.DLQRoutingKey)
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type deadLetter struct {
	job models.SubmissionJob
	err error
}

// recordDeadLetters returns a DeadLetterFunc that sends each call to the returned channel.
func recordDeadLetters() (queue.DeadLetterFunc, chan deadLetter) {
	ch := make(chan deadLetter, 10)
	return func(ctx context.Context, job models.SubmissionJob, err error) {
		ch <- deadLetter{job: job, err: err}
	}, ch
}

func expectDeadLetter(t *testing.T, ch chan deadLetter, job models.SubmissionJob, wantErr string) {
	t.Helper()
	select {
	case got := <-ch:
		if got.job != job {
			t.Errorf("dead-lettered job = %+v, want %+v", got.job, job)
		}
		if got.err == nil || got.err.Error() != wantErr {
			t.Errorf("dead-letter error = %v, want %q", got.err, wantErr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for dead-letter callback")
	}
	select {
	case extra := <-ch:
		t.Errorf("dead-letter callback called again for %+v", extra.job)
	default:
	}
}

func waitForQueueEmpty(t *testing.T, conn *amqp.Connection, name string) error {
	t.Helper()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer closeWithErrorCheck(t, ch)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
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
			return fmt.Errorf("queue %q was not empty after 5s (had %d messages)", name, q.Messages)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func waitForQueueMessageCount(t *testing.T, conn *amqp.Connection, name string, count int) error {
	t.Helper()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer closeWithErrorCheck(t, ch)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for {
		q, err := ch.QueueDeclarePassive(name, true, false, false, false, nil)
		if err != nil {
			return err
		}
		if q.Messages == count {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("queue %q did not reach %d messages after 5s (had %d)", name, count, q.Messages)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func TestConsumerAcksOnSuccess(t *testing.T) {
	ctr, url := startRabbitMQ(t)
	defer func() { _ = ctr.Terminate(context.Background()) }()

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	defer closeWithErrorCheck(t, conn)

	pub, err := queue.NewPublisher(conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	defer closeWithErrorCheck(t, pub)

	handled := make(chan models.SubmissionJob, 1)
	handler := func(ctx context.Context, job models.SubmissionJob) error {
		handled <- job
		return nil
	}

	consumer, err := queue.NewConsumer(conn, handler, nil, discardLogger(), 1)
	if err != nil {
		t.Fatalf("failed to create consumer: %v", err)
	}
	defer closeWithErrorCheck(t, consumer)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = consumer.Start(ctx)
	}()

	job := models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a31",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a32",
		LanguageID:   "python",
		SourceCode:   "print('ok')",
	}

	pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pcancel()
	if err := pub.Publish(pctx, job); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	select {
	case received := <-handled:
		if received != job {
			t.Errorf("received job does not match: got %+v, want %+v", received, job)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for handler")
	}

	if err := waitForQueueEmpty(t, conn, queue.QueueName); err != nil {
		t.Fatalf("main queue not empty: %v", err)
	}
}

func TestConsumerRoutesToDLQAfterMaxRetries(t *testing.T) {
	ctr, url := startRabbitMQ(t)
	defer func() { _ = ctr.Terminate(context.Background()) }()

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	defer closeWithErrorCheck(t, conn)

	pub, err := queue.NewPublisher(conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	defer closeWithErrorCheck(t, pub)

	var calls atomic.Int32
	handler := func(ctx context.Context, job models.SubmissionJob) error {
		calls.Add(1)
		return errors.New("always fail")
	}

	onDeadLetter, deadLetters := recordDeadLetters()
	consumer, err := queue.NewConsumer(conn, handler, onDeadLetter, discardLogger(), 1)
	if err != nil {
		t.Fatalf("failed to create consumer: %v", err)
	}
	defer closeWithErrorCheck(t, consumer)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = consumer.Start(ctx)
	}()

	job := models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a41",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a42",
		LanguageID:   "go",
		SourceCode:   "package main\nfunc main() {}",
	}

	pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pcancel()
	if err := pub.Publish(pctx, job); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	if err := waitForQueueMessageCount(t, conn, queue.DLQQueueName, 1); err != nil {
		t.Fatalf("dlq message count: %v", err)
	}
	if err := waitForQueueEmpty(t, conn, queue.QueueName); err != nil {
		t.Fatalf("main queue not empty: %v", err)
	}
	// The first attempt plus one per retry; the DLQ count above makes this final.
	if got, want := calls.Load(), int32(queue.MaxRetries+1); got != want {
		t.Errorf("handler called %d times, want %d", got, want)
	}
	expectDeadLetter(t, deadLetters, job, "always fail")
}

// A worker that dies while holding a job never acks or rejects it. The broker counts
// each such delivery, so a job that keeps killing workers still reaches the DLQ.
func TestCrashedDeliveriesAreDeadLettered(t *testing.T) {
	ctr, url := startRabbitMQ(t)
	defer func() { _ = ctr.Terminate(context.Background()) }()

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	defer closeWithErrorCheck(t, conn)

	pub, err := queue.NewPublisher(conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	defer closeWithErrorCheck(t, pub)

	pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pcancel()
	if err := pub.Publish(pctx, models.SubmissionJob{SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a51"}); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	// The first delivery plus one per retry.
	for attempt := 1; attempt <= queue.MaxRetries+1; attempt++ {
		crashed, err := amqp.Dial(url)
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		ch, err := crashed.Channel()
		if err != nil {
			t.Fatalf("open channel: %v", err)
		}
		if _, ok, err := ch.Get(queue.QueueName, false); err != nil || !ok {
			t.Fatalf("attempt %d: get = %v, %v; want a delivery", attempt, ok, err)
		}
		// Closing the connection without an ack is what a crashed worker looks like to the broker.
		if err := crashed.Close(); err != nil {
			t.Fatalf("close: %v", err)
		}
		if attempt <= queue.MaxRetries {
			if err := waitForQueueMessageCount(t, conn, queue.QueueName, 1); err != nil {
				t.Fatalf("attempt %d: job not requeued: %v", attempt, err)
			}
		}
	}

	if err := waitForQueueMessageCount(t, conn, queue.DLQQueueName, 1); err != nil {
		t.Fatalf("dlq message count: %v", err)
	}
	if err := waitForQueueEmpty(t, conn, queue.QueueName); err != nil {
		t.Fatalf("main queue not empty: %v", err)
	}
}

func TestConsumerDeadLettersPermanentErrorsWithoutRetry(t *testing.T) {
	ctr, url := startRabbitMQ(t)
	defer func() { _ = ctr.Terminate(context.Background()) }()

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	defer closeWithErrorCheck(t, conn)

	pub, err := queue.NewPublisher(conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	defer closeWithErrorCheck(t, pub)

	var calls atomic.Int32
	handler := func(ctx context.Context, job models.SubmissionJob) error {
		calls.Add(1)
		return queue.Permanent(errors.New("bad data"))
	}

	onDeadLetter, deadLetters := recordDeadLetters()
	consumer, err := queue.NewConsumer(conn, handler, onDeadLetter, discardLogger(), 1)
	if err != nil {
		t.Fatalf("failed to create consumer: %v", err)
	}
	defer closeWithErrorCheck(t, consumer)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = consumer.Start(ctx)
	}()

	job := models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a43",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a44",
		LanguageID:   "python",
		SourceCode:   "print(1)",
	}

	pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pcancel()
	if err := pub.Publish(pctx, job); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	if err := waitForQueueMessageCount(t, conn, queue.DLQQueueName, 1); err != nil {
		t.Fatalf("dlq message count: %v", err)
	}
	if err := waitForQueueEmpty(t, conn, queue.QueueName); err != nil {
		t.Fatalf("main queue not empty: %v", err)
	}
	// A message only reaches the DLQ after its last attempt, so the count is final here:
	// 1 means it skipped retries; the normal path would give 4 (first try + 3 retries).
	if got := calls.Load(); got != 1 {
		t.Errorf("handler called %d times, want 1", got)
	}
	// The callback gets the handler's own message, without the "permanent failure" marker.
	expectDeadLetter(t, deadLetters, job, "bad data")
}

func TestConsumerRetriesThenSucceeds(t *testing.T) {
	ctr, url := startRabbitMQ(t)
	defer func() { _ = ctr.Terminate(context.Background()) }()

	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatalf("failed to dial rabbitmq: %v", err)
	}
	defer closeWithErrorCheck(t, conn)

	pub, err := queue.NewPublisher(conn)
	if err != nil {
		t.Fatalf("failed to create publisher: %v", err)
	}
	defer closeWithErrorCheck(t, pub)

	var attempts atomic.Int32
	succeeded := make(chan struct{})
	handler := func(ctx context.Context, job models.SubmissionJob) error {
		if attempts.Add(1) < 2 {
			return errors.New("retry once")
		}
		close(succeeded)
		return nil
	}

	onDeadLetter, deadLetters := recordDeadLetters()
	consumer, err := queue.NewConsumer(conn, handler, onDeadLetter, discardLogger(), 1)
	if err != nil {
		t.Fatalf("failed to create consumer: %v", err)
	}
	defer closeWithErrorCheck(t, consumer)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = consumer.Start(ctx)
	}()

	job := models.SubmissionJob{
		SubmissionID: "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a51",
		ProblemID:    "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a52",
		LanguageID:   "javascript",
		SourceCode:   "console.log('ok')",
	}

	pctx, pcancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pcancel()
	if err := pub.Publish(pctx, job); err != nil {
		t.Fatalf("publish failed: %v", err)
	}

	// The queue counts only ready messages, so it looks empty while a delivery is in flight.
	select {
	case <-succeeded:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the retry to succeed")
	}
	if err := waitForQueueEmpty(t, conn, queue.QueueName); err != nil {
		t.Fatalf("main queue not empty: %v", err)
	}
	if err := waitForQueueEmpty(t, conn, queue.DLQQueueName); err != nil {
		t.Fatalf("dlq not empty: %v", err)
	}

	if got := attempts.Load(); got != 2 {
		t.Errorf("expected 2 attempts, got %d", got)
	}
	select {
	case got := <-deadLetters:
		t.Errorf("dead-letter callback called for a job that succeeded on retry: %+v", got.job)
	default:
	}
}

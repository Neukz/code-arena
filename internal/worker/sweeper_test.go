package worker_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Neukz/code-arena/internal/db"
	"github.com/Neukz/code-arena/internal/worker"
	"github.com/jackc/pgx/v5/pgtype"
)

type stubSweepRepository struct {
	mu    sync.Mutex
	calls []db.FailStaleSubmissionsParams
}

func (s *stubSweepRepository) FailStaleSubmissions(ctx context.Context, arg db.FailStaleSubmissionsParams) ([]pgtype.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, arg)
	return []pgtype.UUID{testUUID(9)}, nil
}

func (s *stubSweepRepository) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

func TestSweeper_SweepsAtStartAndOnEveryTickUntilCancelled(t *testing.T) {
	repo := &stubSweepRepository{}
	sweeper := worker.NewSweeper(repo, discardLogger(), 20*time.Millisecond, time.Minute)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		sweeper.Run(ctx)
		close(done)
	}()

	time.Sleep(70 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return after its context was cancelled")
	}

	// One sweep at start, then one per 20ms tick.
	calls := repo.callCount()
	if calls < 3 {
		t.Fatalf("swept %d times in 70ms with a 20ms interval, want at least 3", calls)
	}
	first := repo.calls[0]
	if want := time.Minute.Microseconds(); first.StaleAfter.Microseconds != want || !first.StaleAfter.Valid {
		t.Errorf("StaleAfter = %+v, want %d microseconds", first.StaleAfter, want)
	}
	if !first.ErrorMessage.Valid || first.ErrorMessage.String == "" {
		t.Error("sweep has no error message for the failed submissions")
	}

	time.Sleep(50 * time.Millisecond)
	if after := repo.callCount(); after != calls {
		t.Errorf("swept %d more times after Run returned, want 0", after-calls)
	}
}

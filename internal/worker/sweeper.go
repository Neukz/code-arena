package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/Neukz/code-arena/internal/db"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// SweepInterval is how often each worker sweeps for stuck submissions.
	SweepInterval = 30 * time.Second
	// StaleAfter is how long a running submission's heartbeat may go without a
	// refresh before the sweep fails it: several missed heartbeats, not one.
	StaleAfter = time.Minute
)

const staleErrorMessage = "the worker running this submission stopped before it finished"

// SweepRepository describes the data access the sweeper needs.
type SweepRepository interface {
	FailStaleSubmissions(ctx context.Context, arg db.FailStaleSubmissionsParams) ([]pgtype.UUID, error)
}

// Sweeper fails running submissions whose heartbeat has stopped, because no
// worker is working on them any more: the worker crashed, the job was
// dead-lettered while the database was down, or the job was removed by hand.
// Every worker runs one; the sweep is a single idempotent update, so sweeps
// from several workers at once do no harm.
type Sweeper struct {
	queries    SweepRepository
	log        *slog.Logger
	interval   time.Duration
	staleAfter time.Duration
}

// NewSweeper creates a sweeper that runs every interval and fails running
// submissions whose heartbeat is older than staleAfter.
func NewSweeper(queries SweepRepository, log *slog.Logger, interval, staleAfter time.Duration) *Sweeper {
	return &Sweeper{queries: queries, log: log, interval: interval, staleAfter: staleAfter}
}

// Run sweeps once at start and then every interval until ctx is cancelled.
func (s *Sweeper) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		s.sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Sweeper) sweep(ctx context.Context) {
	ids, err := s.queries.FailStaleSubmissions(ctx, db.FailStaleSubmissionsParams{
		ErrorMessage: pgtype.Text{String: staleErrorMessage, Valid: true},
		StaleAfter:   pgtype.Interval{Microseconds: s.staleAfter.Microseconds(), Valid: true},
	})
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("failed to sweep stuck submissions", slog.String("error", err.Error()))
		}
		return
	}
	for _, id := range ids {
		s.log.Warn("marked stuck submission failed", slog.String("submission_id", id.String()))
	}
}

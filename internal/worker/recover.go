package worker

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Neukz/code-arena/internal/models"
	"github.com/Neukz/code-arena/internal/queue"
)

// Recover returns a queue.Handler that recovers from panics in the wrapped handler.
// A panic becomes a permanent error, so the job goes straight to the DLQ (and the
// consumer's dead-letter callback marks the submission failed); a panic is a bug
// a retry will not fix.
func Recover(handler queue.Handler, log *slog.Logger) queue.Handler {
	return func(ctx context.Context, job models.SubmissionJob) (err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic recovered while processing job",
					slog.String("submission_id", job.SubmissionID),
					slog.Any("recover", r),
				)
				err = queue.Permanent(fmt.Errorf("panic: %v", r))
			}
		}()
		return handler(ctx, job)
	}
}

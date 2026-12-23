package worker

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Neukz/code-arena/internal/db"
	"github.com/Neukz/code-arena/internal/models"
	"github.com/Neukz/code-arena/internal/queue"
	"github.com/jackc/pgx/v5/pgtype"
)

// Recover returns a queue.Handler that recovers from panics in the wrapped handler.
// On panic, it attempts to mark the submission as failed and returns a permanent
// error so the message goes straight to the DLQ; a panic is a bug a retry will not fix.
func Recover(handler queue.Handler, queries Repository, log *slog.Logger) queue.Handler {
	return func(ctx context.Context, job models.SubmissionJob) (err error) {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic recovered while processing job",
					slog.String("submission_id", job.SubmissionID),
					slog.Any("recover", r),
				)
				panicErr := fmt.Errorf("panic: %v", r)
				err = queue.Permanent(panicErr)

				if id, parseErr := parseUUID(job.SubmissionID); parseErr == nil {
					if markErr := queries.MarkSubmissionFailed(ctx, db.MarkSubmissionFailedParams{
						ID:           id,
						ErrorMessage: pgtype.Text{String: panicErr.Error(), Valid: true},
					}); markErr != nil {
						log.Error("failed to mark submission failed after panic",
							slog.String("submission_id", job.SubmissionID),
							slog.String("error", markErr.Error()),
						)
					}
				}
			}
		}()
		return handler(ctx, job)
	}
}

-- name: Ping :one
SELECT 1;

-- name: CreateSubmission :one
INSERT INTO submissions (problem_id, language_id, source_code)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetSubmissionByID :one
SELECT * FROM submissions
WHERE id = $1;

-- name: MarkSubmissionRunning :exec
UPDATE submissions
SET status = 'running', heartbeat_at = now(), updated_at = now()
WHERE id = $1 AND status = 'pending';

-- name: RefreshSubmissionHeartbeat :exec
UPDATE submissions
SET heartbeat_at = now()
WHERE id = $1 AND status = 'running';

-- name: MarkSubmissionCompleted :exec
UPDATE submissions
SET status = 'completed', overall_verdict = $2, completed_at = now(), updated_at = now()
WHERE id = $1 AND status = 'running';

-- name: MarkSubmissionFailed :exec
UPDATE submissions
SET status = 'failed', error_message = $2, completed_at = now(), updated_at = now()
WHERE id = $1 AND status IN ('pending', 'running');

-- name: FailStaleSubmissions :many
UPDATE submissions
SET status = 'failed', error_message = sqlc.arg(error_message), completed_at = now(), updated_at = now()
WHERE status = 'running'
  AND heartbeat_at < now() - sqlc.arg(stale_after)::interval
RETURNING id;

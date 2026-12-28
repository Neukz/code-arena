-- +goose Up
ALTER TABLE submissions ADD COLUMN heartbeat_at TIMESTAMPTZ;
-- Submissions already running start from when they started running.
UPDATE submissions SET heartbeat_at = updated_at WHERE status = 'running';

-- +goose Down
ALTER TABLE submissions DROP COLUMN heartbeat_at;

-- Snapshot of the event's details at the time of the notification (issue #17).
ALTER TABLE notifications ADD COLUMN IF NOT EXISTS details TEXT NOT NULL DEFAULT '';

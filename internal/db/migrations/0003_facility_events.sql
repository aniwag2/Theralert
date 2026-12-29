-- An event with no group belongs to the facility's common calendar (issue #15).
ALTER TABLE events ALTER COLUMN group_id DROP NOT NULL;
CREATE INDEX IF NOT EXISTS idx_events_facility ON events(org_id) WHERE group_id IS NULL;

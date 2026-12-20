-- Closing a group (06A): archive is separate from delete. Deleting asks a
-- second Group Admin when there are several, then keeps the group recoverable
-- for a recovery period before it is purged.
ALTER TABLE groups ADD COLUMN deletion_requested_at TEXT;
ALTER TABLE groups ADD COLUMN deletion_requested_by TEXT REFERENCES memberships (id);
ALTER TABLE groups ADD COLUMN deleted_at TEXT;

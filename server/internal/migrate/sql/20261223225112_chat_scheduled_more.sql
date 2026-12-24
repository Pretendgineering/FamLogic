-- Scheduled messages can carry files and can repeat (06J). Files are sealed blobs owned by the scheduled message
-- until it goes, then handed to the message that was sent. A repeating message is text only.
ALTER TABLE chat_scheduled ADD COLUMN repeat TEXT NOT NULL DEFAULT '';
ALTER TABLE chat_scheduled ADD COLUMN repeat_until TEXT NOT NULL DEFAULT '';
CREATE TABLE chat_scheduled_files (
  scheduled_id TEXT NOT NULL,
  blob_id TEXT NOT NULL,
  position INTEGER NOT NULL,
  name TEXT NOT NULL,
  content_type TEXT NOT NULL,
  size INTEGER NOT NULL,
  PRIMARY KEY (scheduled_id, blob_id)
) STRICT;

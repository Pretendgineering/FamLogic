-- Files in chat messages (06J, 02D). The file itself is a sealed blob owned by the message; this table says which
-- files belong to which message and in what order, with what the person saw when it was sent.
CREATE TABLE chat_attachments (
  message_id TEXT NOT NULL,
  blob_id TEXT NOT NULL,
  position INTEGER NOT NULL,
  name TEXT NOT NULL,
  content_type TEXT NOT NULL,
  size INTEGER NOT NULL,
  PRIMARY KEY (message_id, blob_id)
) STRICT;

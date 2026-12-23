-- Scheduled messages (06J). The server holds the message, sealed, until its time. At delivery the sender's rights,
-- membership and the conversation are checked again, and if who would receive it changed since it was scheduled
-- it is held for the sender to look at instead of being sent.
CREATE TABLE chat_scheduled (
  id TEXT PRIMARY KEY,
  group_id TEXT NOT NULL,
  conversation_id TEXT NOT NULL,
  sender TEXT NOT NULL,
  send_at TEXT NOT NULL,
  sealed BLOB NOT NULL,
  audience TEXT NOT NULL,
  state TEXT NOT NULL,
  reason TEXT NOT NULL,
  created_at TEXT NOT NULL,
  sent_message_id TEXT NOT NULL
) STRICT;
CREATE INDEX chat_scheduled_due ON chat_scheduled (state, send_at);
CREATE INDEX chat_scheduled_sender ON chat_scheduled (sender, state);

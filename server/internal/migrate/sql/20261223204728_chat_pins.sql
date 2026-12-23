-- Pinned messages (06J, 02D). A pin points at a message and keeps no copy of it, so pinning never extends how
-- long a message is kept, never shows a deleted message and never gives anyone history they could not read.
-- owner_id is the person a personal pin belongs to; it is empty for a pin everyone in the conversation sees.
CREATE TABLE chat_pins (
  id TEXT PRIMARY KEY,
  group_id TEXT NOT NULL,
  conversation_id TEXT NOT NULL,
  message_id TEXT NOT NULL,
  owner_id TEXT NOT NULL,
  pinned_by TEXT NOT NULL,
  created_at TEXT NOT NULL,
  expires_at TEXT NOT NULL
) STRICT;
CREATE INDEX chat_pins_conversation ON chat_pins (conversation_id, owner_id);
CREATE UNIQUE INDEX chat_pins_once ON chat_pins (message_id, owner_id);

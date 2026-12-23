-- Chat editing, deleting, reactions and read state (S18, spec 06L, 02N). Additive only.
--
-- An edit keeps the sent time (so Chat Supervision intervals still decide who may read it) and moves the
-- previous text, sealed like the message, into chat_message_versions. Deleting for everyone leaves a visible
-- placeholder; the content is held until held_until so a report can still be reviewed, then it is emptied.
-- Deleting for me hides one person's copy only.
ALTER TABLE chat_messages ADD COLUMN edited_at TEXT NOT NULL DEFAULT '';
ALTER TABLE chat_messages ADD COLUMN deleted_at TEXT NOT NULL DEFAULT '';
ALTER TABLE chat_messages ADD COLUMN deleted_by TEXT NOT NULL DEFAULT '';
ALTER TABLE chat_messages ADD COLUMN held_until TEXT NOT NULL DEFAULT '';

CREATE TABLE chat_message_versions (
  message_id TEXT NOT NULL,
  version INTEGER NOT NULL,
  replaced_at TEXT NOT NULL,
  sealed BLOB NOT NULL,
  PRIMARY KEY (message_id, version)
) STRICT;

CREATE TABLE chat_hidden (
  message_id TEXT NOT NULL,
  membership_id TEXT NOT NULL,
  PRIMARY KEY (message_id, membership_id)
) STRICT;

CREATE TABLE chat_reactions (
  message_id TEXT NOT NULL,
  membership_id TEXT NOT NULL,
  emoji TEXT NOT NULL,
  PRIMARY KEY (message_id, membership_id, emoji)
) STRICT;

-- The newest message a person has read in a conversation: everything sent after it is unread.
CREATE TABLE chat_reads (
  conversation_id TEXT NOT NULL,
  membership_id TEXT NOT NULL,
  read_through TEXT NOT NULL,
  PRIMARY KEY (conversation_id, membership_id)
) STRICT;

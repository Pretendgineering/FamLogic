-- Chat core (S18, spec 02B to 02D, 06J, 06K). Message bodies are class sensitive and sealed per group;
-- only ids, group, conversation, sender and times are plain, because every read checks them. Additive.
CREATE TABLE chat_conversations (
  id TEXT PRIMARY KEY,
  group_id TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('channel', 'direct', 'multi')),
  title TEXT NOT NULL DEFAULT '',
  pair_key TEXT NOT NULL DEFAULT '',
  created_by TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
) STRICT;
-- one group channel per group, and one direct conversation per pair of members
CREATE UNIQUE INDEX chat_one_channel ON chat_conversations (group_id) WHERE kind = 'channel';
CREATE UNIQUE INDEX chat_one_direct ON chat_conversations (group_id, pair_key) WHERE kind = 'direct';

-- Who is in a private conversation and from when they may read. A group channel has no rows: every
-- active member takes part. history_from is when their readable history starts.
CREATE TABLE chat_participants (
  conversation_id TEXT NOT NULL,
  membership_id TEXT NOT NULL,
  joined_at TEXT NOT NULL,
  history_from TEXT NOT NULL,
  left_at TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (conversation_id, membership_id)
) STRICT;
CREATE INDEX chat_participants_member ON chat_participants (membership_id);

CREATE TABLE chat_messages (
  id TEXT PRIMARY KEY,
  conversation_id TEXT NOT NULL,
  group_id TEXT NOT NULL,
  sender TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL CHECK (kind IN ('message', 'system')),
  sent_at TEXT NOT NULL,
  sealed BLOB NOT NULL
) STRICT;
CREATE INDEX chat_messages_by_conversation ON chat_messages (conversation_id, sent_at, id);

-- Chat Supervision: a designated guardian reads messages sent inside an interval, prospectively only.
-- Authority is checked when reading, not stored.
CREATE TABLE chat_supervision (
  id TEXT PRIMARY KEY,
  group_id TEXT NOT NULL,
  supervised TEXT NOT NULL,
  guardian TEXT NOT NULL,
  start_at TEXT NOT NULL,
  end_at TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX chat_supervision_by_member ON chat_supervision (group_id, supervised);

-- Approved contacts for people who may only message approved contacts (06J).
CREATE TABLE chat_contacts (
  group_id TEXT NOT NULL,
  membership_id TEXT NOT NULL,
  contact_id TEXT NOT NULL,
  approved_by TEXT NOT NULL,
  approved_at TEXT NOT NULL,
  PRIMARY KEY (group_id, membership_id, contact_id)
) STRICT;

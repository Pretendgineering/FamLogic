-- Polls in Chat (S18, spec XC-POLLS): a poll in a conversation is a chat message of kind poll plus a poll record on
-- the shared polls service, hosted by that message. This table says which messages carry a poll (done = 1 once the poll exists; before that the row only reserves the
-- message as the host of the one poll it is about to get). Additive.
CREATE TABLE chat_polls (
  message_id TEXT PRIMARY KEY,
  conversation_id TEXT NOT NULL,
  group_id TEXT NOT NULL,
  done INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX chat_polls_conversation ON chat_polls (conversation_id);

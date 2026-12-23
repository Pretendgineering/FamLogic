-- Blocking a person in Chat (06J). A block is one person's own choice: it hides what the other person sends
-- them, stops direct messages in both directions and stops new conversations between the two. It never changes
-- what a guardian under Chat Supervision can read, and never tells the other person.
CREATE TABLE chat_blocks (
  group_id TEXT NOT NULL,
  membership_id TEXT NOT NULL,
  blocked_id TEXT NOT NULL,
  created_at TEXT NOT NULL,
  PRIMARY KEY (group_id, membership_id, blocked_id)
) STRICT;

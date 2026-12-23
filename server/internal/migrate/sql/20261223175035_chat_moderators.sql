-- Who reviews reported chat messages (S18, spec 06L). Additive only.
--
-- Group Admin authority is held automatically for every grant, but the spec says it must not confer authority
-- over private conversations. Reviewing reports therefore is not a policy action: a Group Admin names the
-- reviewers explicitly here, the list is visible to everyone in the group, and nobody is a reviewer until named.
CREATE TABLE chat_moderators (
  group_id TEXT NOT NULL,
  membership_id TEXT NOT NULL,
  named_by TEXT NOT NULL,
  named_at TEXT NOT NULL,
  PRIMARY KEY (group_id, membership_id)
) STRICT;

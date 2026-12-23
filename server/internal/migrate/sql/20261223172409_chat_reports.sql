-- Chat reports and moderation review (S18, spec 06J, 06L). Additive only.
--
-- A report names one message and holds why it was reported, sealed like the message. While a report is open the
-- message's content is never emptied by the 30 day sweep, even if the message was deleted for everyone.
-- Reviewing is limited to people who hold the moderate action, and every review is recorded.
CREATE TABLE chat_reports (
  id TEXT PRIMARY KEY,
  group_id TEXT NOT NULL,
  conversation_id TEXT NOT NULL,
  message_id TEXT NOT NULL,
  reporter TEXT NOT NULL,
  reason_sealed BLOB NOT NULL,
  created_at TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('open', 'dismissed', 'removed')),
  resolved_by TEXT NOT NULL DEFAULT '',
  resolved_at TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX chat_reports_by_group ON chat_reports (group_id, state, created_at);
CREATE UNIQUE INDEX chat_reports_one_open ON chat_reports (message_id, reporter) WHERE state = 'open';

CREATE TABLE chat_report_reads (
  report_id TEXT NOT NULL,
  reviewer TEXT NOT NULL,
  read_at TEXT NOT NULL
) STRICT;
CREATE INDEX chat_report_reads_by_report ON chat_report_reads (report_id, read_at);

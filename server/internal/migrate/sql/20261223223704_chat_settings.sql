-- Chat settings (06J, 06L). A group may change how long people can edit or delete for everyone; a member may be
-- limited in which kinds of file they can send. Nothing here is stored for a group or member that was never
-- changed: the defaults apply, so existing groups are untouched.
CREATE TABLE chat_group_settings (
  group_id TEXT PRIMARY KEY,
  edit_minutes INTEGER NOT NULL,
  delete_minutes INTEGER NOT NULL,
  changed_by TEXT NOT NULL,
  changed_at TEXT NOT NULL
) STRICT;
CREATE TABLE chat_member_files (
  membership_id TEXT PRIMARY KEY,
  group_id TEXT NOT NULL,
  images INTEGER NOT NULL,
  pdfs INTEGER NOT NULL,
  changed_by TEXT NOT NULL,
  changed_at TEXT NOT NULL
) STRICT;

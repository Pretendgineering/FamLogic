-- Kudos (S21, spec 06N, IDEA-067): a thank-you to one person, optionally private, optionally with
-- stars. Stars from an adult who may adjust the ledger are credited at once; stars proposed by anyone
-- else wait for such an adult. A correction is a linked reversal in the rewards ledger, never an edit
-- of history. This only adds a table; nothing existing changes.
CREATE TABLE kudos (
  id             TEXT PRIMARY KEY,
  group_id       TEXT NOT NULL REFERENCES groups (id),
  from_member    TEXT NOT NULL,
  to_member      TEXT NOT NULL,
  note           TEXT NOT NULL,
  private        INTEGER NOT NULL,
  stars          INTEGER NOT NULL,
  status         TEXT NOT NULL,   -- none, proposed, credited, declined, reversed
  post_id        TEXT NOT NULL DEFAULT '',
  ledger_entry   TEXT NOT NULL DEFAULT '',
  reversal_entry TEXT NOT NULL DEFAULT '',
  decided_by     TEXT NOT NULL DEFAULT '',
  decided_at     TEXT NOT NULL DEFAULT '',
  change_id      TEXT NOT NULL,
  created_at     TEXT NOT NULL
) STRICT;
CREATE INDEX kudos_by_group ON kudos (group_id, created_at);
CREATE UNIQUE INDEX kudos_change ON kudos (group_id, from_member, change_id);

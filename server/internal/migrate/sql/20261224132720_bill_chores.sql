-- Remembers which chore was made for which bill due date (S28), so a sweep that runs again makes none twice and
-- a payment can close the right one. The chore itself is an ordinary task; nothing here makes a task mark a bill
-- paid. A new table only; nothing existing changes.
CREATE TABLE bill_chores (
  bill_id    TEXT NOT NULL,
  occurrence TEXT NOT NULL,
  task_id    TEXT NOT NULL,
  group_id   TEXT NOT NULL,
  made_by    TEXT NOT NULL,
  made_at    TEXT NOT NULL,
  closed_at  TEXT,
  PRIMARY KEY (bill_id, occurrence)
) STRICT;

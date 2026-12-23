-- A chore can be limited to some kinds of day (only on School days) or kept off others (not on Sick days),
-- decided by the day of the person it falls to, and can be marked essential (animal care, medication) so no
-- kind of day ever stops it. Empty and off for every chore that exists, so nothing changes until someone
-- sets one.
ALTER TABLE chore_settings ADD COLUMN only_kinds TEXT NOT NULL DEFAULT '[]';
ALTER TABLE chore_settings ADD COLUMN except_kinds TEXT NOT NULL DEFAULT '[]';
ALTER TABLE chore_settings ADD COLUMN essential INTEGER NOT NULL DEFAULT 0;

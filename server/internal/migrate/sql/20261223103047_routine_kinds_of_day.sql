-- A routine can be limited to some kinds of day (only on School days) or kept off others (not on Sick days).
-- Both lists hold day profile ids and are empty for every routine that exists, so nothing changes until
-- someone sets one.
ALTER TABLE routines ADD COLUMN only_kinds TEXT NOT NULL DEFAULT '[]';
ALTER TABLE routines ADD COLUMN except_kinds TEXT NOT NULL DEFAULT '[]';

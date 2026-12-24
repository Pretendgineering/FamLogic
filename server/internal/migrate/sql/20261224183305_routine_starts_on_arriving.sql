-- A routine can start when its person arrives at a saved place (spec 06H: a routine that starts on arrival). The new
-- column holds that place's id, empty meaning no such rule. Safe for existing data: one column with an empty default.
ALTER TABLE routines ADD COLUMN starts_on_arriving TEXT NOT NULL DEFAULT '';

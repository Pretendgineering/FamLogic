-- Open chores (S14, spec 06W marketplace): a claim is a compare-and-set on the
-- occurrence's assignee, an optional bonus that grows until the chore is
-- claimed and is then locked, and an optional fall-back to the rotation when
-- nobody claims it in time. The bonus is only recorded here; paying it out
-- goes through the rewards ledger and an adult's approval.

ALTER TABLE chore_settings ADD COLUMN bonus_base INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chore_settings ADD COLUMN bonus_step INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chore_settings ADD COLUMN bonus_every_min INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chore_settings ADD COLUMN bonus_max INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chore_settings ADD COLUMN fallback_after_min INTEGER NOT NULL DEFAULT 0;

ALTER TABLE chore_occurrences ADD COLUMN assigned_via TEXT NOT NULL DEFAULT '' CHECK (assigned_via IN ('', 'claim', 'fallback'));
ALTER TABLE chore_occurrences ADD COLUMN bonus_locked INTEGER;
ALTER TABLE chore_occurrences ADD COLUMN fell_back INTEGER NOT NULL DEFAULT 0;

ALTER TABLE chore_completions ADD COLUMN bonus_stars INTEGER NOT NULL DEFAULT 0;

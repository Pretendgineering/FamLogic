-- A proposed time can ask to change the time of day of every date of a repeating event (S17, spec 06Q),
-- not just the one date it names. Additive: existing proposals stay one date each.
ALTER TABLE calendar_proposals ADD COLUMN all_dates INTEGER NOT NULL DEFAULT 0 CHECK (all_dates IN (0, 1));

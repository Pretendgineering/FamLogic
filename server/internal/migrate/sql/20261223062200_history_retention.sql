-- Location history retention (S19, spec 06G): how many days detailed points are kept, chosen by
-- the person. 30 is the default; 0 keeps them until deleted, an explicit choice.

ALTER TABLE location_sharing ADD COLUMN history_days INTEGER NOT NULL DEFAULT 30 CHECK (history_days BETWEEN 0 AND 365);

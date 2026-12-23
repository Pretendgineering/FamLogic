-- A place may carry the time zone it is in, and a person may mark one of their own places as
-- their home (several are allowed, for shared custody). Quiet hours use these to pick a zone.
-- Both are optional: existing places keep an empty zone and are not a home.
ALTER TABLE places ADD COLUMN time_zone TEXT NOT NULL DEFAULT '';
ALTER TABLE places ADD COLUMN home INTEGER NOT NULL DEFAULT 0;

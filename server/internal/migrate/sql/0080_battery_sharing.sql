-- Battery sharing (S19, spec 06F, IDEA-043): the battery percentage and charging state of a phone
-- are their own choice, off for everyone until the person turns it on. It follows the person's
-- location audience and never reaches anyone who cannot see their location.

ALTER TABLE location_sharing ADD COLUMN battery INTEGER NOT NULL DEFAULT 0 CHECK (battery IN (0, 1));

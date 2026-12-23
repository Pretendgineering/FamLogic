-- Where a dated override came from: empty for one made by hand, "school" for one made by importing a
-- school calendar, so importing again replaces the earlier import and leaves the others alone.
ALTER TABLE day_profile_overrides ADD COLUMN source TEXT NOT NULL DEFAULT '';

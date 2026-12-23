-- A weekly rule can repeat every few weeks (every other week for a shared-care schedule), counted from the
-- week of its first day. 1 is every week, as every existing rule has been.
ALTER TABLE day_profile_rules ADD COLUMN every_weeks INTEGER NOT NULL DEFAULT 1;

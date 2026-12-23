-- A short packing note on a kind of day marked a change of home ("Swim kit, school bag, charger"). Empty for
-- every kind that exists. It is shown only to people who can read the person's days.
ALTER TABLE day_profiles ADD COLUMN packing TEXT NOT NULL DEFAULT '';

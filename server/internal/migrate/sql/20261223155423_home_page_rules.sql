-- Time-of-day Home pages (IDEA-022): optional rules, kept with a layout, that say which of the person's
-- own pages opens first by weekday, time of day or Day Profile kind. Additive: one new column on each of
-- the two layout tables, empty by default, so every existing layout is unchanged and no rule runs.
ALTER TABLE home_layouts ADD COLUMN page_rules TEXT NOT NULL DEFAULT '{}';
ALTER TABLE home_layout_history ADD COLUMN page_rules TEXT NOT NULL DEFAULT '{}';

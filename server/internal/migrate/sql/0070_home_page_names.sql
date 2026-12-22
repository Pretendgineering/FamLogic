-- Names for Home pages (spec 06D, named pages). A JSON list of names by page
-- number; an empty string or a missing entry means the page is unnamed.
ALTER TABLE home_layouts ADD COLUMN page_names TEXT NOT NULL DEFAULT '[]';
ALTER TABLE home_layout_history ADD COLUMN page_names TEXT NOT NULL DEFAULT '[]';

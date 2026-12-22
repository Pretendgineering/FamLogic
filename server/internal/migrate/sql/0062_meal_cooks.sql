-- Which chore's rotation picks the cooks for a group's meal plan (S22, IDEA-129).
-- One rotation, edited in one place: the chore. No row means cooks are set by hand.
CREATE TABLE meal_cook_links (
  group_id TEXT PRIMARY KEY REFERENCES groups (id),
  chore_id TEXT NOT NULL,
  updated_at TEXT NOT NULL
) STRICT;

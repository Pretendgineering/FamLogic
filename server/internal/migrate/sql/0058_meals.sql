-- Meal plan (S22, spec 06AB). Entries pin the recipe revision they were planned
-- with; the shopping preview is worked out from entries, never stored.

CREATE TABLE meal_settings (
    group_id TEXT PRIMARY KEY REFERENCES groups (id),
    slots    TEXT NOT NULL   -- JSON array of slot names in order
) STRICT;

CREATE TABLE meal_entries (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    day         TEXT NOT NULL,        -- local date, YYYY-MM-DD
    slot        TEXT NOT NULL,
    title       TEXT NOT NULL,        -- a simple description, or the recipe title
    recipe_id   TEXT NOT NULL DEFAULT '',
    recipe_rev  INTEGER NOT NULL DEFAULT 0,
    servings    INTEGER NOT NULL,
    leftover_of TEXT NOT NULL DEFAULT '',
    cook_id     TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    removed_at  TEXT
) STRICT;
CREATE INDEX meal_entries_by_day ON meal_entries (group_id, day);

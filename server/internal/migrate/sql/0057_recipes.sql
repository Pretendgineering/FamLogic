-- Recipes (S22, spec 06AC). A recipe has numbered revisions so a planned meal
-- can pin the revision it was planned with.

CREATE TABLE recipes (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    owner_id   TEXT NOT NULL REFERENCES memberships (id),
    audience   TEXT NOT NULL CHECK (audience IN ('private', 'group')),
    created_at TEXT NOT NULL,
    retired_at TEXT
) STRICT;
CREATE INDEX recipes_by_group ON recipes (group_id, retired_at);

CREATE TABLE recipe_revisions (
    recipe_id  TEXT NOT NULL REFERENCES recipes (id) ON DELETE CASCADE,
    rev        INTEGER NOT NULL,
    title      TEXT NOT NULL,
    servings   INTEGER NOT NULL,
    body       TEXT NOT NULL,   -- JSON: ingredients, steps, source, notes
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (recipe_id, rev)
) STRICT;

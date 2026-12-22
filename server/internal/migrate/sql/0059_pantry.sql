-- Pantry stock (S22, spec 06AD). Stock is the sum of dated adjustments; a
-- pantry adjustment is its own event and never follows from checking a list item.

CREATE TABLE pantry_items (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    name       TEXT NOT NULL,
    unit       TEXT NOT NULL DEFAULT '',
    location   TEXT NOT NULL DEFAULT '',   -- Fridge, Freezer, Cupboard and so on
    category   TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    retired_at TEXT
) STRICT;
CREATE INDEX pantry_items_by_group ON pantry_items (group_id, retired_at);

CREATE TABLE pantry_adjustments (
    id         TEXT PRIMARY KEY,
    item_id    TEXT NOT NULL REFERENCES pantry_items (id),
    delta      REAL NOT NULL,
    reason     TEXT NOT NULL CHECK (reason IN ('purchase', 'used', 'discarded', 'donated', 'frozen', 'correction')),
    note       TEXT NOT NULL DEFAULT '',
    by_member  TEXT NOT NULL,
    at         TEXT NOT NULL
) STRICT;
CREATE INDEX pantry_adjustments_by_item ON pantry_adjustments (item_id, at);

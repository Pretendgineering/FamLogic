-- Pantry use-by tracking (S22): a lot is one batch of an item with its own dates. Stock itself stays the sum of
-- adjustments; a lot only carries dates, and closing one is a deliberate action that adjusts stock with its reason.
-- A date passing never removes stock.
CREATE TABLE pantry_lots (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    item_id     TEXT NOT NULL REFERENCES pantry_items (id),
    quantity    REAL NOT NULL CHECK (quantity > 0),
    use_by      TEXT NOT NULL DEFAULT '',
    best_before TEXT NOT NULL DEFAULT '',
    bought_on   TEXT NOT NULL DEFAULT '',
    opened_on   TEXT NOT NULL DEFAULT '',
    note        TEXT NOT NULL DEFAULT '',
    by_member   TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    closed_at   TEXT,
    closed_by   TEXT,
    closed_how  TEXT CHECK (closed_how IS NULL OR closed_how IN ('used', 'discarded', 'donated', 'frozen'))
) STRICT;
CREATE INDEX pantry_lots_open ON pantry_lots (group_id, closed_at);
CREATE INDEX pantry_lots_by_item ON pantry_lots (item_id);

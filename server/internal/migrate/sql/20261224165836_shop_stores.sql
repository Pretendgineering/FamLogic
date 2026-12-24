-- Store aisle order (S22, spec 06AD): a group keeps an ordered list of aisles for each store and
-- remembers which aisle an item name belongs to. A shopping checklist can name a store; its items are
-- then shown grouped in that store's aisle order, unknown items last. It changes only how a list is
-- shown: items and their own order are untouched. Proposed.
CREATE TABLE IF NOT EXISTS shop_stores (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL,
    name       TEXT NOT NULL,
    aisles     TEXT NOT NULL DEFAULT '[]',
    created_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS shop_stores_name ON shop_stores (group_id, lower(name));
CREATE TABLE IF NOT EXISTS shop_store_items (
    store_id TEXT NOT NULL REFERENCES shop_stores (id) ON DELETE CASCADE,
    item_key TEXT NOT NULL,
    item     TEXT NOT NULL,
    aisle    TEXT NOT NULL,
    PRIMARY KEY (store_id, item_key)
);
CREATE TABLE IF NOT EXISTS checklist_stores (
    task_id  TEXT PRIMARY KEY,
    group_id TEXT NOT NULL,
    store_id TEXT NOT NULL REFERENCES shop_stores (id) ON DELETE CASCADE
);

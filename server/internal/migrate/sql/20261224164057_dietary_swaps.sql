-- Food swaps (S22, dietary): a list each group keeps of "instead of X, use Y". It starts empty;
-- FamLogic ships no list of its own. A swap is a suggestion shown next to a flagged ingredient. It
-- never clears a conflict, never marks a meal safe, and changes nothing until someone records it
-- on one meal.
CREATE TABLE IF NOT EXISTS dietary_swaps (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL,
    instead_of TEXT NOT NULL,
    use_this   TEXT NOT NULL,
    note       TEXT NOT NULL DEFAULT '',
    by_member  TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS dietary_swaps_group ON dietary_swaps (group_id, instead_of);

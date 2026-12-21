-- Setting values (spec section 6). A row exists only when someone chose a
-- value, so "not set" is the absence of a row and false, 0 and "" are values.
-- owner_id is the membership id for membership settings and the group id for
-- group settings.
CREATE TABLE setting_values (
    key        TEXT NOT NULL,
    owner_id   TEXT NOT NULL,
    value      TEXT NOT NULL,
    changed_by TEXT NOT NULL,
    changed_at TEXT NOT NULL,
    PRIMARY KEY (key, owner_id)
) STRICT, WITHOUT ROWID;

-- A Group Admin may lock a lockable membership setting for the whole group;
-- the locked value then wins over each member's own choice.
CREATE TABLE setting_locks (
    group_id   TEXT NOT NULL,
    key        TEXT NOT NULL,
    value      TEXT NOT NULL,
    changed_by TEXT NOT NULL,
    changed_at TEXT NOT NULL,
    PRIMARY KEY (group_id, key)
) STRICT, WITHOUT ROWID;

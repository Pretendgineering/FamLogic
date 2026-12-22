-- Habits and deductions (S14, spec 06Z). Both are opt-in: a group has no habits
-- until an adult turns them on, and deductions are a second switch, off by
-- default. A habit entry is an ordinary ledger entry that also names its habit,
-- so a manual deduction is told apart from anything else, and the same
-- visibility rules as the ledger apply: the member and authorised reviewers only.

CREATE TABLE habit_settings (
    group_id   TEXT PRIMARY KEY REFERENCES groups (id),
    enabled    INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0, 1)),
    deductions INTEGER NOT NULL DEFAULT 0 CHECK (deductions IN (0, 1)),
    updated_by TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;

CREATE TABLE habits (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    title       TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('build', 'deduct')),
    points      INTEGER NOT NULL CHECK (points BETWEEN 1 AND 1000),
    explanation TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    retired_at  TEXT
) STRICT;

CREATE INDEX habits_by_group ON habits (group_id, created_at);

ALTER TABLE star_ledger ADD COLUMN habit_id TEXT REFERENCES habits (id);

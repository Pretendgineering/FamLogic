-- Saved Home layouts (spec 06D, 06E). One current layout per membership, surface
-- and viewing mode, plus a history row for every save so a change can be traced.
-- A layout saved with no items is an intentionally blank Home and is kept.
CREATE TABLE home_layouts (
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    surface       TEXT NOT NULL CHECK (surface IN ('phone', 'tablet', 'desktop')),
    mode          TEXT NOT NULL CHECK (mode IN ('standard', 'easy')),
    version       INTEGER NOT NULL,
    columns       INTEGER NOT NULL,
    page_rows     INTEGER NOT NULL,
    items         TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    PRIMARY KEY (membership_id, surface, mode)
) STRICT;

CREATE TABLE home_layout_history (
    membership_id TEXT NOT NULL,
    surface       TEXT NOT NULL,
    mode          TEXT NOT NULL,
    version       INTEGER NOT NULL,
    columns       INTEGER NOT NULL,
    page_rows     INTEGER NOT NULL,
    items         TEXT NOT NULL,
    saved_at      TEXT NOT NULL,
    saved_by      TEXT NOT NULL,
    PRIMARY KEY (membership_id, surface, mode, version)
) STRICT;

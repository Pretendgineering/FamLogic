-- A Group Admin can manage a member's Home: while a layout is locked the member
-- cannot change it (spec 06D, managed Home). One lock per membership, surface and mode.
CREATE TABLE home_locks (
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    surface       TEXT NOT NULL CHECK (surface IN ('phone', 'tablet', 'desktop')),
    mode          TEXT NOT NULL CHECK (mode IN ('standard', 'easy')),
    locked_by     TEXT NOT NULL,
    locked_at     TEXT NOT NULL,
    PRIMARY KEY (membership_id, surface, mode)
) STRICT;

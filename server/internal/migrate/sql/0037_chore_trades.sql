-- Chore trades (S14, spec 06AA). One person offers one occurrence they hold to
-- another; both must agree, and a managed child's trade also needs a guardian.
-- Until it is effective the original assignment stands.

CREATE TABLE chore_trades (
    id            TEXT PRIMARY KEY,
    group_id      TEXT NOT NULL REFERENCES groups (id),
    occurrence_id TEXT NOT NULL REFERENCES chore_occurrences (id),
    offerer       TEXT NOT NULL REFERENCES memberships (id),
    recipient     TEXT NOT NULL REFERENCES memberships (id),
    amount        INTEGER NOT NULL DEFAULT 0 CHECK (amount BETWEEN 0 AND 1000),  -- stars the offerer pays on a verified completion
    status        TEXT NOT NULL CHECK (status IN ('offered', 'accepted', 'effective', 'declined', 'withdrawn', 'expired', 'rejected', 'void', 'reversed')),
    needs_guardian INTEGER NOT NULL DEFAULT 0 CHECK (needs_guardian IN (0, 1)),
    change_id     TEXT NOT NULL,
    note          TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    expires_at    TEXT NOT NULL,
    decided_by    TEXT NOT NULL DEFAULT '',
    decided_at    TEXT NOT NULL DEFAULT '',
    UNIQUE (offerer, change_id),
    CHECK (offerer <> recipient)
) STRICT;

-- At most one offer for an occurrence is live at a time.
CREATE UNIQUE INDEX chore_trades_live ON chore_trades (occurrence_id) WHERE status IN ('offered', 'accepted');
CREATE INDEX chore_trades_by_group ON chore_trades (group_id, created_at);

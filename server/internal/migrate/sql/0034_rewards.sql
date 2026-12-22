-- Rewards and stars (S14, spec 06Y). The ledger is append-only and every entry
-- is linked to who did it, who it is for, and the event that caused it. Mistakes
-- are corrected by a linked reversal, never by editing history. An event key is
-- unique, so a retry, a replay or a second device can never pay one event twice.

CREATE TABLE star_accounts (
    member_id  TEXT PRIMARY KEY REFERENCES memberships (id),
    group_id   TEXT NOT NULL REFERENCES groups (id),
    balance    INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE star_ledger (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    member_id   TEXT NOT NULL REFERENCES memberships (id),  -- who the stars are for
    amount      INTEGER NOT NULL CHECK (amount <> 0),
    kind        TEXT NOT NULL CHECK (kind IN ('earn', 'bonus', 'redeem', 'adjust', 'reversal')),
    reason      TEXT NOT NULL DEFAULT '',
    actor_id    TEXT NOT NULL,                              -- membership id, or 'system'
    event_key   TEXT,                                       -- one entry per event
    reverses_id TEXT REFERENCES star_ledger (id),
    created_at  TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX star_ledger_event ON star_ledger (group_id, event_key) WHERE event_key IS NOT NULL;
CREATE UNIQUE INDEX star_ledger_reversal ON star_ledger (reverses_id) WHERE reverses_id IS NOT NULL;
CREATE INDEX star_ledger_by_member ON star_ledger (member_id, created_at);

-- History is never edited or removed.
CREATE TRIGGER star_ledger_no_update BEFORE UPDATE ON star_ledger BEGIN SELECT RAISE(ABORT, 'the star ledger is append-only'); END;
CREATE TRIGGER star_ledger_no_delete BEFORE DELETE ON star_ledger BEGIN SELECT RAISE(ABORT, 'the star ledger is append-only'); END;

CREATE TABLE reward_catalog (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    title       TEXT NOT NULL,
    cost        INTEGER NOT NULL CHECK (cost > 0),
    approval    TEXT NOT NULL DEFAULT 'required' CHECK (approval IN ('required', 'none')),
    retired_at  TEXT,
    created_by  TEXT NOT NULL REFERENCES memberships (id),
    created_at  TEXT NOT NULL
) STRICT;

CREATE TABLE reward_requests (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    member_id   TEXT NOT NULL REFERENCES memberships (id),
    item_id     TEXT NOT NULL REFERENCES reward_catalog (id),
    title       TEXT NOT NULL,                              -- the title and cost when it was asked for
    cost        INTEGER NOT NULL,
    status      TEXT NOT NULL CHECK (status IN ('pending', 'approved', 'declined', 'cancelled')),
    change_id   TEXT NOT NULL,
    decided_by  TEXT,
    decided_at  TEXT,
    note        TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    UNIQUE (member_id, change_id)
) STRICT;

CREATE INDEX reward_requests_open ON reward_requests (group_id, status);

-- Chores pay stars (06W). A chore can wait for an adult to verify it first.
ALTER TABLE chore_settings ADD COLUMN stars INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chore_settings ADD COLUMN requires_approval INTEGER NOT NULL DEFAULT 0;

-- Where each completion's pay stands: none, pending (an adult has not decided),
-- paid or declined. The bonus is tracked on its own because it always needs an adult.
ALTER TABLE chore_completions ADD COLUMN stars INTEGER NOT NULL DEFAULT 0;
ALTER TABLE chore_completions ADD COLUMN stars_state TEXT NOT NULL DEFAULT 'none' CHECK (stars_state IN ('none', 'pending', 'paid', 'declined'));
ALTER TABLE chore_completions ADD COLUMN bonus_state TEXT NOT NULL DEFAULT 'none' CHECK (bonus_state IN ('none', 'pending', 'paid', 'declined'));

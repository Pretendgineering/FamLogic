-- Proposed alternative times for an event (S17, spec 06Q). Someone who may edit an event proposes another
-- date and time for one of its dates; invitees answer yes or no, and whether the new time clashes with
-- something on their own calendar is kept as a bare yes or no, never the title. The organiser applies one.
CREATE TABLE calendar_proposals (
    id          TEXT PRIMARY KEY,
    event_id    TEXT NOT NULL,
    occurrence  TEXT NOT NULL,
    start_local TEXT NOT NULL,
    end_local   TEXT NOT NULL,
    proposed_by TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    status      TEXT NOT NULL CHECK (status IN ('open', 'applied', 'withdrawn'))
) STRICT;
CREATE INDEX calendar_proposals_event ON calendar_proposals (event_id, status);

CREATE TABLE calendar_proposal_votes (
    proposal_id TEXT NOT NULL,
    member_id   TEXT NOT NULL,
    vote        TEXT NOT NULL CHECK (vote IN ('yes', 'no')),
    clash       INTEGER NOT NULL CHECK (clash IN (0, 1)),
    voted_at    TEXT NOT NULL,
    PRIMARY KEY (proposal_id, member_id)
) STRICT;

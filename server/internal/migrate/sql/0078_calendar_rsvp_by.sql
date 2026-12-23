-- Optional RSVP deadlines (S17, spec 06Q). One instant per event; an invitee still waiting to answer
-- is nudged once when it is within a day. The mark makes repeats and restarts harmless.
CREATE TABLE calendar_rsvp_by (
    event_id TEXT PRIMARY KEY,
    due_at   TEXT NOT NULL,
    set_by   TEXT NOT NULL,
    set_at   TEXT NOT NULL
) STRICT;

CREATE TABLE calendar_rsvp_nudges (
    event_id  TEXT NOT NULL,
    member_id TEXT NOT NULL,
    sent_at   TEXT NOT NULL,
    PRIMARY KEY (event_id, member_id)
) STRICT, WITHOUT ROWID;

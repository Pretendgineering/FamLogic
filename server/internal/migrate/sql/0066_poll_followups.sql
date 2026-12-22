-- Shared polls, follow-ups (XC-POLLS). One row marks that the closing notice for a poll
-- went out, so a sweep never sends it twice; the other records that a closed poll's
-- result was sent to a destination (a meal slot, a calendar), once per destination.

CREATE TABLE poll_closed_notices (
    poll_id     TEXT PRIMARY KEY REFERENCES records (id),
    notified_at TEXT NOT NULL
) STRICT;

CREATE TABLE poll_sent (
    poll_id     TEXT NOT NULL REFERENCES records (id),
    destination TEXT NOT NULL,
    option_id   TEXT NOT NULL,
    ref         TEXT NOT NULL,   -- what was made there (a meal entry id, an event id)
    sent_by     TEXT NOT NULL,   -- membership id
    sent_at     TEXT NOT NULL,
    PRIMARY KEY (poll_id, destination)
) STRICT;

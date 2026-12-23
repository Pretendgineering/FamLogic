-- Safety SOS (S20, spec 06I). Follows 20261223070516_safety_nudges_rides. Adds two tables; nothing existing
-- changes. An SOS tells the person's chosen contacts at once, urgently. It never contacts emergency
-- services, carries no position yet (what it may share from inside a hidden privacy zone is an open
-- owner question), and has a practice form that is recorded and sent to nobody. Delivery and
-- acknowledgement are separate columns: a recipient row says whether a notice was handed to the outbox
-- and, separately, whether and how that person answered.

CREATE TABLE safety_sos (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    subject     TEXT NOT NULL REFERENCES memberships (id),
    note        TEXT NOT NULL DEFAULT '',
    practice    INTEGER NOT NULL DEFAULT 0 CHECK (practice IN (0, 1)),
    state       TEXT NOT NULL CHECK (state IN ('active', 'resolved')),
    created_at  TEXT NOT NULL,
    last_sent_at TEXT NOT NULL,
    resolved_at TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX safety_sos_by_subject ON safety_sos (subject, state);

CREATE TABLE safety_sos_recipients (
    sos_id          TEXT NOT NULL REFERENCES safety_sos (id),
    membership_id   TEXT NOT NULL REFERENCES memberships (id),
    state           TEXT NOT NULL CHECK (state IN ('sent', 'simulated', 'failed')),
    sent_at         TEXT NOT NULL,
    response        TEXT NOT NULL DEFAULT '' CHECK (response IN ('', 'seen', 'on_my_way')),
    eta_min         INTEGER NOT NULL DEFAULT 0,
    answered_at     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (sos_id, membership_id)
) STRICT;
CREATE INDEX safety_sos_recipients_by_member ON safety_sos_recipients (membership_id);

-- Safety: check-ins and arrival windows (S20, spec 06I). Everything here has a practice form that
-- sends nothing: practice alerts are recorded as simulated and never reach the outbox.
-- Delivery and acknowledgement are kept apart: a recipient row says whether a notice was handed to the
-- outbox (sent), could not be (failed) or was only rehearsed (simulated) and, separately, when that
-- person explicitly acknowledged it. Nothing says "delivered".

-- Who a person chose to tell. 'primary' contacts hear first; 'escalation' contacts hear when nobody
-- acknowledged in time.
CREATE TABLE safety_contacts (
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    contact_id    TEXT NOT NULL REFERENCES memberships (id),
    role          TEXT NOT NULL CHECK (role IN ('primary', 'escalation')),
    PRIMARY KEY (membership_id, contact_id)
) STRICT;

-- "I'm safe" and "I've arrived".
CREATE TABLE safety_checkins (
    id            TEXT PRIMARY KEY,
    group_id      TEXT NOT NULL REFERENCES groups (id),
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    kind          TEXT NOT NULL CHECK (kind IN ('safe', 'arrived')),
    note          TEXT NOT NULL DEFAULT '',
    practice      INTEGER NOT NULL DEFAULT 0 CHECK (practice IN (0, 1)),
    at            TEXT NOT NULL
) STRICT;
CREATE INDEX safety_checkins_by_person ON safety_checkins (membership_id, at);

-- An expected arrival: on these days, between start and end (minutes after midnight in the zone),
-- the subject should check in. The subject is nudged at the start; the contacts are told when the
-- end plus the grace period passes with no check-in.
CREATE TABLE safety_plans (
    id            TEXT PRIMARY KEY,
    group_id      TEXT NOT NULL REFERENCES groups (id),
    subject       TEXT NOT NULL REFERENCES memberships (id),
    set_by        TEXT NOT NULL REFERENCES memberships (id),
    label         TEXT NOT NULL,
    days          TEXT NOT NULL,
    start_min     INTEGER NOT NULL CHECK (start_min BETWEEN 0 AND 1439),
    end_min       INTEGER NOT NULL CHECK (end_min BETWEEN 1 AND 1440),
    zone          TEXT NOT NULL,
    grace_min     INTEGER NOT NULL CHECK (grace_min BETWEEN 0 AND 240),
    escalate_min  INTEGER NOT NULL CHECK (escalate_min BETWEEN 0 AND 720),
    practice      INTEGER NOT NULL DEFAULT 0 CHECK (practice IN (0, 1)),
    created_at    TEXT NOT NULL,
    removed_at    TEXT
) STRICT;
CREATE INDEX safety_plans_by_subject ON safety_plans (group_id, subject);

-- One row per plan per day, kept by the sweep.
CREATE TABLE safety_plan_days (
    plan_id     TEXT NOT NULL REFERENCES safety_plans (id),
    day         TEXT NOT NULL,
    state       TEXT NOT NULL CHECK (state IN ('waiting', 'nudged', 'arrived', 'missed', 'escalated')),
    alert_id    TEXT NOT NULL DEFAULT '',
    nudged_at   TEXT NOT NULL DEFAULT '',
    resolved_at TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (plan_id, day)
) STRICT;

-- A safety alert about one person, and who it went to. Practice alerts carry practice = 1 and their
-- recipient rows are 'simulated': nothing was handed to the outbox.
CREATE TABLE safety_alerts (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    subject    TEXT NOT NULL REFERENCES memberships (id),
    kind       TEXT NOT NULL CHECK (kind IN ('checkin', 'missed_arrival')),
    ref        TEXT NOT NULL DEFAULT '',
    practice   INTEGER NOT NULL DEFAULT 0 CHECK (practice IN (0, 1)),
    created_at TEXT NOT NULL
) STRICT;
CREATE INDEX safety_alerts_by_subject ON safety_alerts (subject, created_at);

CREATE TABLE safety_alert_recipients (
    alert_id        TEXT NOT NULL REFERENCES safety_alerts (id),
    membership_id   TEXT NOT NULL REFERENCES memberships (id),
    role            TEXT NOT NULL CHECK (role IN ('primary', 'escalation')),
    state           TEXT NOT NULL CHECK (state IN ('sent', 'simulated', 'failed')),
    sent_at         TEXT NOT NULL,
    acknowledged_at TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (alert_id, membership_id)
) STRICT;
CREATE INDEX safety_alert_recipients_by_member ON safety_alert_recipients (membership_id);

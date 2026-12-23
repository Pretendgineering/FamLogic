-- Journeys and ETA sharing (S19, spec 06I). A journey is "I'm leaving now": a destination, the
-- people told, and an ETA. Departure notice and ETA are separate grants per recipient, and an ETA
-- recipient never receives a position. A journey ends on arrival, cancellation or timeout.

CREATE TABLE journeys (
    id              TEXT PRIMARY KEY,
    group_id        TEXT NOT NULL REFERENCES groups (id),
    owner           TEXT NOT NULL REFERENCES memberships (id),
    destination     TEXT NOT NULL,
    place_id        TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL CHECK (status IN ('active', 'arrived', 'cancelled', 'expired')),
    started_at      TEXT NOT NULL,
    expires_at      TEXT NOT NULL,
    eta_at          TEXT NOT NULL DEFAULT '',
    eta_updated_at  TEXT NOT NULL DEFAULT '',
    eta_told_at     TEXT NOT NULL DEFAULT '',
    ended_at        TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX journeys_by_group ON journeys (group_id, status);

CREATE TABLE journey_recipients (
    journey_id TEXT NOT NULL REFERENCES journeys (id),
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    departure  INTEGER NOT NULL CHECK (departure IN (0, 1)),
    eta        INTEGER NOT NULL CHECK (eta IN (0, 1)),
    PRIMARY KEY (journey_id, membership_id)
) STRICT;
CREATE INDEX journey_recipients_by_member ON journey_recipients (membership_id);

CREATE TABLE saved_journeys (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    owner       TEXT NOT NULL REFERENCES memberships (id),
    name        TEXT NOT NULL,
    destination TEXT NOT NULL,
    place_id    TEXT NOT NULL DEFAULT '',
    recipients  TEXT NOT NULL,
    minutes     INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT NOT NULL,
    removed_at  TEXT
) STRICT;
CREATE INDEX saved_journeys_by_owner ON saved_journeys (owner, removed_at);

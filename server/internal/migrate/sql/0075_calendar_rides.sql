-- Who is driving (S17, spec 06Q, IDEA-081). One row per drop-off or pickup of an event: the driver
-- who has said yes, or the person asked and not yet answered. An empty occurrence is every date.
-- The log keeps each offer, request, answer and handover.
CREATE TABLE calendar_rides (
    event_id   TEXT NOT NULL,
    occurrence TEXT NOT NULL DEFAULT '',
    leg        TEXT NOT NULL CHECK (leg IN ('dropoff', 'pickup')),
    driver     TEXT NOT NULL DEFAULT '' ,
    asked      TEXT NOT NULL DEFAULT '',
    asked_by   TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL,
    PRIMARY KEY (event_id, occurrence, leg)
) STRICT, WITHOUT ROWID;
CREATE INDEX calendar_rides_asked ON calendar_rides (asked) WHERE asked <> '';

CREATE TABLE calendar_ride_log (
    id          TEXT PRIMARY KEY,
    event_id    TEXT NOT NULL,
    occurrence  TEXT NOT NULL DEFAULT '',
    leg         TEXT NOT NULL,
    at          TEXT NOT NULL,
    actor       TEXT NOT NULL,
    kind        TEXT NOT NULL CHECK (kind IN ('offer', 'ask', 'accept', 'decline', 'swap', 'step_down')),
    from_member TEXT NOT NULL DEFAULT '',
    to_member   TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX calendar_ride_log_by_event ON calendar_ride_log (event_id, at);

-- Arrival and departure history (S19, spec 06G). One row per visit to a saved place, kept only while
-- the person has history on and only when no private zone restricts the reading. Kept 90 days.
CREATE TABLE place_visits (
    id            TEXT PRIMARY KEY,
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    group_id      TEXT NOT NULL REFERENCES groups (id),
    place_id      TEXT NOT NULL REFERENCES places (id),
    arrived_at    TEXT NOT NULL,
    left_at       TEXT
) STRICT;
CREATE INDEX place_visits_by_person ON place_visits (membership_id, arrived_at);

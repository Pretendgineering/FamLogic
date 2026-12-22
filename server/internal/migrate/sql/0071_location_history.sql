-- Location history (S19, spec 06G). History is off until its owner turns it on, kept sealed, and
-- read only through a separate grant: seeing where someone is now never lets anyone replay where they
-- were. Detailed points are kept 30 days.

CREATE TABLE location_history (
    id            TEXT PRIMARY KEY,
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    group_id      TEXT NOT NULL REFERENCES groups (id),
    sealed        BLOB NOT NULL,
    at            TEXT NOT NULL
) STRICT;
CREATE INDEX location_history_by_person ON location_history (membership_id, at);

CREATE TABLE location_history_viewers (
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    viewer_id     TEXT NOT NULL REFERENCES memberships (id),
    PRIMARY KEY (membership_id, viewer_id)
) STRICT;

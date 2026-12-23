-- Safety nudges and ride requests (S20, spec 06I). Follows 20261223062300_safety_checkins (the safety
-- area exists there). Adds two tables; nothing existing changes.

-- One-tap nudges between members: a heart, a thumbs up, "here I am", "call me", "where are you?".
-- A nudge says nothing about position. "Where are you?" is a grown-up nudge and only goes between
-- adults, checked on the server.
CREATE TABLE safety_nudges (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    sender     TEXT NOT NULL REFERENCES memberships (id),
    recipient  TEXT NOT NULL REFERENCES memberships (id),
    kind       TEXT NOT NULL CHECK (kind IN ('heart', 'thumbs_up', 'here_i_am', 'call_me', 'where_are_you')),
    created_at TEXT NOT NULL,
    seen_at    TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX safety_nudges_by_recipient ON safety_nudges (recipient, created_at);

-- "Pick me up": a request to chosen people. Each answers "on my way" with their own estimate in minutes,
-- or "cannot". No position is shared. It ends when marked done, cancelled, or after 90 minutes.
CREATE TABLE safety_rides (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    asker      TEXT NOT NULL REFERENCES memberships (id),
    note       TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL CHECK (status IN ('open', 'done', 'cancelled', 'expired')),
    created_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    ended_at   TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX safety_rides_by_asker ON safety_rides (asker, status);

CREATE TABLE safety_ride_answers (
    ride_id     TEXT NOT NULL REFERENCES safety_rides (id),
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    answer      TEXT NOT NULL DEFAULT '' CHECK (answer IN ('', 'on_my_way', 'cannot')),
    eta_min     INTEGER NOT NULL DEFAULT 0,
    answered_at TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (ride_id, membership_id)
) STRICT;
CREATE INDEX safety_ride_answers_by_member ON safety_ride_answers (membership_id);

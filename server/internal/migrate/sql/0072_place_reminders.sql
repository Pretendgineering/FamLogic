-- Place reminders (S19, spec 06H): a personal reminder that fires when I arrive at or leave a
-- saved place. Presence is kept per person and place so a reading on the edge does not flicker.

CREATE TABLE place_reminders (
    id            TEXT PRIMARY KEY,
    group_id      TEXT NOT NULL REFERENCES groups (id),
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    place_id      TEXT NOT NULL REFERENCES places (id),
    direction     TEXT NOT NULL CHECK (direction IN ('arrive', 'leave')),
    text          TEXT NOT NULL,
    once          INTEGER NOT NULL DEFAULT 0,
    cooldown_min  INTEGER NOT NULL DEFAULT 30,
    last_fired    TEXT NOT NULL DEFAULT '',
    done_at       TEXT,
    created_at    TEXT NOT NULL,
    removed_at    TEXT
) STRICT;
CREATE INDEX place_reminders_by_member ON place_reminders (membership_id, removed_at);

CREATE TABLE place_presence (
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    place_id      TEXT NOT NULL REFERENCES places (id),
    inside        INTEGER NOT NULL,
    pending       INTEGER NOT NULL DEFAULT 0,
    since         TEXT NOT NULL,
    PRIMARY KEY (membership_id, place_id)
) STRICT;

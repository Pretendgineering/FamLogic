-- Camera alerts (S33, spec 06AW): a group's admin may connect the Frigate camera system the home already
-- runs. The server asks Frigate's own events API for new events every few seconds and tells people who hold
-- a viewing grant for that camera. Additive: four new tables, nothing existing changes. Frigate's address
-- is checked against the same server-admin allow-list as cameras; its optional login is kept sealed.

CREATE TABLE camera_frigate (
    group_id      TEXT PRIMARY KEY REFERENCES groups (id),
    address       TEXT NOT NULL,
    host          TEXT NOT NULL,
    sealed_login  BLOB,
    cursor        REAL NOT NULL,       -- start time (epoch seconds) of the newest event handled
    created_by    TEXT NOT NULL,
    created_at    TEXT NOT NULL,
    last_ok_at    TEXT,
    last_fail_at  TEXT,
    fail_count    INTEGER NOT NULL DEFAULT 0
) STRICT;

-- Which of Frigate's cameras is which FamLogic camera.
CREATE TABLE camera_frigate_map (
    camera_id    TEXT PRIMARY KEY REFERENCES cameras (id) ON DELETE CASCADE,
    group_id     TEXT NOT NULL REFERENCES groups (id),
    frigate_name TEXT NOT NULL,
    UNIQUE (group_id, frigate_name)
) STRICT;

-- Each person's choice: alerts on or off, and which kinds of object alert them (a comma list).
CREATE TABLE camera_alert_prefs (
    membership_id TEXT PRIMARY KEY REFERENCES memberships (id),
    enabled       INTEGER NOT NULL DEFAULT 1,
    labels        TEXT NOT NULL DEFAULT 'person',
    updated_at    TEXT NOT NULL
) STRICT;

-- When a camera last alerted for a kind of object, so repeated events become one alert, and a restart
-- never repeats one.
CREATE TABLE camera_alert_seen (
    camera_id     TEXT NOT NULL REFERENCES cameras (id) ON DELETE CASCADE,
    label         TEXT NOT NULL,
    last_alert_at TEXT NOT NULL,
    PRIMARY KEY (camera_id, label)
) STRICT;

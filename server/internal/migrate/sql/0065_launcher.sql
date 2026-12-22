-- FamLogic Launcher guardian rules (S25, spec 06AZ). A launcher device is one
-- phone, tablet or head unit running the Launcher. A managed device belongs to a
-- person and carries a policy a guardian set; the rules read the person's real
-- Timeline, Wake Up Clock and responsibilities and never copy their times.

CREATE TABLE launcher_devices (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    name        TEXT NOT NULL,
    subject_id  TEXT REFERENCES memberships (id),   -- whose device; empty for a shared one
    mode        TEXT NOT NULL CHECK (mode IN ('standard', 'easy', 'car')),
    managed     INTEGER NOT NULL CHECK (managed IN (0, 1)),
    zone        TEXT NOT NULL,
    -- What the device can enforce: hide a shortcut, block a launch through the
    -- Launcher, or device-level enforcement the phone's system provides.
    level       TEXT NOT NULL CHECK (level IN ('hide', 'launch', 'device')),
    created_by  TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    retired_at  TEXT
) STRICT;
CREATE INDEX launcher_devices_by_group ON launcher_devices (group_id, retired_at);

CREATE TABLE launcher_policies (
    device_id  TEXT PRIMARY KEY REFERENCES launcher_devices (id),
    version    INTEGER NOT NULL,
    body       TEXT NOT NULL,   -- JSON policy
    updated_by TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;

-- A guardian's decisions: an approval of an app, temporary access, extra minutes.
CREATE TABLE launcher_grants (
    id         TEXT PRIMARY KEY,
    device_id  TEXT NOT NULL REFERENCES launcher_devices (id),
    kind       TEXT NOT NULL CHECK (kind IN ('approval', 'temporary', 'extra_time')),
    app        TEXT NOT NULL DEFAULT '',
    minutes    INTEGER NOT NULL DEFAULT 0,
    until      TEXT NOT NULL DEFAULT '',   -- empty: until revoked
    reason     TEXT NOT NULL DEFAULT '',
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL,
    revoked_at TEXT
) STRICT;
CREATE INDEX launcher_grants_by_device ON launcher_grants (device_id, revoked_at);

-- Minutes the device reports using an app on a local day. The larger report wins.
CREATE TABLE launcher_usage (
    device_id TEXT NOT NULL REFERENCES launcher_devices (id),
    day       TEXT NOT NULL,
    app       TEXT NOT NULL,
    minutes   INTEGER NOT NULL,
    PRIMARY KEY (device_id, day, app)
) STRICT;

-- A child asking for an app or for more time; a guardian answers from their own device.
CREATE TABLE launcher_requests (
    id         TEXT PRIMARY KEY,
    device_id  TEXT NOT NULL REFERENCES launcher_devices (id),
    subject_id TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('app', 'time')),
    app        TEXT NOT NULL DEFAULT '',
    label      TEXT NOT NULL DEFAULT '',
    minutes    INTEGER NOT NULL DEFAULT 0,
    note       TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    decided_by TEXT NOT NULL DEFAULT '',
    decided_at TEXT NOT NULL DEFAULT '',
    approved   INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX launcher_requests_by_device ON launcher_requests (device_id, decided_at);

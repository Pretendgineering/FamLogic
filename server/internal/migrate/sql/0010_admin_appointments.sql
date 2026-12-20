-- A log of Group Admin appointments and removals (03B: confirm and log).
CREATE TABLE admin_appointments (
    id            TEXT PRIMARY KEY,
    group_id      TEXT NOT NULL REFERENCES groups (id),
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    appointed     INTEGER NOT NULL CHECK (appointed IN (0, 1)),
    by_membership TEXT NOT NULL REFERENCES memberships (id),
    at            TEXT NOT NULL
) STRICT;

CREATE INDEX admin_appointments_by_group ON admin_appointments (group_id, at);

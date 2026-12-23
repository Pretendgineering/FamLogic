-- Outside map services (S19, spec 06F). Each starts off: a server admin switches it on, knowing what
-- it tells the outside service. Absence of a row means off.

CREATE TABLE map_services (
    service    TEXT PRIMARY KEY CHECK (service IN ('tiles', 'search')),
    enabled    INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    changed_by TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;

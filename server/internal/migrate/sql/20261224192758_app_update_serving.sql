-- Serving the signed apps from this server (S35, spec 06BD). One row, written only when a server
-- admin switches serving off or on again. No row means on: a server whose image carries the apps
-- offers them, and a server without them offers nothing. Safe for an existing database: new table.

CREATE TABLE app_update_serving (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    serving    INTEGER NOT NULL CHECK (serving IN (0, 1)),
    changed_by TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;

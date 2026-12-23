-- Camera viewing on shared screens (S33, spec 06AW). A shared screen shows a camera only when an
-- admin has granted that one screen that one camera, apart from anyone's own viewing grant.
-- Additive: one new table, nothing existing changes.

CREATE TABLE camera_display_grants (
    camera_id  TEXT NOT NULL REFERENCES cameras (id) ON DELETE CASCADE,
    display_id TEXT NOT NULL REFERENCES displays (id),
    granted_by TEXT NOT NULL,
    granted_at TEXT NOT NULL,
    PRIMARY KEY (camera_id, display_id)
) STRICT;
CREATE INDEX camera_display_grants_by_display ON camera_display_grants (display_id);

-- Presets belong to a group so each family can edit them (03H, 03I). The
-- starting presets are copied in from the catalog the first time a group's
-- policy is read; custom presets are copies a Group Admin makes and names.
CREATE TABLE group_presets (
    group_id   TEXT NOT NULL REFERENCES groups (id),
    id         TEXT NOT NULL,
    label      TEXT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (group_id, id)
) STRICT, WITHOUT ROWID;

CREATE TABLE group_preset_grants (
    group_id TEXT NOT NULL,
    preset   TEXT NOT NULL,
    area     TEXT NOT NULL,
    action   TEXT NOT NULL,
    PRIMARY KEY (group_id, preset, area, action),
    FOREIGN KEY (group_id, preset) REFERENCES group_presets (group_id, id)
) STRICT, WITHOUT ROWID;

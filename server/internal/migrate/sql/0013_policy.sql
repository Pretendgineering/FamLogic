-- Each membership follows a preset (03H), with explicit per-action overrides.
-- Someone who joins starts on the narrowest preset (Friend) until a Group
-- Admin chooses another, so joining never widens access by itself.
ALTER TABLE memberships ADD COLUMN preset TEXT NOT NULL DEFAULT 'friend';
UPDATE memberships SET preset = 'adult' WHERE is_group_admin = 1;

CREATE TABLE member_overrides (
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    area          TEXT NOT NULL,
    action        TEXT NOT NULL,
    state         TEXT NOT NULL CHECK (state IN ('allow', 'deny')),
    set_by        TEXT NOT NULL REFERENCES memberships (id),
    set_at        TEXT NOT NULL,
    PRIMARY KEY (membership_id, area, action)
) STRICT, WITHOUT ROWID;

-- Location privacy zones (S19, spec 06F, IDEA-049): a person's own private boundaries. What a zone
-- is called, where it is and what it does are sealed; nothing about a zone is ever shown to anyone
-- else. A zone only ever makes sharing narrower.

CREATE TABLE privacy_zones (
    id            TEXT PRIMARY KEY,
    group_id      TEXT NOT NULL REFERENCES groups (id),
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    sealed        BLOB NOT NULL,
    until         TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    removed_at    TEXT
) STRICT;
CREATE INDEX privacy_zones_by_member ON privacy_zones (membership_id, removed_at);

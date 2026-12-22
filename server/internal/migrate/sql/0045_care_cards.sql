-- Care Cards (S23, spec 06AP): a named, expiring, revocable link that shows a
-- caregiver only the profile details someone chose. The link's secret is never
-- stored, only its hash. The selection holds ids, not content: what the
-- recipient sees is read from the profile when they open it, so a change is
-- picked up and a deleted detail disappears. Every opening is logged.

CREATE TABLE care_cards (
    id          TEXT PRIMARY KEY,
    group_id    TEXT NOT NULL REFERENCES groups (id),
    profile_id  TEXT NOT NULL,
    recipient   TEXT NOT NULL,
    template    TEXT NOT NULL DEFAULT '',
    selection   TEXT NOT NULL,                              -- JSON: [{"section": id, "fields": [id, ...]}]
    allow_print INTEGER NOT NULL DEFAULT 0 CHECK (allow_print IN (0, 1)),
    token_hash  TEXT NOT NULL UNIQUE,
    created_by  TEXT NOT NULL REFERENCES memberships (id),
    created_at  TEXT NOT NULL,
    expires_at  TEXT NOT NULL,
    revoked_at  TEXT,
    revoked_by  TEXT
) STRICT;

CREATE INDEX care_cards_by_profile ON care_cards (group_id, profile_id);

CREATE TABLE care_card_access (
    id      TEXT PRIMARY KEY,
    card_id TEXT NOT NULL REFERENCES care_cards (id),
    at      TEXT NOT NULL
) STRICT;

CREATE INDEX care_card_access_by_card ON care_card_access (card_id, at);

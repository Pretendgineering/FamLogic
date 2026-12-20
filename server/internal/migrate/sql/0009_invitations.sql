-- Group invitations: one-time, expiring, stored only as a hash of the token.
CREATE TABLE invitations (
    id                  TEXT PRIMARY KEY,
    group_id            TEXT NOT NULL REFERENCES groups (id),
    token_hash          TEXT NOT NULL UNIQUE,
    created_by          TEXT NOT NULL REFERENCES memberships (id),
    created_at          TEXT NOT NULL,
    expires_at          TEXT NOT NULL,
    accepted_at         TEXT,
    accepted_account_id TEXT REFERENCES accounts (id),
    revoked_at          TEXT
) STRICT;

CREATE INDEX invitations_by_group ON invitations (group_id);

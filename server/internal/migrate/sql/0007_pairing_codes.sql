-- Temporary pairing codes. Only a hash of the code is kept; a code works once
-- and for 15 minutes at most.
CREATE TABLE pairing_codes (
    id            TEXT PRIMARY KEY,
    account_id    TEXT NOT NULL REFERENCES accounts (id), -- the account the new device will sign in as
    created_by    TEXT NOT NULL REFERENCES accounts (id),
    code_hash     TEXT NOT NULL UNIQUE,
    created_at    TEXT NOT NULL,
    expires_at    TEXT NOT NULL,
    used_at       TEXT,
    revoked_at    TEXT
) STRICT;

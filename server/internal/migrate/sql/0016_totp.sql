-- Optional authenticator-app second factor (OPEN-10 b). Never required: an
-- account without a row here signs in and elevates with the password alone.
CREATE TABLE totp (
    account_id    TEXT PRIMARY KEY REFERENCES accounts (id),
    secret_sealed BLOB NOT NULL,
    created_at    TEXT NOT NULL,
    enabled_at    TEXT,
    last_step     INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE totp_recovery_codes (
    account_id TEXT NOT NULL REFERENCES accounts (id),
    code_hash  TEXT NOT NULL,
    used_at    TEXT,
    PRIMARY KEY (account_id, code_hash)
) STRICT, WITHOUT ROWID;

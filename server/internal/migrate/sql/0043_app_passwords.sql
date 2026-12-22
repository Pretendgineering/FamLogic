-- App passwords (spec 06P: CalDAV "with app passwords instead of the main
-- password"): a long random secret a calendar app uses in place of someone's
-- own password, one per app, each stoppable on its own. Only a hash is kept,
-- so the secret is shown once. They open calendars only, never the rest of
-- the account.
CREATE TABLE app_passwords (
    id           TEXT PRIMARY KEY,
    account_id   TEXT NOT NULL REFERENCES accounts (id),
    name         TEXT NOT NULL,
    scope        TEXT NOT NULL DEFAULT 'calendar',
    secret_hash  TEXT NOT NULL UNIQUE,
    created_at   TEXT NOT NULL,
    last_used_at TEXT,
    revoked_at   TEXT
) STRICT;

CREATE INDEX app_passwords_by_account ON app_passwords (account_id) WHERE revoked_at IS NULL;

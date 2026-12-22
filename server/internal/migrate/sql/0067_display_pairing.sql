-- A shared screen pairs by showing a code that a group admin enters (spec 06B,
-- 06AX). The screen is never an account: its token reaches only its own view.
CREATE TABLE display_pairings (
    id           TEXT PRIMARY KEY,
    code_hash    TEXT NOT NULL,
    secret_hash  TEXT NOT NULL,
    created_at   TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    display_id   TEXT REFERENCES displays (id),
    approved_by  TEXT,
    approved_at  TEXT,
    claimed_at   TEXT,
    token_hash   TEXT,
    last_seen_at TEXT,
    revoked_at   TEXT
) STRICT;
CREATE INDEX display_pairings_by_code ON display_pairings (code_hash);
CREATE UNIQUE INDEX display_pairings_by_token ON display_pairings (token_hash) WHERE token_hash IS NOT NULL;
CREATE INDEX display_pairings_by_display ON display_pairings (display_id, revoked_at);

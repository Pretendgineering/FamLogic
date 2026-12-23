-- Universal Search (XC-SEARCH): recent and saved searches. Only the words and
-- filters a person typed are kept, never a result, a title or a count, so
-- rerunning a search always applies the permissions of that moment.

CREATE TABLE search_history (
    id         TEXT PRIMARY KEY,
    account_id TEXT NOT NULL REFERENCES accounts (id),
    kind       TEXT NOT NULL CHECK (kind IN ('recent', 'saved')),
    name       TEXT NOT NULL DEFAULT '',
    text       TEXT NOT NULL,
    filters    TEXT NOT NULL DEFAULT '{}',
    created_at TEXT NOT NULL
);

CREATE INDEX search_history_by_account ON search_history (account_id, kind, created_at);

-- Private calendar feeds (spec 06P "explicit read-only feeds", 06R): a secret
-- link a person can give to another calendar app. Only a hash of the secret is
-- kept, so it is shown once. A feed reads as its member, at fetch time.
CREATE TABLE calendar_feeds (
    id            TEXT PRIMARY KEY,
    group_id      TEXT NOT NULL REFERENCES groups (id),
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    name          TEXT NOT NULL,
    calendar_id   TEXT NOT NULL DEFAULT '',
    token_hash    TEXT NOT NULL UNIQUE,
    created_at    TEXT NOT NULL,
    last_used_at  TEXT,
    revoked_at    TEXT
) STRICT;

CREATE INDEX calendar_feeds_by_member ON calendar_feeds (membership_id) WHERE revoked_at IS NULL;

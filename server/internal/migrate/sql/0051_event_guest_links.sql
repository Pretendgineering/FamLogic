-- Guest links (spec 06R): a private page for one event that someone without an
-- account can open to answer, with a link per guest that can be stopped.
-- Only a hash of the secret is kept, so the link is shown once. The page
-- reads the event as the person who made the link, at request time.
CREATE TABLE event_guest_links (
    id                  TEXT PRIMARY KEY,
    group_id            TEXT NOT NULL REFERENCES groups (id),
    event_id            TEXT NOT NULL,
    creator_membership  TEXT NOT NULL REFERENCES memberships (id),
    label               TEXT NOT NULL,
    token_hash          TEXT NOT NULL UNIQUE,
    created_at          TEXT NOT NULL,
    expires_at          TEXT NOT NULL,
    revoked_at          TEXT,
    show_notes          INTEGER NOT NULL DEFAULT 0,
    show_place          INTEGER NOT NULL DEFAULT 0,
    extra_max           INTEGER NOT NULL DEFAULT 0,
    ask                 TEXT NOT NULL DEFAULT '',
    response            TEXT NOT NULL DEFAULT '',
    extra               INTEGER NOT NULL DEFAULT 0,
    answer              TEXT NOT NULL DEFAULT '',
    responded_at        TEXT,
    last_opened_at      TEXT
) STRICT;

CREATE INDEX event_guest_links_by_event ON event_guest_links (event_id) WHERE revoked_at IS NULL;

-- Event invitations and RSVPs (spec 06Q). An invitation is the row with an
-- empty occurrence; a response to a single date of a repeating event is a row
-- with that date's key, and falls back to the invitation's response.
CREATE TABLE calendar_invites (
    event_id     TEXT NOT NULL,
    member_id    TEXT NOT NULL REFERENCES memberships (id),
    occurrence   TEXT NOT NULL DEFAULT '',
    required     INTEGER NOT NULL DEFAULT 0,
    response     TEXT NOT NULL DEFAULT 'awaiting' CHECK (response IN ('awaiting', 'attending', 'not_attending', 'maybe')),
    guests       INTEGER NOT NULL DEFAULT 0 CHECK (guests >= 0),
    invited_by   TEXT NOT NULL DEFAULT '',
    invited_at   TEXT NOT NULL DEFAULT '',
    responded_at TEXT,
    PRIMARY KEY (event_id, member_id, occurrence)
) STRICT, WITHOUT ROWID;

CREATE INDEX calendar_invites_by_member ON calendar_invites (member_id) WHERE occurrence = '';

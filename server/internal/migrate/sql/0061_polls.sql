-- Shared polls (XC-POLLS, spec section 6). A poll's question, options and
-- settings are a sealed record in the "polls" family that follows its host's
-- audience; only the votes live here. In an anonymous poll "voter" is a one-way
-- hash that only the poll's own salt can reproduce, never a membership id, so
-- no listing can say who voted for what.

CREATE TABLE poll_votes (
    poll_id    TEXT NOT NULL REFERENCES records (id),
    voter      TEXT NOT NULL,
    choices    TEXT NOT NULL,   -- JSON array of option ids
    updated_at TEXT NOT NULL,
    PRIMARY KEY (poll_id, voter)
) STRICT;

-- Size freshness reminders (S23, spec 06AP, IDEA-142): one row per card and
-- person, so a reminder is sent at most once per repeat period and a restart or
-- a second sweep never tells anyone twice.
CREATE TABLE profile_size_reminders (
    profile_id TEXT NOT NULL,
    account_id TEXT NOT NULL,
    group_id   TEXT NOT NULL REFERENCES groups(id),
    sent_at    TEXT NOT NULL,
    PRIMARY KEY (profile_id, account_id)
) STRICT;

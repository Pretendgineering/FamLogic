-- Use-by reminders (S22, pantry): a person can ask for one daily notice when food in the pantry is due
-- within some days or past its date. Off by default. One notice a day at most per person and group.
CREATE TABLE IF NOT EXISTS pantry_reminders (
    group_id  TEXT NOT NULL,
    member_id TEXT NOT NULL,
    days      INTEGER NOT NULL CHECK (days BETWEEN 0 AND 30),
    PRIMARY KEY (group_id, member_id)
);
CREATE TABLE IF NOT EXISTS pantry_reminders_sent (
    group_id  TEXT NOT NULL,
    member_id TEXT NOT NULL,
    day       TEXT NOT NULL,
    PRIMARY KEY (group_id, member_id, day)
);

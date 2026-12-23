-- A reminder held back because of the person's kind of day (Day Profiles, Proposed). The row still marks the reminder as handled so it is not
-- tried again, and the person can see that it was held. 0 means it was sent.
ALTER TABLE calendar_reminders_sent ADD COLUMN held INTEGER NOT NULL DEFAULT 0;

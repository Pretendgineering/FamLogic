-- Leave-by reminders (S17, spec 06Q, IDEA-080). One optional setting per event: how long the trip takes
-- (typed by hand, or copied from a saved trip when it was set), how long to get ready before leaving, and
-- a buffer to arrive early. A reminder goes to the driver of that leg, or the organiser, once the time to
-- start getting ready has come. No location and no routing is involved. It adds one new table only.
CREATE TABLE calendar_leave_by (
    event_id       TEXT PRIMARY KEY,
    travel_minutes INTEGER NOT NULL CHECK (travel_minutes BETWEEN 1 AND 720),
    prep_minutes   INTEGER NOT NULL CHECK (prep_minutes BETWEEN 0 AND 240),
    buffer_minutes INTEGER NOT NULL CHECK (buffer_minutes BETWEEN 0 AND 120),
    set_by         TEXT NOT NULL,
    set_at         TEXT NOT NULL
) STRICT;

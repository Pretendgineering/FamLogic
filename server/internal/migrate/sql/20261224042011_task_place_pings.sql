-- Place reminders for tasks (spec 06T, 06H). A to-do tied to a place reminds its people when they arrive while it is still to do, at most
-- once every half hour. One row per task and person holds when they were last told.
CREATE TABLE task_place_pings (
    task_id   TEXT NOT NULL,
    member_id TEXT NOT NULL,
    at        TEXT NOT NULL,
    PRIMARY KEY (task_id, member_id)
) STRICT, WITHOUT ROWID;

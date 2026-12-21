-- Per-group unread counters for the group switcher (03J). A muted group keeps
-- no counter; opening a group clears its counter.
CREATE TABLE unread_counts (
    group_id   TEXT NOT NULL,
    account_id TEXT NOT NULL,
    count      INTEGER NOT NULL,
    PRIMARY KEY (group_id, account_id)
) STRICT, WITHOUT ROWID;

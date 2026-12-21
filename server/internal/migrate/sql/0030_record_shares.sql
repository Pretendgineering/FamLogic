-- Item-level sharing (spec 03F, 03G): who may do what with one record, such as
-- one calendar or one list. member_id is a membership id, or '*' for everyone
-- the record's audience reaches. A level is one of the four cumulative tiers;
-- custom, when set, is a JSON list of actions that replaces the level.
CREATE TABLE record_shares (
    record_id TEXT NOT NULL REFERENCES records (id),
    member_id TEXT NOT NULL,
    level     TEXT NOT NULL DEFAULT '',
    custom    TEXT,
    no_access INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (record_id, member_id)
) STRICT, WITHOUT ROWID;

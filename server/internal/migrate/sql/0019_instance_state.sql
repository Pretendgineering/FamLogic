-- Instance-wide flags. After a restore, outbound channels (messages, push,
-- email, webhooks) stay held until a Server Admin has reviewed the restored
-- data (05D, REST-01).
CREATE TABLE instance_state (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    changed_at TEXT NOT NULL
) STRICT, WITHOUT ROWID;

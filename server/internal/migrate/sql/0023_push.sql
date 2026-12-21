-- Web Push (OPEN-08): the server's own VAPID key pair and each device's push
-- subscription. The private key is sealed with the keyring, never stored plain.
CREATE TABLE vapid_keys (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    public_key  TEXT NOT NULL,
    private_key BLOB NOT NULL,
    created_at  TEXT NOT NULL
) STRICT;

CREATE TABLE push_subscriptions (
    device_id  TEXT PRIMARY KEY REFERENCES devices (id),
    endpoint   TEXT NOT NULL,
    p256dh     TEXT NOT NULL,
    auth       TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;

-- Webhooks for agent credentials (S30, Proposed): a credential's owner may ask the server to
-- tell an outside address that something happened. The message carries ids and the kind of
-- event only, never contents. A server admin must list the destination host first; the list
-- starts empty, so nothing is sent anywhere until a person turns it on. Adding tables only.
CREATE TABLE webhook_allow (
  host     TEXT PRIMARY KEY,
  added_by TEXT NOT NULL,
  added_at TEXT NOT NULL
) STRICT;

CREATE TABLE webhook_subscriptions (
  id            TEXT PRIMARY KEY,
  credential_id TEXT NOT NULL REFERENCES agent_credentials (id),
  account_id    TEXT NOT NULL,
  group_id      TEXT NOT NULL,
  url           TEXT NOT NULL,
  secret_sealed BLOB NOT NULL,
  kinds         TEXT NOT NULL,
  created_at    TEXT NOT NULL,
  paused_at     TEXT,
  paused_why    TEXT NOT NULL DEFAULT '',
  last_at       TEXT,
  last_result   TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX webhook_subscriptions_credential ON webhook_subscriptions (credential_id);
CREATE INDEX webhook_subscriptions_group ON webhook_subscriptions (group_id);

CREATE TABLE webhook_deliveries (
  id              TEXT PRIMARY KEY,
  subscription_id TEXT NOT NULL REFERENCES webhook_subscriptions (id),
  event_id        TEXT NOT NULL,
  kind            TEXT NOT NULL,
  record_id       TEXT NOT NULL,
  at              TEXT NOT NULL,
  attempts        INTEGER NOT NULL DEFAULT 0,
  next_at         TEXT NOT NULL,
  state           TEXT NOT NULL DEFAULT 'pending',
  last_error      TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX webhook_deliveries_due ON webhook_deliveries (state, next_at);
CREATE INDEX webhook_deliveries_subscription ON webhook_deliveries (subscription_id);

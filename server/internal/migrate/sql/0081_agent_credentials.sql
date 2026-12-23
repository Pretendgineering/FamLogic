-- Agent credentials (S30, spec 02G and 06BC): a named credential a person makes for an
-- outside script or agent. It never has more than that person's own rights in one group, is
-- read-only unless chosen otherwise, always expires, and can be stopped at once. Only a hash
-- of the secret is kept. This step stores and manages them; nothing accepts one yet.
CREATE TABLE agent_credentials (
  id           TEXT PRIMARY KEY,
  account_id   TEXT NOT NULL REFERENCES accounts (id),
  group_id     TEXT NOT NULL REFERENCES groups (id),
  name         TEXT NOT NULL,
  note         TEXT NOT NULL DEFAULT '',
  secret_hash  TEXT NOT NULL UNIQUE,
  grants       TEXT NOT NULL,
  created_at   TEXT NOT NULL,
  expires_at   TEXT NOT NULL,
  last_used_at TEXT,
  suspended_at TEXT,
  revoked_at   TEXT
);
CREATE INDEX agent_credentials_account ON agent_credentials (account_id, group_id);

CREATE TABLE agent_credential_events (
  id            TEXT PRIMARY KEY,
  credential_id TEXT NOT NULL REFERENCES agent_credentials (id),
  at            TEXT NOT NULL,
  kind          TEXT NOT NULL,
  by_account    TEXT NOT NULL
);
CREATE INDEX agent_credential_events_credential ON agent_credential_events (credential_id, at);

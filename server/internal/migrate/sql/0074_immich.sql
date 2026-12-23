-- Immich sources for picture frames (S24, spec 06AY). The server's admin lists the
-- addresses this server may call (empty until they add one); a group's admin adds
-- shared links on those addresses. The link's key is kept sealed.

CREATE TABLE outbound_allow (
    host     TEXT PRIMARY KEY,
    added_by TEXT NOT NULL,
    added_at TEXT NOT NULL
) STRICT;

CREATE TABLE immich_sources (
    id         TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL REFERENCES groups (id),
    name       TEXT NOT NULL,
    base_url   TEXT NOT NULL,
    host       TEXT NOT NULL,
    sealed_key BLOB NOT NULL,
    created_by TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;
CREATE INDEX immich_sources_by_group ON immich_sources (group_id);
CREATE INDEX immich_sources_by_host ON immich_sources (host);

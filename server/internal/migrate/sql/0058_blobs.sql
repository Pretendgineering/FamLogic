-- Stored files: photos, documents, attachments (spec 12.2, the blob store).
-- The file itself lives under blobs/ sealed with its own random key; this row
-- holds that key wrapped by the group's data key, so deleting the row (which
-- clears the key) makes the file unreadable even if a copy of it survives in a
-- backup. A file belongs to one record once a module attaches it, and who may
-- read it is who may read that record. Until then only the uploader can.
CREATE TABLE blobs (
    id           TEXT PRIMARY KEY,
    group_id     TEXT NOT NULL,           -- no foreign key: a closed group's files are swept
    uploader     TEXT NOT NULL,           -- account id
    purpose      TEXT NOT NULL,           -- what the owning module calls it, such as profile_photo
    content_type TEXT NOT NULL,           -- decided by the server from the bytes, never the client
    name         TEXT NOT NULL,           -- display name only, never used as a path
    size         INTEGER NOT NULL,
    sha256       TEXT NOT NULL,           -- of the plain bytes, for checks and duplicate hints
    wrapped_key  BLOB,                    -- NULL once deleted
    record_id    TEXT,                    -- NULL while pending
    state        TEXT NOT NULL CHECK (state IN ('pending', 'attached', 'deleted')),
    created_at   TEXT NOT NULL,
    attached_at  TEXT,
    deleted_at   TEXT
) STRICT;

CREATE INDEX blobs_by_record ON blobs (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX blobs_pending ON blobs (uploader, created_at) WHERE state = 'pending';

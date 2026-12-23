-- Position in an SOS and in a Safe Journey (S20, Taylor 23 December 2026). Only a position outside every
-- private zone of the person is ever kept: one taken inside a zone is dropped, and an earlier position from
-- outside is kept and labelled last known. Sealed, and cleared when the SOS ends or the journey stops being
-- active. A journey shares position only when its owner chose that when starting it. Additive.
ALTER TABLE safety_sos ADD COLUMN pos_sealed BLOB;
ALTER TABLE safety_sos ADD COLUMN pos_at TEXT NOT NULL DEFAULT '';
ALTER TABLE safety_journeys ADD COLUMN share_location INTEGER NOT NULL DEFAULT 0;
ALTER TABLE safety_journeys ADD COLUMN pos_sealed BLOB;
ALTER TABLE safety_journeys ADD COLUMN pos_at TEXT NOT NULL DEFAULT '';

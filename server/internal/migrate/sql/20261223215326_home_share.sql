-- Sharing Home layouts (spec 03K, IDEA-023): personal templates and layouts offered to another member.
-- Both hold a layout package, which is structure only (tiles, sizes, places, page names and ordinary settings; never a
-- private target, a note's words or a data source), validated on the server before it is stored. An offer changes nothing
-- for its recipient until they preview it and add it themselves. Only adds tables.
CREATE TABLE home_templates (
  id            TEXT PRIMARY KEY,
  group_id      TEXT NOT NULL REFERENCES groups (id),
  membership_id TEXT NOT NULL REFERENCES memberships (id),
  name          TEXT NOT NULL,
  package       TEXT NOT NULL,
  created_at    TEXT NOT NULL
);
CREATE INDEX home_templates_by_member ON home_templates (membership_id, created_at);

CREATE TABLE home_offers (
  id        TEXT PRIMARY KEY,
  group_id  TEXT NOT NULL REFERENCES groups (id),
  from_id   TEXT NOT NULL REFERENCES memberships (id),
  to_id     TEXT NOT NULL REFERENCES memberships (id),
  name      TEXT NOT NULL,
  package   TEXT NOT NULL,
  state     TEXT NOT NULL CHECK (state IN ('pending', 'accepted', 'declined', 'withdrawn')),
  created_at TEXT NOT NULL,
  decided_at TEXT
);
CREATE INDEX home_offers_to ON home_offers (to_id, state, created_at);
CREATE INDEX home_offers_from ON home_offers (from_id, created_at);

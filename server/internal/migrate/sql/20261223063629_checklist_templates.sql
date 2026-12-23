-- Checklist templates (S11 task 7, spec 06V and IDEA-083): a named list of items a family keeps to
-- start new checklists from, such as a swim kit, and the links that say when to offer it. This only
-- adds two tables; nothing existing changes. A template is never attached to anything on its own:
-- a person accepts an offer and gets a fresh checklist, and the template stays as it was.
CREATE TABLE checklist_templates (
  id         TEXT PRIMARY KEY,
  group_id   TEXT NOT NULL REFERENCES groups (id),
  name       TEXT NOT NULL,
  items      TEXT NOT NULL,
  created_by TEXT NOT NULL REFERENCES memberships (id),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  retired_at TEXT
);
CREATE INDEX checklist_templates_group ON checklist_templates (group_id, retired_at);

CREATE TABLE checklist_template_links (
  template_id TEXT NOT NULL REFERENCES checklist_templates (id),
  kind        TEXT NOT NULL,
  value       TEXT NOT NULL,
  PRIMARY KEY (template_id, kind, value)
);
CREATE INDEX checklist_template_links_match ON checklist_template_links (kind, value);

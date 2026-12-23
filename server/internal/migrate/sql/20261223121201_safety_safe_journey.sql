-- Safe Journey (S20, spec 06I, IDEA-048). Explicitly started, with a duration and optional destination
-- label (never coordinates: no position is carried). Watchers are asked, and only an explicit
-- acknowledgement makes someone a watcher. Practice journeys send nothing. Additive.
CREATE TABLE safety_journeys (
  id TEXT PRIMARY KEY,
  group_id TEXT NOT NULL,
  subject TEXT NOT NULL,
  destination TEXT NOT NULL DEFAULT '',
  practice INTEGER NOT NULL DEFAULT 0,
  state TEXT NOT NULL CHECK (state IN ('active', 'arrived', 'ended', 'missed')),
  started_at TEXT NOT NULL,
  expires_at TEXT NOT NULL,
  checkin_every_min INTEGER NOT NULL DEFAULT 0,
  next_checkin_at TEXT NOT NULL DEFAULT '',
  grace_min INTEGER NOT NULL DEFAULT 10,
  extensions INTEGER NOT NULL DEFAULT 0,
  alert_id TEXT NOT NULL DEFAULT '',
  escalated INTEGER NOT NULL DEFAULT 0,
  closed_at TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX safety_journeys_subject ON safety_journeys (group_id, subject, state);

CREATE TABLE safety_journey_watchers (
  journey_id TEXT NOT NULL,
  membership_id TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('requested', 'acknowledged')),
  requested_at TEXT NOT NULL,
  acknowledged_at TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (journey_id, membership_id)
) STRICT;

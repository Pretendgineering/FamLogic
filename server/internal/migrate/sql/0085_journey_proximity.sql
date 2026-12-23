-- Pickup proximity alerts (S19, spec 06I): a journey to a saved place can tell the people with the
-- ETA grant once when the traveller gets within a distance of it. Off (0) unless chosen. Nothing
-- about where the traveller is goes to them, only that they are close.

ALTER TABLE journeys ADD COLUMN proximity_m INTEGER NOT NULL DEFAULT 0 CHECK (proximity_m = 0 OR proximity_m BETWEEN 50 AND 5000);
ALTER TABLE journeys ADD COLUMN near_at TEXT NOT NULL DEFAULT '';

-- Which app, and which version of it, each signed-in device last said it is running. Both are filled in by the
-- app itself and stay empty until it does (earlier devices are untouched).
ALTER TABLE devices ADD COLUMN app TEXT;
ALTER TABLE devices ADD COLUMN app_version TEXT;
ALTER TABLE devices ADD COLUMN app_reported_at TEXT;

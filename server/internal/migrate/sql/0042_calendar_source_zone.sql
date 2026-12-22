-- The time zone for times an outside calendar's file gives no zone for.
ALTER TABLE calendar_sources ADD COLUMN zone TEXT NOT NULL DEFAULT '';

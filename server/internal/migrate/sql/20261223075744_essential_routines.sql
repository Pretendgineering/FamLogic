-- A routine marked essential (medication, animal care, a safety check) still starts on its schedule for
-- someone who is away. Off for every routine that exists, so nothing changes until someone turns it on.
ALTER TABLE routines ADD COLUMN essential INTEGER NOT NULL DEFAULT 0;

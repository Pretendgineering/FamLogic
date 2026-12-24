-- SOS "how far away am I" (spec: the prototype's rides row, Keep; coordinator's pick, Proposed). A contact who
-- answers an SOS "on my way" may tick that they want the person who sent it to see roughly how far away they
-- are. It is a yes or no on the answer, off by default, and no position is stored: the distance is worked out
-- when the SOS is read, from what the sender may already see of that contact. Safe for existing data: one new
-- column with a default of 0.
ALTER TABLE safety_sos_recipients ADD COLUMN share_distance INTEGER NOT NULL DEFAULT 0 CHECK (share_distance IN (0, 1));

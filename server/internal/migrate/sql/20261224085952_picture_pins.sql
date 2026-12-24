-- A picture PIN (S24, spec 04B "a picture or symbol PIN for nonreaders"). It is the same secret as a
-- digit PIN, kept the same salted way: each picture stands for one of the digits 1 to 8. This only
-- records which keypad a person gets at a screen, so a child who cannot read numbers sees pictures.
ALTER TABLE member_pins ADD COLUMN style TEXT NOT NULL DEFAULT 'digits' CHECK (style IN ('digits', 'pictures'));

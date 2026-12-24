-- Voice messages in Chat (S18, spec 06J): a Group Admin can switch voice messages off for one member, like pictures
-- and PDFs. On for everyone until limited. Additive.
ALTER TABLE chat_member_files ADD COLUMN voice INTEGER NOT NULL DEFAULT 1;

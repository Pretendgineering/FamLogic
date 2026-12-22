-- An invitation can carry the role (preset) the person starts on, and can
-- require a Group Admin's approval before the person gets in (06B, IDEA-324).
-- A joiner waiting for approval is a suspended membership with this marker, so
-- every access check that already refuses suspended members refuses them too.
ALTER TABLE invitations ADD COLUMN preset TEXT NOT NULL DEFAULT 'friend';
ALTER TABLE invitations ADD COLUMN needs_approval INTEGER NOT NULL DEFAULT 0;
ALTER TABLE memberships ADD COLUMN awaiting_approval_at TEXT;

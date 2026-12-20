-- Suspending one membership (02Q, GRP-02): the person stays a member, with
-- data and history untouched, but loses access in this group only.
ALTER TABLE memberships ADD COLUMN suspended_at TEXT;
ALTER TABLE memberships ADD COLUMN suspended_by TEXT REFERENCES memberships (id);
ALTER TABLE memberships ADD COLUMN suspended_reason TEXT;
ALTER TABLE memberships ADD COLUMN suspended_until TEXT;

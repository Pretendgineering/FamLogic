-- "Create groups" is a server-account permission, on by default (decision 03A).
ALTER TABLE accounts ADD COLUMN can_create_groups INTEGER NOT NULL DEFAULT 1 CHECK (can_create_groups IN (0, 1));

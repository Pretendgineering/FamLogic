-- Tools shell (S16, spec 06AJ). A group's admins switch each tool on or off for
-- the group; a member can hide their own shortcut to a tool. Hiding a shortcut
-- never grants or removes access, and switching a tool off keeps its records.

CREATE TABLE group_tools (
    group_id   TEXT NOT NULL REFERENCES groups (id),
    tool_id    TEXT NOT NULL,
    enabled    INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    changed_by TEXT NOT NULL,
    changed_at TEXT NOT NULL,
    PRIMARY KEY (group_id, tool_id)
) STRICT;

CREATE TABLE member_tool_hidden (
    membership_id TEXT NOT NULL REFERENCES memberships (id),
    tool_id       TEXT NOT NULL,
    hidden_at     TEXT NOT NULL,
    PRIMARY KEY (membership_id, tool_id)
) STRICT;

# The audit log is one append-only, hash-chained table

Date: 23 December 2026. Chosen by the coordinator and Claude Code, not yet seen by Taylor; easy to change. Proposed.

- One table, `audit_log`, holds what was done with exceptional authority: the action, who, about whom, a target id and a few plain facts. Never the contents of a record, a message or a private name. Each row's fingerprint covers the row and the one before it. Updates are refused by the database and deletes only inside the retention purge.
- Server Admin Mode starts only if its start is recorded. Every elevated Server Admin request is recorded before it answers; if it cannot be, it does not happen. Safety never waits on the log: an SOS or an emergency card opening is tried once, kept and written later marked "written afterwards".
- Kept 365 days (the spec's audit period, changeable in retention settings). The purge removes the oldest entries and keeps the last removed fingerprint so the rest still checks.
- A deleted member's entries stay and read "Deleted user"; the row holds only the id, so the chain never changes.
- The older partial logs (elevation events, private opens, agent key events) are copied in once at start-up, each with its own time. The older tables stay.
- Only an elevated Server Admin reads the log. A person sees entries about themselves only as private opens (02A); a report about someone, or who made it, is never shown to the person it is about.
- The app says plainly that the chain shows tampering but cannot stop someone who controls the server's files.

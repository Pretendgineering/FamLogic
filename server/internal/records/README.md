# records

The record store: the common envelope (spec §12.5), sealed private and sensitive payloads, revisions, merge of stale saves with preserved conflicts, and idempotent change ids. Modules store their data here and call `policy.Decide` through the `Authorize` function the service is given.

Recycle bin, retention and restore arrive with S06 tasks 2 to 4. There is no HTTP API for records yet; each module adds its own endpoints in `contracts/`.

## Item-level sharing

`SetShares` stores who may do what with one record (spec 03F, 03G) in `record_shares`: a level, custom actions or no access, for a person or for `*` (everyone the audience reaches). `ItemActions` answers what the caller may do; the owner may do everything and a person's own rule replaces the one for everyone. It never widens the group's own permissions, so callers still check the area grant too. Setting shares also sets the record's audience, and moves the record between the private (sealed) and shared (plain) forms, re-storing its history and kept conflicts, so no one else can read it once nobody is shared with. `FollowAudience` and `AlignAudience` keep items that live inside a container (events in a calendar) on the container's audience plus the container's owner.


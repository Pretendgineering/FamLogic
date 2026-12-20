# records

The record store: the common envelope (spec §12.5), sealed private and sensitive payloads, revisions, merge of stale saves with preserved conflicts, and idempotent change ids. Modules store their data here and call `policy.Decide` through the `Authorize` function the service is given.

Recycle bin, retention and restore arrive with S06 tasks 2 to 4. There is no HTTP API for records yet; each module adds its own endpoints in `contracts/`.

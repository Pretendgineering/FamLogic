# Family Feed on shared screens: first names only (Proposed)

Date: 23 December 2026. Status: **Proposed**. Naming authors on a wall is a product question the spec does not settle (06AX says a shared screen shows only what its viewer settings allow and never private details). Taylor has not answered; this is the least-revealing reading and is easy to change.

- A screen that may show the Feed (`feed` in its viewer modules) reads `GET /v1/display/feed/posts`: current posts for the whole group, pinned first then newest, at most 20, with expired posts left out.
- Each post carries the author's **first name** (`authorName`, the first word of their display name) and an empty `author`. A screen is never told who the author is by id, and gets no comments, reactions, counts or removal rights. Posts that are private or for fewer than the whole group never reach it.
- The tile is the same Feed tile as on Home, read-only: it does not open the feed, and it does not read the member list.
- If Taylor prefers no names, or full names, only `ScreenPosts` and the tile change.

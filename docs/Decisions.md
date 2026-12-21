# Owner decisions log

Every decision Taylor (the owner) has made while the rebuild is underway, newest last, with its date and where it lives. The specification (`docs/FamLogic-Rebuild.md`) holds the 98 earlier owner decisions by ID; this file holds the ones made in conversation since, so a new session needs no chat history. Only the owner decides. Add a line in the same pull request that records or acts on a decision, and never reword an existing line.

| Date | Decision | Where it lives |
|---|---|---|
| 2026-12-13 | OPEN-10 (b): Server Admin Mode needs the password again, plus an **optional** authenticator-app code and recovery codes. Never required. | Spec OPEN-10, §12.4 |
| 2026-12-20 | The builder (Claude Code) merges its own pull requests once checks pass and there is no conflict. Taylor is not a required reviewer. | `AGENTS.md`, `docs/agents/Workflow.md` (PR 23) |
| 2026-12-20 | Go 1.26 is the minimum server toolchain. | `server/go.mod` (PR 21) |
| 2026-12-20 | Android application IDs are `org.famlogic.v1.app.{foss,google}.dev` and `org.famlogic.v1.launcher.{foss,google}.dev`. | `android/` (PR 25) |
| 2026-12-20 | Slices S00 to S05 are approved to start and were built; each approval is noted "Approved by Taylor, <date>" on the slice's first issue. S06 was approved later the same day ("Yes", after the coordinator asked whether to start it); S07 and later need a new go-ahead. | GitHub issues 8, 13 to 18 |
| 2026-12-20 | The recovery kit passphrase is 12 characters. | Spec §12.5 key mount, S02 (PR 51) |
| 2026-12-20 | First-run setup is protected by a setup password (`FAMLOGIC_SETUP_PASSWORD`, at least 12 characters). **When unset, setup is turned off** (the server still runs). Chosen over one-time codes in the logs. | PR 57, spec AUTH-01 |
| 2026-12-20 | GRP-02: suspension is its own membership state, separate from removal and re-invitation. | Spec 02Q, PR 63 |
| 2026-12-20 | The preset-by-module matrix in `contracts/capabilities.yaml` (values proposed by Claude) is approved as it stands. It stays editable per group. | Spec §12.4, S05 |
| 2026-12-20 | The authenticator-app second factor is wanted as an optional layer members turn on. It is never a requirement. | OPEN-10 (b), the TOTP follow-up |
| 2026-12-20 | The repository is the source of truth for the build plan, progress and decisions, so any new session or agent can continue without chat history. | `docs/STATUS.md`, this file, `AGENTS.md` |
| 2026-12-20 | Leave the "Protect Main" ruleset as it is. (Optional later: add the `ci` jobs as required checks.) | GitHub settings |
| 2026-12-21 | S07 (delivery core) is approved and was built (issue 19). Urgent notices such as an SOS always get through: they alert even when a group is Muted, Silent or temporarily muted, and are never held by quiet hours. The quiet-hours time zone should default to the member's home location; until a home location exists the default is UTC. | Spec 03J, S07 (PRs 89 to 93), the urgent-through-mute PR |
| 2026-12-21 | S08 (client base) is approved to start. Taylor wants screenshots where relevant and a note in each update on how close the build is to a version he can test. | Issue for S08, `docs/STATUS.md` |
| earlier | The Kanban board for family work days is tabled until after v1.0. | `docs/Ideas.md` |
| 2026-12-21 | Taylor: keep the same variety of colour themes the prototype had, not just light and dark. The twelve theme IDs, names and order are kept (Default, Hobbit Door, Boring Blue, Lofi Cabin, Logic Noir, Suspicious Orange, And Chill, Night Shift, Gamer Mode, Grandma's Couch, High contrast, Hannah's Theme last), each with a light and a dark scheme and a separate Match device choice. Colours are new and contrast-tested; nothing was copied from the prototype. Child-facing names are proposed. | PR for this change |
| 2026-12-21 | Taylor approved the proposed design values (colours, sizes, spacing and the twelve themes); the starter-tile choices and child-facing theme names are fine for now and still editable. S11 (tasks) is approved to start. | Issue for S11, `docs/STATUS.md` |
| 2026-12-21 | Build priorities from Taylor: strong, stable foundations come before speed, so go carefully and get each step right so later modules and development go well. The look, layout and behaviour must stay consistent across every platform (web, Android, TV, Pebble). General order, not to the letter: tasks (S11), then recurrence (S13) and calendar (S17) with the features that sit beside them (chores, routines, tools), then the Android screens. Chat, Budget and Health are lower priority. Where good foundations call for a different order, the foundations win; record the change here. | `docs/STATUS.md` |

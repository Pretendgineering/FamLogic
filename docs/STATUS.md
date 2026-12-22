# Build status

This is where the build stands, kept in the repository so a new session or agent can pick up with no chat history. Update it in the same pull request as any change to the facts below, and merge `main` first so two edits don't collide. Decisions with dates are in [`Decisions.md`](Decisions.md); the plan is spec [§12.9](FamLogic-Rebuild.md#slices); rules are in [`../AGENTS.md`](../AGENTS.md) and [`agents/Workflow.md`](agents/Workflow.md). If this file and GitHub disagree, GitHub issues and `main` win; fix this file.

**Last updated:** 22 December 2026, during S23 and S35.

## Where we are

| Slice | State | Pull requests |
|---|---|---|
| S00 Foundation (skeleton, contracts and codegen, fixtures and real-data guard, Android and Pebble skeletons, CI) | Done | 20 to 25 |
| S01 Server core (config, SQLite and migrations, journal, HTTP server, Docker image) | Done | 31 to 35 |
| S02 Crypto (master key mount, key hierarchy, backup key and recovery kit) | Done | 44, 46, 48, 51 |
| S03 Identity (accounts, sessions, first-run setup, pairing codes) | Done | 43, 45, 47, 49, 50, 57 |
| S04 Groups (create, invitations, Group Admins, archive and delete, leave and remove, suspension) | Done | 58 to 63 |
| S05 Policy (catalog and presets, preset revisions, Server Admin elevation, audience and sharing rules) | Done | 68 to 71 |
| Optional authenticator-app (TOTP) second factor (follow-up to S05, issue 73) | Done | see the PR for issue 73 |
| S06 Recovery (records and conflicts, recycle bin and versions, retention and purge, sealed backup and clean restore) | Done | 79 to 82 |
| S07 Delivery core (settings catalog, outbox, modes and quiet hours, SSE, Web Push) | Done | 89 to 92, 93 |
| S08 Client base | Approved by Taylor 21 December 2026, in progress (issue 95): task 1 serving the web app from the server image (PR 102) done; task 2 web sign-in and first-run setup (PR 103) done; task 3 web groups and switcher (PR 104) done; task 4 change feed and live hints (PR 105) done; task 5 offline outbox (PR 106) done; task 6 Android sign-in and group switch logic (this PR, screens wait for S09); task 5 offline outbox (issue 100) in review; task 6 (issue 101: Android) not started | |
| S09 Design system | Approved by Taylor 21 December 2026, in progress (issue 108): task 1 design tokens (PR 114) done; task 2 web components (PR 115) done; task 3 web shell on the design system (PR 116) done; task 4 Android tokens done with task 1; task 5 accessibility checks (this PR) | Taylor's review of the proposed token values; S10 needs a go-ahead |
| S11 Tasks core | Approved by Taylor 21 December 2026, built (issue 134): task 1 tasks area, record and server service (PR 143) done; task 2 tasks API (PR 144); task 3 prerequisites (PR 146); task 4 checklists and conversion (PR 148); task 5 web Tasks screen (PR 150); task 6 Home tile and checks; S11 built for the web; Android Tasks screen done under S09A task 3; Android Calendar screens and the date chooser under S09A task 4; Android join-by-invitation under S09A task 5; Android Convert and the My tasks tile under S09A task 6; Android People card and the approval notice under S09A task 7 | S12, S13 follow-ups, Android screens |
| S10 Home | Approved by Taylor 21 December 2026, built (issue 119): task 1 tile catalog (PR 126) done; task 2 grid engine (PR 127) done; task 3 saved layouts on the server (PR 128) done; task 4 web Home (PR 129) done; task 5 starter templates and managed Home (PR 130) done; task 6 simulator and UI-02 checks (this PR) | S11 needs Taylor's go-ahead |
| S14 Chores family | Started 21 December 2026 on the coordinator's reading of Taylor's "the associated features alongside them" as the go-ahead, not yet confirmed by Taylor (issue 154): task 1 chore definitions, occurrences and completion (PR 165) done; task 2 rotation, weights, absences, substitutes and previews (PR 167) done; task 3 open chores, claims, bonus and fall-back (PR 169) done; task 4 rewards ledger, catalog and redemptions (PR 172) done; task 5 habits and deductions (PR 174) done; task 6 chore trades (PR 175) done; task 8 seasonal chores and the fairness view (this PR); task 7 web screens in progress (issue 161): web navigation (PR 179), the Chores screen (PR 186) and the Stars view (PR 187), habits and fairness screens (this PR) done; the chores Home tile and Android screens remain | Taylor to confirm or stop |
| S13 Recurrence | Approved by Taylor 21 December 2026, done (issue 133): task 1 RRULE engine in named time zones (PR 142) done; task 2 job table, leases, catch-up and the scheduler loop (PR 145) done; task 3 TIME-01 simulations through the engine (this PR). Nothing uses the engine yet: chores (S14), routines (S15), tools (S16) and calendar (S17) register handlers | |
| S17 Calendar | Approved by Taylor 21 December 2026 (issue 151; the go-ahead came through the project coordinator from Taylor's build-order message): task 1 calendars, events, exceptions and splits on the server (PR 152) done; task 2 API, contract and layer preferences, migration 0027 (PR 163) done; task 3 web calendar screens and the event colour tokens (PR 166) done; task 4 per-calendar sharing at View, Contribute, Edit and Manage, with a Sharing dialog, migration 0030 (PR 168) done; task 5 invitations and RSVP, migration 0033 (PR 170) done; task 6 reminders on the job engine, migration 0035 (PR 173) done; task 7 .ics download and private feed links, migration 0039 (PR 177) done; task 8 outside calendars by link, migration 0041 (PR 183) done; task 9 changed dates and a chosen zone for outside calendars, migration 0042 (PR 189) done; task 10 two-way CalDAV with app passwords, migration 0043 (this PR); next: guest event pages (06R); next: two-way CalDAV with app passwords, guest event pages (06R) | |
| Joining a group (follow-up to S04, spec 06B) | A second person can get an account and join: invite link from the web People card, Join screen, `POST /v1/invitations/join`, role change per member; an invitation can set the starting role and require admin approval (migration 0041). QR picture and Android screens still to come | Android thread Android: event invitations and answers in the event editor (S09A-T8). |
| S23 Profiles | Started 22 December 2026 on the go-ahead that came through the project coordinator from Taylor's "continue with whatever is next" message (issue to be opened with the first pull request): task 1 profile cards and sections on the server, API and capability area (PR 194) done; task 2 web Profiles card under Groups (this PR); next: Care Cards, pets, contacts, photos | Taylor to confirm or stop; `profiles` preset values are Proposed |
| S35 Operations | Started 22 December 2026 on Taylor's "continue with whatever is next" (go-ahead came through the project coordinator, not yet noted on an issue): task 1 home install guide (`docs/Install.md`), daily backups, recovery kit by command line, restore from standard input, `release-outbound` and the restore drill script (PR 190); task 2 the install guide's Docker steps run in CI (PR 195); task 3 recovery kit step in web setup (this PR). Next: Android kit step, admin console, backup destinations, published image, TrueNAS, remote access guide | |
| S15 Routines | Started 22 December 2026 on Taylor's "continue with whatever is next" (issue 197): task 1 server: routine bank with steps and pictures, scheduled and manual runs, end rules, one-time launches, carryover and missed marks, help and extra-time requests, API and contract (migration 0044, PR 199) done; task 2 web Routines screen and New routine dialog (this PR) done. Conditions that need places, picture timers and the Done for today celebration are not built | |
| S16 Tools shell | Started 22 December 2026 on Taylor's "continue with whatever is next" (issue 207): task 1 tools shell: per-group enablement, hidden shortcuts, API and a web Tools card (migration 0047, this PR). Timers and stopwatches, Timelines and Wake Up Clock follow | |
| S12, S18 to S34, S36, S37 | not started | |
| S12, S15, S16, S18 to S22, S24 to S34, S36, S37 | not started | |

Nothing is released. The only server is the test build; no end user can install it yet.

## Can it be tried yet?

Partly. A home install is described in [`Install.md`](Install.md), with backup and a tried restore. The container serves the web app, and in a browser you can already do first-run setup and sign in and out (S08 task 2). A Group Admin can now invite a second person with a link; they create their own account and join, and the admin sets their role. You can also see your groups, create one and switch between them (S08 task 3). There is still nothing to do inside a group. The Android app now has the same screens (server address, setup, sign in, groups, Appearance, Home display); the `android` CI job uploads a debug APK (`famlogic-foss-debug-apk`) and the screenshots as run artifacts, and it has not yet been run on a real phone. To try it then: `FAMLOGIC_SETUP_PASSWORD=<12 or more characters> docker compose -f deploy/docker-compose.yml up --build`, then open `http://localhost:8090`. There is nothing for a family to use day to day (no calendar, tasks or messages) until the module slices from S11 on; S08 to S10 give the app shell, design system and Home. Taylor asked for screenshots where relevant and a short "how close are we" note in each update.

## What to do next

1. Check that `main` is green (the `ci` workflow) and read open issues labelled `owner-question`.
2. A slice may start only after Taylor's go-ahead, noted on its first issue as "Approved by Taylor, <date>". S11 and later are drafts waiting for that. Do not start one without it.
3. Split the approved slice into task issues (labels `slice`, `agent:claude`, `milestone:M1`, `status:ready`), build one task per branch and pull request, merge each when all `ci` jobs pass, then update this file and `Decisions.md`.

## What exists in the server (`server/internal`)

`config`, `datadir`, `store` (SQLite), `migrate` (forward-only SQL, migrations 0001 to 0044 (0047 is tools, reserved by this slice because 0045 and 0046 are claimed by open pull requests; 0044 is routines; 0041 is calendar sources, 0042 is the source zone, 0043 is app passwords; 0028, 0029 and 0031 are chores, 0030 is record shares, 0033 is calendar invitations, 0034 is rewards, 0035 is calendar reminders, 0036 is habits, 0037 is chore trades, 0038 is seasons and fairness, 0039 is calendar feeds, 0040 is invitation role and approval; 0032 is skipped on purpose and stays unused, because the migrator only applies versions above a database's highest); **next free number is 0045. Check `main` and open pull requests before using one**), `journal`, `crypto` (S02), `identity` (accounts, sessions, setup, pairing, elevation and audit), `groups` (groups, invitations, admins, closing, leaving, suspension), `routines` (S15: routine bank, runs, help requests), `rewards` (S14: star ledger, catalog, redemptions), `calendar` (S17: calendars, events, occurrences), `profiles` (S23: cards and sections), `jobs` (S13: RRULE engine, durable job table, leases, catch-up), `policy` (catalog, presets, overrides, `Decide`, audience, sharing and history rules), `api` (handlers for `contracts/openapi.yaml`). Clients: only skeletons (`web/`, `android/`, `pebble/`).

## Priorities and order (Taylor, 21 December 2026)

- Roles are only preset combinations of settings; everything is configurable. The master specification is meant to answer most questions: read it first and ask Taylor only when it does not.
- Strong, stable foundations first; go carefully, and prefer getting it right over getting it fast.
- Design and behaviour stay consistent across web, Android, TV and Pebble: use the shared tokens, components and contracts, and never restyle one client on its own.
- Rough order: S11 tasks, then S13 recurrence and S17 calendar with the features beside them (S14 chores, S15 routines, S16 tools), then the Android screens (a slice still to be proposed). Chat (S18), Budget (S28) and Health (S29) are lower priority. If the foundations call for another order, change it and record why in `Decisions.md`.

## Open items for the owner

- S11 and later slices need a go-ahead before they start.
- The preset matrix is approved but can still be edited at any time.
- GRP-02 follow-ups that wait on other slices: moving a leaver's private records to a Personal Archive (02P), member notification on deletion, Server Admin intervention in an inaccessible group.
- ISO-01, ADM-02, ADM-03, AUD-01 to AUD-03, GRP-01, QA-GROUPS and GRP-02 are not marked passed: they need records and clients that do not exist yet.

## Working notes a new session needs

- **Local checks:** server `cd server && go vet ./... && go test -race ./...`; contracts `tools/contracts/check.sh` (lint, regenerate, fail if generated code differs; needs pnpm and Node); web uses **pnpm** (npm crashes on the peer dependencies). Android and Pebble builds run in CI. To build Android locally install the Android SDK (platform 35, build-tools 35.0.0) and set `ANDROID_HOME`; `cd android && gradle :feature:testDebugUnitTest` then draws every screen on the JVM and writes pictures to `android/feature/build/screenshots` (no emulator needed).
- **Contracts first:** change `contracts/openapi.yaml` or `capabilities.yaml`, run `tools/contracts/generate.sh`, commit the generated files (`server/internal/api/api.gen.go`, `web/src/api/schema.gen.ts`, `server/internal/policy/catalog.gen.json`). Never hand-edit them.
- **Migrations:** another branch may have taken the next number. Merge `main` and look at `server/internal/migrate/sql` right before opening a pull request. A clash stops the server starting.
- **Every pull request:** fills the template, adds a review record line to the spec (§3 Review records), uses made-up Cedar and Lake people only, and ends commits with `Agent: Claude Code`.
- **Merging:** `gh api -X PUT repos/<owner>/<repo>/pulls/N/merge -f merge_method=merge` once all CI jobs are green. Do not change the "Protect Main" ruleset.
- **Proposed values:** anything marked Proposed in the spec is an engineering default Taylor has not individually approved (for example the 7-day invitation lifetime, the 15-minute elevation idle time). Say so in the pull request when you rely on one.

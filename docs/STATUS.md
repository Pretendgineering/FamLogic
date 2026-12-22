# Build status

This is where the build stands, kept in the repository so a new session or agent can pick up with no chat history. Update it in the same pull request as any change to the facts below, and merge `main` first so two edits don't collide. Decisions with dates are in [`Decisions.md`](Decisions.md); the plan is spec [§12.9](FamLogic-Rebuild.md#slices); rules are in [`../AGENTS.md`](../AGENTS.md) and [`agents/Workflow.md`](agents/Workflow.md). If this file and GitHub disagree, GitHub issues and `main` win; fix this file.

## Where we are

See [`docs/status/`](status/): one file per slice, each holding that slice's single table row (columns: slice, state, pull requests). Edit your own slice's file in your pull request. Do not edit this page for slice progress, so two slices never conflict here. To read the whole table:

```sh
tools/docs/status.sh
```

A new slice adds a new file named `Snn-short-name.md` (alphabetical order is the table's order). `zz-not-started.md` lists the slices nobody has begun; remove a slice from it when you start that slice.


Nothing is released. The only server is the test build; no end user can install it yet.

## Can it be tried yet?

Partly. A home install is described in [`Install.md`](Install.md), with backup and a tried restore. The container serves the web app, and in a browser you can already do first-run setup and sign in and out (S08 task 2). A Group Admin can now invite a second person with a link; they create their own account and join, and the admin sets their role. You can also see your groups, create one and switch between them (S08 task 3). There is still nothing to do inside a group. The Android app now has the same screens (server address, setup, sign in, groups, Appearance, Home display); the `android` CI job uploads a debug APK (`famlogic-foss-debug-apk`) and the screenshots as run artifacts, and it has not yet been run on a real phone. To try it then: `FAMLOGIC_SETUP_PASSWORD=<12 or more characters> docker compose -f deploy/docker-compose.yml up --build`, then open `http://localhost:8090`. There is nothing for a family to use day to day (no calendar, tasks or messages) until the module slices from S11 on; S08 to S10 give the app shell, design system and Home. Taylor asked for screenshots where relevant and a short "how close are we" note in each update.

## What to do next

1. Check that `main` is green (the `ci` workflow) and read open issues labelled `owner-question`.
2. A slice may start only after Taylor's go-ahead, noted on its first issue as "Approved by Taylor, <date>". S11 and later are drafts waiting for that. Do not start one without it.
3. Split the approved slice into task issues (labels `slice`, `agent:claude`, `milestone:M1`, `status:ready`), build one task per branch and pull request, merge each when all `ci` jobs pass, then update this file and `Decisions.md`.

## What exists in the server (`server/internal`)

`config`, `datadir`, `store` (SQLite), `migrate` (forward-only SQL, the files in `server/internal/migrate/sql` are the list, and 0032 is skipped on purpose and stays unused, because the migrator only applies versions above a database's highest); **the next free number is the one after the highest file in `server/internal/migrate/sql`; check open pull requests for a claimed number before using one**), `journal`, `crypto` (S02), `identity` (accounts, sessions, setup, pairing, elevation and audit), `groups` (groups, invitations, admins, closing, leaving, suspension), `routines` (S15: routine bank, runs, help requests), `rewards` (S14: star ledger, catalog, redemptions), `calendar` (S17: calendars, events, occurrences), `profiles` (S23: cards and sections), `jobs` (S13: RRULE engine, durable job table, leases, catch-up), `policy` (catalog, presets, overrides, `Decide`, audience, sharing and history rules), `api` (handlers for `contracts/openapi.yaml`). Clients: only skeletons (`web/`, `android/`, `pebble/`).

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
- **Contracts first:** change `contracts/openapi.yaml` or the capability catalog in `contracts/capabilities/`, run `tools/contracts/generate.sh`, commit the generated files (`server/internal/api/api.gen.go`, `web/src/api/schema.gen.ts`, `server/internal/policy/catalog.gen.json`). Never hand-edit them.
- **Migrations:** another branch may have taken the next number. Merge `main` and look at `server/internal/migrate/sql` right before opening a pull request. A clash stops the server starting.
- **Every pull request:** fills the template, adds a review record line to the spec (§3 Review records), uses made-up Cedar and Lake people only, and ends commits with `Agent: Claude Code`.
- **Merging:** `gh api -X PUT repos/<owner>/<repo>/pulls/N/merge -f merge_method=merge` once all CI jobs are green. Do not change the "Protect Main" ruleset.
- **Proposed values:** anything marked Proposed in the spec is an engineering default Taylor has not individually approved (for example the 7-day invitation lifetime, the 15-minute elevation idle time). Say so in the pull request when you rely on one.

# 5. Plan of attack, and what the owner may be missing

> **Names.** "FamLogic" means the original app, this repository (`Pretendgineering/FamLogic`). "FamLogic Rebuild" means the clean rebuild, `Pretendgineering/famlogic-rebuild`, kept as read-only reference. Below, "the prototype" means FamLogic and "the rebuild" means FamLogic Rebuild.

Marks: **[T]** the owner said it; **[proposal]** mine. Read writeups 1 to 4 first.

## Rules for the work (agreed with the owner 30 Dec 22:54)
- **One piece of work at a time**, a version the owner can try after each, so progress is visible and usage stays predictable. No parallel threads fanning out.
- **Accounts and the module base go in first**, then modules move over one at a time.
- **Safe upgrade = backup first, then a plain migration.** The family uses the prototype lightly; losing data would not be a disaster. If keeping old data complicates the design, choose the cleaner design and say what is lost.
- **An automatic check that FamLogic works with each module off** (writeup 2, section D) lands before many modules are converted.
- Everything stays configurable; the prototype's standing preferences in its `CLAUDE.md` still apply (drag to rearrange, pointer events, no animated hints, plain copy, made-up families in tests, server enforces every permission).

## Where the new session runs [proposal]
A cloud session on `Pretendgineering/FamLogic` only, starting from the repo's own `CLAUDE.md` and these writeups (`docs/handoff/`). Rebuild-only rules (slice IDs, rebuild merge tooling, "never build in the prototype") do not apply there.

## Small steps, each leaves the prototype working and releasable [proposal]
Each step = one PR, tests green, one version the owner can install. Stop and report after each.

0. **Housekeeping (no behaviour change)**: confirm CI passes on the prototype (`.github/workflows/server.yml` and `android.yml` exist; ~112 Go test files); take a baseline backup of the owner's server; write down the current version (0.99.20). (The handoff docs are already in `docs/handoff/`.)
1. **Policy core, unused**: `policy.go`, catalog for the existing modules, `Decide` with tests (writeup 1, C1). Nothing calls it yet.
2. **Presets on every member + migration** (built 31 Dec 2026; writeup 1, section G): `Preset`, `Overrides`, mapping table (C2), one-time migration after automatic backup; effective access before = after, proven by a test over fixtures. Console shows each person's preset (read-only).
3. **Module registry + gate** (built 31 Dec 2026; writeup 2, section G): manifest struct, registry from `allModules`, features list built from it, gate middleware; fix the Map and Screen time gaps (writeup 2, E1-E2). Add the registry lint test.
4. **Off-matrix and round-trip tests in CI** (writeup 2, section D), then fix what they find. Moved ahead of converting more modules, so every later conversion is tested against "each module off". **Built 31 Dec 2026** (writeup 2, section H).
5. **Route modules through `Decide`**: Chores first (kid levels become overrides), then To-dos and Routines (Tasks parts), Calendar, Chat (with the supervision decision), Meals, Profiles and the rest, one module per version. Delete the old `role() ==` checks as each goes. **Moved so far: Chores, Routines, To-dos, Calendar, Meals, Profiles, Home Care, Maintenance, Vehicles and Fuel, Meetings, Progress Tracker, Budget, Weather Alerts, Family Display, Screen Time, Steward, AI & API keys, the feed and the board, Map, Chat: every module** (writeup 1, section H).
6. **Console: presets and overrides UI** (the "What can they do?" view with exceptions is built, 0.104.0; the Friend preset is built, 0.105.0; custom presets are built, server only; Admin Mode with a password is built, 0.106.0; several main admins are built, server only; the step is done): "What can Sam do?" preview, Inherit/Allow/Deny per area, preset picker, custom presets, Friend preset. Plus admin mode and server-admin flag (C4).
7. **Launcher setup and device fixes** (writeup 3; built, 0.107.0, except the real-device checks, which need the owner's tablet and TV): the mode picker before sign-in, "This device" card at the top of Settings, rotation rule per mode with tests, then real-device checks on a tablet and a TV (the bug cannot be proven without hardware).
8. **Scheduler for module jobs; store sections** (writeup 2, E3-E4; done, server only), converting the 11 tickers.
9. **Carry-over features**, ordered by value over risk (writeup 4, section D): Snooze (done, 0.108.0), digest (the morning summary, 0.110.0), undo bar (done, 0.109.0), task dependencies (done, 0.111.0), checklist resets (done, 0.112.0), away and day profiles, chat pins/edits/scheduled/polls, then Budget and Health (currently placeholders), Trips, Cameras, closed-app alerts, app updates from the server.
10. **Packages**: move small modules into `server/mod/<id>` importing only core (writeup 2, C5), smallest first.
Steps 1-4 are the foundation; do not start step 9 before step 5 is done for the modules it touches.

## Things the owner may be missing [proposal unless stated]
1. **The repo and name.** Done on 31 December 2026: the rebuild became `Pretendgineering/famlogic-rebuild` and this repository took the name `Pretendgineering/FamLogic` back. Links in the apps, server and docs use the new name; the container image (`ghcr.io/pretendgineering/famlogic`) and the Go module path did not change. GitHub sends old `famlogic-prototype` links here for as long as no new repository takes that name.
2. **Installed apps.** the owner's phone/tablet/TV may have rebuild alphas (ids ending `.dev`) and prototype builds side by side. They don't clash, but remove the `.dev` ones when done. The rebuild's server image is `ghcr.io/pretendgineering/famlogic-v1` on another port; the prototype's is `famlogic`. Stop the rebuild server when no longer needed so it isn't mistaken for the real one.
3. **Rebuild work in flight.** The rebuild's builders were stopped on 30 Dec with pull requests still open. Decide whether to close them or leave them as reference; do not merge. Everything in the rebuild's `docs/` stays readable.
4. **Usage and safety of one big change.** Accounts touch every handler. The gate and `Decide` approach lets each module convert separately; keep each step shippable. Keep the old and new checks side by side (computed both ways in a test) until a module is fully converted.
5. **Data model limit.** The prototype keeps everything in one JSON file under one mutex plus Markdown. That is fine for a family, but module sections (writeup 2) are the first step toward separable data; switching to a database is a separate decision, not needed for this plan.
6. **Security items the rebuild had and the prototype lacks**: audit log, server-enforced module gate everywhere, encryption at rest, Server Admin elevation, TOTP, guardian-scoped rules. Pick which matter; the audit log and the gate are cheap and high value, encryption is not.
7. **Real-device proof.** Neither repo has proven launcher/rotation/screen-time/alerts on a real phone. Use the rebuild's `docs/RealPhoneChecks.md` as the checklist and do a check after each launcher step.
8. **Licence and secrets.** AGPLv3 in both; signing key and `FAMLOGIC_KEY*` secrets live in GitHub on the prototype repo's side (rebuild notes say signing secrets were not given to the rebuild). Releases still need a yes from the owner each time.
9. **Test data.** Use made-up families only (the rebuild's Cedar and Lake fixtures are a good pattern); never put the owner's real family data in tests or docs.
10. **Cost control.** The big-ticket items are the Android catch-up (the rebuild's web is ahead of its Android) and any model-provider features. Do web/server first, Android per feature after, like the rebuild's own gap list.

## What this handoff does not contain
Item-by-item QA checks (the rebuild's master specification has about 177 scored items), screenshots of the rebuild and its stopped pull requests. All live in the rebuild repository.

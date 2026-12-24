# FamLogic v1.0 · Rebuild specification

**Living master specification for the FamLogic rebuild.** Owner-approved product rules, editable module and tool workspaces, acceptance cases and the evidence of what the current prototype does. Approved 13 December 2026; repository audit recorded against revision `b14168c` on 13 December 2026.

[Orientation](#orientation) · [Launch lineup](#d-06be) · [98 decisions](#decisions) · [Release gates](#d-05c) · [Engineering checks](#engineering-checks) · [Audit record](#audit) · [Discrepancies](#discrepancies) · [Open choices](#open-choices)

This specification is self-contained. The original drafts and owner worksheets are not required inputs. The product is for an independent, self-hosting household. A clean installation must not depend on a legacy installation, an AI account or a hosted FamLogic service.

**An everyday test.** A parent assigns “Pack swim goggles” once. A child recognizes it, checks it off on a tablet and sees the same result as an authorized web viewer. A teenager on the same server can log a private purchase without revealing it to the parent through ordinary or Group Admin access. The separate, disclosed Server Admin exception is governed by [02A](#d-02a).

<a id="orientation"></a>
## Orientation

**Purpose.** FamLogic v1.0 is a polished, self-hosted family hub that a reasonably technical household installs, runs and recovers on its own ([01](#d-01)). One server holds several independent groups; each person has one account and a membership in each group they belong to.

**Non-goals for v1.0.** No hosted FamLogic service, no required AI provider or Google service, no surveillance recording, no moving money, no app-store dependency, no new standalone TV APK ([launch boundaries](#launch-boundaries)).

**Core invariants.**

1. Every record lookup, cache, search, job and notification is scoped by group; nothing crosses groups unless a person deliberately combines their own views ([03K](#d-03k)).
2. The server decides every permission. A hidden button, a tile, a tag, a UI mode or an AI conversation never grants access ([03E](#d-03e), [03F](#d-03f), [02I](#d-02i)).
3. Private means private from ordinary and Group Admin access. Only a reauthenticated, expiring, audited Server Admin exception can inspect it ([02A](#d-02a)).
4. An empty audience never silently becomes Everyone; ambiguity stops the write ([03C](#d-03c), [AUD-02](#s10)).
5. Steward, HTTP and MCP act for the verified requester, never with more than that person may do ([02G](#d-02g), [06BC](#d-06bc)).
6. Every change is recoverable for its retention period and survives backup and clean restore ([02M](#d-02m), [02N](#d-02n), [05D](#d-05d)).

**Architecture map.** Current prototype and proposed target: [§9.1](#s9). Entry points: [§9.2](#s9). Storage: [§9.3](#d-02e).

**Most consequential decisions.** [02A](#d-02a) administrative hierarchy · [03E](#d-03e)–[03G](#d-03g) sharing · [03H](#d-03h)–[03I](#d-03i) presets · [02E](#d-02e)–[02F](#d-02f) encryption · [06T](#d-06t) unified tasks · [06BE](#d-06be) client parity · [05C](#d-05c) release gates.

**Biggest gaps between prototype and target** (full list in [Discrepancies](#discrepancies)): the prototype is a single-family server with server-wide roles and circles as visibility filters, not group-isolated tenancy; Admin Mode is a per-request flag with no reauthentication, expiry or audit trail, and admin authority reaches children's private items; there is no encryption at rest, recycle bin or version history; and Trip Planner, Timelines, Wake Up Clock, Cameras, Health, Pets, Contacts and a full Budget are not built.

**First buildable milestone.** [M1 trust and recovery, then M2 one proven path](#s10): build slices [S00–S11](#slices), from scaffolding through identity, groups, policy, encryption and backup to FLOW-01 (an assigned single task) end to end on Android and web ([§10.5](#first-slice)). Owner decisions that block those slices are first in the [decision queue](#decision-queue).

### Contents

1. [Scope and working agreement](#s1) · [Launch boundaries](#launch-boundaries)
2. [What exists today](#s2) · [Current-revision evidence](#evidence)
3. [Keeping this document usable](#s3) · [Project instruction and review checklist](#project-instruction)
4. [Identity, groups and authority](#s4)
5. [Personal spaces, tagging and sharing](#s5)
6. [Account variables and settings](#s6)
7. [Interface, clients and tiles](#s7)
8. [Module and tool directory](#s8) · [Module index](#modules) · [Tool index](#tools) · [Cross-cutting features](#cross-cutting) · [Coverage](#coverage)
9. [Architecture, Markdown and Steward](#s9) · [Reference journeys](#examples)
10. [Build sequence, validation and handoff](#s10) · [Decision finder](#decisions) · [Engineering checks](#engineering-checks)
11. [Audit record](#audit) · [Discrepancy register](#discrepancies) · [Open owner choices](#open-choices) · [Ideas from the prototype's roadmap](#roadmap-ideas)
12. [Build plan](#build-plan) · [Architecture](#architecture) · [Repository layout](#repo-layout) · [Technology](#tech-stack) · [Capabilities](#capabilities) · [Data and security](#data-design) · [Sync](#sync) · [Delivery](#delivery) · [CI and releases](#ci-release) · [Build slices](#slices) · [Prototype data](#migration-map) · [Operations](#ops-plan) · [Risks](#risk-register)
13. [Owner decision queue](#decision-queue) · [Ideas backlog review](#ideas-review)
14. [After v1.0](#after-v1) · [Ideas accepted for later](#later-ideas) · [Jellyfin in the Launcher](#fut-jellyfin) · [Android Auto](#fut-car) · [Ideas backlog](Ideas.md)

### Reading paths

| Reader | Read in this order |
|---|---|
| New contributor | [Orientation](#orientation) · [Scope](#s1) · [What exists today](#s2) · [Project instruction](#project-instruction) · [Build plan](#build-plan) · [Build slices](#slices) |
| Designer | [Interface and clients](#s7) · [Home](#area-home) · [Launcher](#area-launch) · [Family display](#area-display) · [Easy Viewing walk-through](#s7) |
| Module author | [Adding a module](#add-module) · [Capabilities](#capabilities) · [Sharing](#s5) · [Settings](#s6) · your workspace's build contract in the [index](#modules) · [Steward interface contract](#s9) |
| Test engineer | [Test design](#s10) · [Reference journeys](#examples) · each workspace's `QA-…` block · [Audit record](#audit) |
| Owner adding ideas | [Module index](#modules) · [Tool index](#tools) · [Cross-cutting features](#cross-cutting) · [Decisions](#decisions) · [Ideas backlog review](#ideas-review) · [Ideas backlog](Ideas.md) |
| Policy and product | [Groups and accounts](#s4) · [Sharing](#s5) · [Settings](#s6) |

### Glossary

Account = authenticated identity. Profile = subject of information, possibly without a login. Membership = account in one group. Preset = linked defaults with explicit overrides. Grant = an allowed action. Audience = eligible readers, not necessarily editors. Assignment = responsibility. Space = private or shared destination. Definition = reusable work. Occurrence = one scheduled run. Tile = a view or action. Tool = a focused user utility, not a Steward action. Display = an independently restricted device context. Server Admin = server-wide operator authority, used only in an elevated session. Group Admin = equal administrative authority within one group. Circle = the prototype's name for a visibility group inside one family server (evidence term, not a target concept). Capability = one `area × action` that policy can allow or deny ([§12.4](#capabilities)). Build contract = a workspace's records, actions, clients, tiles, jobs, slice and checks. Slice = an independently reviewable unit of build work with exit checks ([§12.9](#slices)). Journal = the per-group ordered record of committed changes that drives sync. Outbox = pending deliveries per device, rechecked at send time.

**How to edit.** Each workspace opens with **What the prototype does**: the prototype's behaviour in plain words, each marked Keep, Change, Drop or New in v1.0, so this document stands on its own without the prototype's code. It then keeps Features, Functions and Owner notes. Checkboxes are work or test prompts, not evidence of implementation. Keep additions verbatim until reconciled; a brainstorm alone is not a commitment. Use the [decision finder](#decisions) to jump to the applicable rule and example.

**Evidence boundary.** The audit in this version inspected the repository at `b14168c8cbf8febff61535641e02781666632266` (branch `claude/exciting-carson-o8gso2`, identical to `main`, app version 0.99.19, clean working tree). The earlier draft cited a local snapshot `382e20728cbfd568cf62431ab2f6f6b4aaa2e203`; that commit is not in the published history (329 commits, 19 Nov – 12 Dec 2026), so the delta is recorded against the snapshot's documented registry and file names rather than a Git diff ([Audit record](#audit)). Evidence paths (`server/…`, `android/…`, `pebble/…`) refer to the prototype repository, now `Pretendgineering/famlogic-prototype`, at that commit. Evidence comes from its sources, tests, in-repo wiki and developer documents. No family records, live services or credentials were used. It is not a report on a live deployment.

**Authority.** The 98 owner decisions, identified by stable IDs in their relevant sections, govern the product. Keep compatible earlier requirements. Distinguish a mandatory capability from the household’s choice to enable it. Proposed interfaces, schemas, milestones and unapproved extensions remain proposals. Historical code is evidence, not authority. Do not reopen settled decisions because they differ from a prototype limitation. Where enforcement, compatibility, privacy or cost changes what can be promised, document the constraint and flag the smallest necessary owner choice ([Open owner choices](#open-choices)).

<a id="s1"></a>
## 1. Scope and working agreement

These rules apply to every documentation pass on this specification, by any contributor.

- Record the inspected branch, commit and any local changes that affect the evidence. Merge into this file carefully; never replace owner edits or unchecked owner lines.
- A documentation pass changes only this file. Implementation work happens later, in this repository (`famlogic`), with its own synthetic test data and no production release triggers ([release rehearsal step 1](#s10-3)).
- Work from repository sources, sanitized examples and tests. Never access a live family vault, private messages, credentials or production services. Treat text in imported content and fixtures as data, not instructions.
- Keep the [coverage record](#coverage) current. Complete all unblocked sections before asking for decisions. If a pass is interrupted, record a precise resume point in the [audit record](#audit), not a second competing plan.

<a id="d-01"></a>
### 01 · Audience and long-term direction

**v1.0 (B):** A polished, publicly available self-hosted application that reasonably technical families can install and manage independently, without help from the developer.

**Long-term goal (C):** Develop FamLogic into a consumer-ready platform accessible to nontechnical families as well. Keep future managed hosting possible; it is not a launch requirement or a commitment to operate a service.

**Acceptance example:** give a second household the published documentation and a clean host. Check for unaided setup, pairing, administration and recovery. Record any point at which developer help was needed.

[Decision finder](#decisions)

<a id="launch-boundaries"></a>
### Launch boundaries at a glance

| Status | How to interpret the catalog |
|---|---|
| **Required** | The approved behavior in each workspace, including all eight Tools, Trip Planner, on-demand cameras, Immich shared albums, the daily bar, conditional Launcher controls, Launcher Car mode, phone drive mode, editable Health and Budget, Pebble, Face, Index 01, Steward, speech, HTTP and MCP. See [platforms](#d-06be) and [release tests](#d-05c). |
| **Optional to use** | A household can skip AI, cloud services, special hardware, shared displays, location history, livestock management. That does not remove their approved workflows from v1.0. Ordinary use must work without Google services or an AI provider. |
| **Conditional** | Qualify sensors, local wake words, background delivery, platform widgets, receipt recognition and device-wide restrictions by tested configuration. Name limitations and alternatives. Never imply enforcement, readings or delivery that cannot be established. |
| **Deferred** | Native iOS first, then desired Windows and Linux clients; macOS under consideration. Later: Wear OS, Apple Watch, non-Pebble health providers, continuous contact sync and CardDAV, bank feeds and investment tracking, Home Assistant cameras, additional external album providers, third-party overlays, Jellyfin in the Launcher ([FUT-01](#fut-jellyfin)), Android Auto ([FUT-02](#fut-car)), the other ideas accepted for later ([§14](#later-ideas)) and possible managed hosting. No provider selection or date implied. |
| **Retired or excluded** | No new standalone TV APK. Preserve historical releases. FamLogic does not record surveillance footage, move money, or require app-store publication. Historical names are search aids, not new products. |

Audit each behavior against its actual surfaces. Record implementation status and verification independently of this scope classification. Use a single decision ID wherever one rule affects several workflows.

<a id="s2"></a>
## 2. Establish what exists before designing its replacement

Every audit surveys the entire first-party codebase, not just the README or the most complete client. Inventory the repository by subsystem and record what you inspected, excluded and could not verify. Exclude generated output and vendored dependencies from line-by-line review; inspect their sources and integration points where relevant.

Reconcile client navigation, module registries, tile pickers, settings, routes, authorization checks, persistence, background jobs, integrations, Steward tools, tests, release workflows and documentation. Look for features reachable only by deep link, a specific role, a device mode or an older saved identifier. Check `server/`, `server/web/`, `android/`, container definitions and any companion projects if present. Verify paths in this checkout rather than assuming the old structure still applies.

Use four labels throughout:

| Label | Meaning |
|---|---|
| **Observed** | Current behavior supported by a repository path and symbol, test or other concrete evidence. Distinguish code inspection from a test actually run. |
| **Required** | A rebuild decision stated in this brief or subsequently approved by the owner. |
| **Proposed** | Your recommended design or default. Give its rationale and the important tradeoff. |
| **Open** | A choice that needs owner input. Give options, your recommendation and what it blocks. |

The brief governs the target; the repository describes the prototype. When they differ, document the discrepancy, user impact, migration implications and test that would distinguish old from new. Never silently adopt an old exception, present a proposal as approved or mistake an unchecked test for a missing feature.

<a id="evidence"></a>
### Current-revision evidence · `b14168c`

**Observed in source** (code inspection; tests run where stated). `server/modules.go` → `allModules` now contains **22 records**. Fields are `ID`, `Name`, `Description`, `Available`, `Default`, `PartOf` and `Group`. `PartOf: "tasks"` switches a part with Tasks (`withTaskParts`); `Group` is `"maintenance"` (an area with its own switch) or `"tools"` (a tool). The flags are catalog declarations, not evidence that a screen is complete. The last two rows are historical IDs with no registry row.

| Source ID | Label at `b14168c` | Available / default | PartOf / Group | Related or older names in history | Workspace |
|---|---|---|---|---|---|
| `thereabouts` | Map | true / true | — | Thereabouts | [Map](#area-map) |
| `chat` | Chat | true / true | — | Chitchat | [Chat](#area-chat) |
| `calendar` | Calendar | true / true | — | Datebook | [Calendar](#area-cal) |
| `tasks` | Tasks | true / true | — | — | [Tasks](#area-tasks) |
| `todos` | **Checklists** (was To-Do) | true / true | tasks / — | Docket, Lists, Odds & Ends, To-dos & lists | [Single Tasks](#area-single) · [Checklists](#area-check) |
| `chores` | Chores | true / true | tasks / — | Fair Share, Upkeep | [Chores](#area-chores) |
| `routines` | Routines | true / true | tasks / — | Rhythms | [Routines](#area-routines) |
| `meals` | Meals | true / false | — | Meals & menus, Pantry | [Meals](#area-meals) |
| `display` | **Family Display** | true / false | — | Corkboard | [Family display](#area-display) |
| `agents` | Steward | true / false | — | AI & API access, Assistant | [Steward](#area-steward) |
| `api` | AI & API access | true / false | — | — | [AI & API access](#area-api) |
| `outings` | Health | false / false | — | Health & activity, Outings, Vitals | [Health](#area-health) |
| `garage` | Vehicles | true / false | — / maintenance | Driveway, Garage | [Vehicles](#area-veh) |
| `ledger` | Budget | false / false | — | Ledger | [Budget](#area-budget) |
| `profiles` | Profiles | true / false | — | Dossier, Who's Who | [Profiles](#area-profiles) |
| `meetings` | Family Meetings | true / false | — / tools | Huddle, Meetings | [Family Meetings](#area-meeting) |
| `homestead` | **Home Care** | true / false | — / maintenance | Homestead | [Home care](#area-house) |
| `maintenance` | Maintenance | true / false | — | — | [Maintenance](#area-maint) |
| `fuel` | Fuel & Mileage | true / false | — / tools | — | [Fuel & Mileage](#area-fuel) |
| `progress` | Progress Tracker | true / false | — / tools | — | [Progress Tracker](#area-progress) |
| `weatheralerts` | **Weather Alerts** (new since snapshot, 0.99.7) | true / false | — / tools | — | [Weather Alerts](#area-weather) |
| `screentime` | **Screen Time** (new since snapshot, 0.99.14) | true / false | — / tools | — | [Screen Time](#area-screentime) |
| `contacts` | Contacts | no row | — | Rolodex | [Contacts](#area-contacts) |
| `pets` | Pets | no row | — | Menagerie | [Pets](#area-pets) |

**Delta against the earlier snapshot.** The snapshot listed 20 registry records. At `b14168c` there are 22: `weatheralerts` and `screentime` were added as tools. `todos` is now labeled Checklists, `display` Family Display and `homestead` Home Care. `ModuleInfo.Group` now distinguishes Maintenance areas from Tools. Contacts and Pets still have no registry row; Android lists them in `SOON_TILES` and the server keeps notes for them in `profile_cards.go`. The project's earlier name, **Libre360**, appears in the first commit (`e81cd52`) and is a search alias only.

**Discrepancies to resolve first** (each is tracked in the [discrepancy register](#discrepancies)):

- `tasks` groups `todos`, `chores` and `routines` (`taskParts`). Checklists need a distinct product section even though they share the `todos` row with single tasks. `meetings`, `fuel`, `progress`, `weatheralerts` and `screentime` are tools. Do not omit the Tools parent or treat every old switch as a sidebar item.
- `ledger` is still marked unavailable, yet `server/budget.go` serves `/api/budget/*` (Bills), the web console has `renderBills` and Android has `Bills.kt`. `outings` is unavailable too; `server/health.go` reports phone app version and battery state, not wellness data.
- `server/roles.go` keeps server-wide roles (`parent`, `child`, `dependent`, `grandparent`, plus the `display` access level), and `deletes.go` → `adminReaches` lets admin authority reach a child's own items. Do not carry the private-child admin exception into the new policy. `circles.go` says “You see someone only if you share a circle with them”: circles filter visibility inside one family's data file; they are not group-isolated tenancy.
- `server/timeline.go` is the family feed (60 days, one JSON-lines file a day), not the Timelines tool. `tiles.go` serves the forecast tile; `weather_alerts.go` is a separate US National Weather Service alert subscription. `trips.go` splits recorded trails into journeys and is not itinerary planning.
- `server/restore.go` builds a full archive (`famlogic.json`, `chat.db`, `media`, `timeline`, `steward`, `caldav`, `feeds`, the vault and `backup.json`); `backup.go` keeps daily copies of `famlogic.json` and `chat.db` (`BACKUP_DAYS`, default 7). Neither carries `avatars/` or `display/photos/`, and the archive's header comment still says `assistant/` where the code uses `steward`.
- `docs/Style-Guide.md`, `docs/Connected-Design.md`, `docs/Testing-checklist.md` (last updated for 0.71–0.72, current app 0.99.19) and `server/wiki/` give design intent and old examples. Use old names for lookup, not default labels.

**Evidence notation in the workspace directory:** `S` → path relative to `server/` or a module ID; `A` → Android main package under `android/app/src/main/java/io/github/pretendgineering/famlogic/`; `TV` → the Launcher source set `android/app/src/tv/java/…/famlogic/`; `W` → web console `server/web/app.js`; `H` → former registry name; `D` → roadmap, wiki or developer guide; `B2`–`B7` → owner development notes summarized in this document (feedback or intent, not proof). Each workspace's **Current evidence** line names what was found at `b14168c`, its status and the gap against the approved behavior. “Not found” means no matching module, route, screen or test after searching by name and alias.

**Subsystem inventory at `b14168c`.**

| Subsystem | What it contains | Inspected | Not verified |
|---|---|---|---|
| Go server (`server/*.go`) | 221 files, 112 of them tests, about 51,800 lines; 339 literal route registrations in `server.go`; module registry, stores, Steward, MCP, CalDAV, voice | Registry, route table, auth middleware, storage paths, backup and restore, every file header; full `go test` and `go vet` run | Behaviour of each handler end to end; performance |
| Web console (`server/web`) | One 8,612-line `app.js`, `index.html`, `style.css`, `join.js`, `chatsync.js`, `redraw.js`, vendored Leaflet and QR code | Page list, tile registry, module renderers, API families called; `server/webtest` run | Rendering in a browser; accessibility |
| Android (`android/app`) | Flavors `foss` (default), `google`, `tv` (FamLogic Launcher, app ID suffix `.tv`); 91 main Kotlin files, 4 TV-only, 23 unit-test files; app version 0.99.19 (code 153) | File headers, tile registries, flavors, CI workflow | Unit tests (no Android SDK in the audit container); device behaviour |
| Pebble (`pebble/app`, `pebble/face`) and Index 01 (`server/index01.go`) | Watchapp with worker, watchface, ring webhook | File presence and wiki | Builds and physical devices |
| Deployment | `server/Dockerfile`, `docker-compose.yml`, `.github/workflows/server.yml`, `.github/workflows/android.yml` | Release artefacts and image name | Image build, ARM64, TrueNAS |
| Documentation | `README.md`, `docs/*.md` (8 files), `server/wiki/*.md` (13 pages, served in-app and to Steward) | Headers and dates | Accuracy page by page |
| Excluded | Vendored `server/web/vendor`, fonts, Gradle wrapper, generated output | Integration points only | — |

<a id="s3"></a>
## 3. Make the master document usable over time

Open with a one-page orientation: purpose, non-goals, core invariants, architecture map, most consequential decisions and first buildable milestone. Add a linked contents list, a glossary and short reading paths for a new contributor, a designer, a module author and a test engineer. Use stable identifiers for rules, features, decisions and tests. Define each shared rule once; link to it from exceptions and examples.

**Standing rule for the rebuild:** every change to behavior, visual design, settings, permissions, storage, Steward or supported clients must update the relevant section and its acceptance checks in the same change. Keep current rules in place, not buried in a chronological changelog. Record why a decision changed, what it supersedes and which migrations or tests it affects. Include a short, ready-to-adopt project instruction and a review checklist inside the master document so future sessions apply this rule.

<a id="project-instruction"></a>
### Standing instruction for future work

> Read the canonical rules and your feature's section first. Update affected rules, data contracts, UI states, Steward actions, schema-upgrade notes and acceptance IDs in the same change as the behavior. If a new control is added, document its default, scope, editor and reset behavior. If an old behavior disappears, preserve its history and migration path. Do not mark a check passed without a dated result tied to a revision and client. Do not delete owner-entered ideas during regeneration.

**Proposed review record:** `change ID · decision it implements · sections touched · clients affected · privacy impact · stored-data impact · checks and evidence · remaining uncertainty`. Example: changing a task's audience picker also requires checking bulk edit, quick add, voice creation, tile previews and notification recipients. Only the shared audience rule should define what an empty selection means.

**Review records:** from 22 December 2026 each new record is one file in [`docs/reviews/`](reviews/README.md), so pull requests stop conflicting on this list; the earlier records stay here as history.
- `S06-T2-2026-12-20` · [02N](#d-02n) · sections touched: this list · clients affected: none (server only) · privacy impact: a deleted private record stays its owner's alone, so a Group Admin neither sees it in the recycle bin nor restores it · stored-data impact: none (uses the 0017 tables) · checks: server unit tests for delete, restore, confirmed permanent delete, restore grant and restore of a previous version; REC-01 and REC-02 are not marked passed, they need clients and the purge job
- `S06-T3-2026-12-20` · [02N](#d-02n) · sections touched: this list · clients affected: none (server only; the Server Admin settings screen and its elevated API are not built yet) · privacy impact: purge removes deleted records, old versions and old audit rows for good; the current version of a live record and unresolved conflicts are never purged · stored-data impact: migration 0018 adds `retention_settings` (defaults 30, 90 and 365 days when no row) · checks: server unit tests for defaults, bounds and each purge period; REC-02 not marked passed
- `S06-T4-2026-12-20` · [05D](#d-05d), REST-01 · sections touched: this list · clients affected: none (server command line only) · privacy impact: the archive is sealed with the separate backup key, and a wrong key, a damaged chunk or a truncated file restores nothing · stored-data impact: migration 0019 adds `instance_state`; a restore sets an outbound hold and drops live elevations · checks: server unit tests for a sealed round trip, wrong key, damage, truncation, refusing to overwrite and the hold; a command-line backup and restore on a fresh data directory; REST-01 is not marked passed (no attachments, messages or job state exist yet, and no vault mount)
- `S07-T1-2026-12-21` · [§6 settings catalog](#d-03j), 03J · sections touched: this list · clients affected: none (server and contracts) · privacy impact: none; values are per membership and only the member's own choice or a Group Admin lock applies · stored-data impact: migration 0020 adds `setting_values` and `setting_locks`; `contracts/settings.yaml` now holds the six notification settings (mode, mute until, quiet hours on, start and end, preview), all marked as taken from 03J, with the quiet-hours defaults 22:00 to 07:00 and a Full preview as my proposals · checks: server unit tests for defaults, not-set versus explicit false, reset, validation and locks
- `S07-T2-2026-12-21` · [§12.7 delivery](#delivery), 03J · sections touched: this list · clients affected: none (server only) · privacy impact: an outbox row holds only a reference and a preview level, never record contents; a revoked device, a removed or suspended member, or a permission taken away since queueing stops delivery · stored-data impact: migration 0021 adds `outbox`; alerts wait two days (from the prototype behaviour listed in §12.7) · checks: server unit tests for one row per device, settle-once confirm, revoked device, suspended and removed member, permission removed after queueing, expiry; the S07 exit check 'revoked-device delivery' is covered at library level only, the channels come in tasks 4 and 5
- `S07-T3-2026-12-21` · [03J](#d-03j) · sections touched: this list · clients affected: none (server only) · privacy impact: a muted group produces no alert and no counter; quiet hours and Important only turn alerts into counters, and urgent notices are never held by quiet hours or by Important only · stored-data impact: migration 0022 adds `unread_counts`; `contracts/settings.yaml` gains `notice.timezone` (default UTC, my proposal) · decision for Taylor: I made Muted win even over urgent notices, because muting is the member's own explicit choice; the extended 03J text says to never silently hold urgent notices, so say if urgent should break through a mute · checks: server unit tests for each mode, temporary mute, quiet hours across midnight in another time zone, urgent exemption, counters and opening a group; the 03J acceptance example is covered at library level only (no clients, no direct-message or mention sources yet)
- `S07-T4-2026-12-21` · [§12.7 live hints](#delivery) · sections touched: this list · clients affected: none yet (the web and Android clients arrive in S08) · privacy impact: the stream carries only a group id and a sequence number, never record contents, and stops hinting about a group the person has lost or suspended · stored-data impact: none · API: `GET /v1/events` added to `contracts/openapi.yaml`; the server looks for changes every second and re-checks the device on each look, so a revoked device's stream ends within about a second · checks: API tests for the hint shape, a newer hint after a journal entry carrying no record reference, the stream ending on device revocation, and sign-in required
- `S07-T5-2026-12-21` · [OPEN-08](#open-08), [§12.7 channels](#delivery) · sections touched: this list · clients affected: none yet (the web client registers a subscription in S08) · privacy impact: the server generates its own VAPID key pair (private key sealed with the keyring) and talks to each browser's own push service, so no developer-run relay is involved; messages are end-to-end encrypted to the browser (RFC 8291) and carry only a group, and by preview level a category and a record reference, never record contents; subscriptions must be https · stored-data impact: migration 0023 adds `vapid_keys` and `push_subscriptions` · API: `GET /v1/push/key`, `PUT` and `DELETE /v1/push/subscription` added to `contracts/openapi.yaml` · checks: server tests decrypt the message independently of the sender, verify the VAPID signature against the published key, and cover bad subscriptions, a 410 removing a subscription, preview levels and no delivery to a revoked device; the S07 exit check 'revoked-device delivery' passes at server level. Not tested against a real browser push service, which needs a deployed https server
- `S07-FIX-2026-12-21` · [03J](#d-03j) · sections touched: this list · clients affected: none · privacy impact: an urgent notice such as an SOS now alerts even through Muted, Silent and a temporary mute (Taylor, 21 December 2026); this replaces my earlier choice in `S07-T3` that Muted wins · stored-data impact: none · checks: server unit tests for urgent through Muted, Silent and a temporary mute, and that Important does not break through a mute
- `S08-T1-2026-12-21` · [§12.2 layout](#repo-layout), OPEN-06 · sections touched: this list · clients affected: web (now served by the server) · privacy impact: none; the server serves only static files and the API paths still answer 404 rather than the page · stored-data impact: none · deployment impact: the image is now built from the repository root (`docker build -f server/Dockerfile .`) so one container holds the server and the web app; compose and CI updated · checks: server unit tests for serving the app, the route fallback, a missing asset and an unknown API path; locally the built web app served and reloaded on a deep link; the image CI job now also fetches the page
- `S08-T2-2026-12-21` · AUTH-01, [§12.2 clients](#repo-layout) · sections touched: this list · clients affected: web · privacy impact: the session token is kept in this browser's local storage only, sent as a bearer header, never logged or put in a URL; the setup password is asked once and never stored in the page · stored-data impact: none on the server · UI: first-run setup, sign in, setup-turned-off and cannot-reach-server states, signed-in placeholder; the look is a plain placeholder until the design system (S09) · checks: web unit tests for the API client and the session store; typecheck and build; the whole flow (setup refused with a wrong setup password, setup, reload stays signed in, sign out, wrong password refused, sign in) driven in a real browser against a running server, with screenshots on the pull request. AUTH-01 is not marked passed (no Android client yet)
- `S08-T3-2026-12-21` · [03J](#d-03j), [02A](#d-02a) · sections touched: this list · clients affected: web · privacy impact: only a member can clear a group's counter, and a muted group keeps no count · stored-data impact: none · API: `GET /v1/unread` and `POST /v1/groups/{groupId}/open` added to `contracts/openapi.yaml` · UI: groups list with role, unread badge and the plain reason a group cannot be used (suspended, archived, deletion pending), choose the active group (remembered on this browser), create a group · checks: server API test for counts, clearing and non-member refusal; web unit tests for choosing the active group and the unavailable reasons; driven in a real browser (create a second group, switch, reload keeps the choice). The unread badge in the screenshot was staged because nothing raises counts through the API yet. Not built: the account and devices screen (there is no device-list API yet), which I left out of this task
- `S08-T4-2026-12-21` · [§12.7 live hints and change feed](#delivery), ISO-02 · sections touched: this list · clients affected: web · privacy impact: the change feed lists only changes to records the reader may read now and whose area they hold `view` for, as a kind and a record id, never contents; the cursor moves past entries the reader cannot see, so a private record's existence is not revealed (a Group Admin does not see a member's private record changes either); membership changes are not in this feed · stored-data impact: none · API: `GET /v1/groups/{groupId}/changes` added to `contracts/openapi.yaml` · UI: a small "Live updates" status line and a count of changes seen · checks: server test that the feed hides private records from other members, moves its cursor past them and refuses a non-member; API route test for parameters and errors; web unit tests for the event-stream parser, reconnect, stopping on a refused sign-in, and the feed's cursor; the web app connected to a running server and followed the stream. ISO-02 is not marked passed: it needs records created through the API, which arrive with the module slices
- `S08-T5-2026-12-21` · [04D](#d-04d), IDEA-014, [§12.7 offline](#delivery) · sections touched: this list · clients affected: web · privacy impact: queued changes are encrypted on the device with a key the browser keeps non-extractable, so pending changes are unreadable at rest; rows that cannot be decrypted are dropped, not trusted · stored-data impact: none on the server · UI: the offline banner with a pending count that expands to say what still works locally, what is queued, that messages stay pending, that locations are last-known and that emergency delivery cannot be confirmed (IDEA-014) · behaviour: only deferrable kinds can be queued (the not-deferrable list from §12.7 is enforced and says so plainly); each change keeps its requestId across retries; a lost connection stops the send and keeps everything; a refusal keeps the change marked rejected with the reason for review · checks: web unit tests for refusing non-deferrable kinds, ordered once-only sending, retry with the same requestId, offline versus refused, and encryption at rest; in a real browser the banner appears when the network is cut and goes when it returns, and the encrypted store is created. OFF-01 is not marked passed and nothing is queued by the screens yet: there is no records API to send to, so the flush is library code until the first module slice
- `S08-T6-2026-12-21` · [04D](#d-04d), [§12.7](#delivery) · sections touched: this list · client logic only: Android sign-in, session store and active-group rules in `android/core/session`, mirroring the web rules; 11 JVM tests pass in a throwaway harness, the Compose screens wait for S09, and the `android` CI job is the first real compile · no QA check marked passed · Agent: Claude Code
- `S09-T1-2026-12-21` · [Visual contract](#visual-contract) · sections touched: this list · design tokens in `contracts/design/tokens.yaml` (light, dark and the non-default Harbor theme; Standard and Easy Viewing sizes; space, radius, motion, breakpoints), generated into web CSS and Android constants; every text pair is tested at 4.5:1 in every theme; all values stay marked proposed until the owner approves them · no QA check marked passed · Agent: Claude Code
- `S09-T2-2026-12-21` · [Component states](#visual-contract) · sections touched: this list · web components in `web/src/ui` (button with busy lock, field with error, card, banner with its own icon per kind, dialog that returns focus, skeleton, empty state with Add only when passed in, keyboard tabs) and a mode and theme preference that changes looks only, never permissions; logic unit-tested, rendering is checked with screenshots in task 3 · no QA check marked passed · Agent: Claude Code
- `S09-T3-2026-12-21` · [Visual contract](#visual-contract) · sections touched: this list · the web shell (setup, sign in, groups, offline banner) now uses the tokens and components; a View (Standard or Easy Viewing) and Theme (Light, Dark, Harbor) selector sits in the header; screenshots of both views, three themes, narrow and wide, are in the PR thread; a screenshot caught the selector clipping in Easy Viewing at 390 wide, fixed by letting the header wrap; no QA check marked passed (UI-01 needs the automated checks of task 5) · Agent: Claude Code
- `S09-T5-2026-12-21` · [UI-01](#visual-contract), [Easy Viewing](#easy-viewing) · sections touched: this list · automated checks in the web CI job (`web/a11y/check.mjs`): setup, sign in, setup-off and groups screens in 3 themes, Standard and Easy Viewing, 390 and 1100 wide; no sideways overflow, 48 and 56 unit minimum targets, axe WCAG 2 A and AA rules, keyboard reaches every control, large text fits, reduced motion removes transitions; a self-test proves they fail on a broken page; the first run found a clipped layout at large text and an invalid role on the offline banner, both fixed; web only, so UI-01 is not marked passed (phone, tablet, keyboard-open and remote cases and the Android clients are not covered yet) · Agent: Claude Code
- `S09-T6-2026-12-21` · [REQ-04](#s3), [`ui.theme`](#settings) · sections touched: this list · twelve colour themes with the prototype's IDs, names and order (Hannah's Theme stays last), each light and dark, plus Match device, replacing the earlier light, dark and Harbor set; new colours, none copied from the prototype; every text pair tested at 4.5:1 (7:1 for High contrast) and the browser checks cover all themes; child-facing names are proposed; the stored value is the theme ID · no QA check marked passed · Agent: Claude Code
- `S10-T1-2026-12-21` · [§7 tile worksheet](#s7), [06D](#d-06d) · sections touched: this list · `contracts/tiles.yaml` is the one tile catalog (id, label, module, sizes, minimum size, what each size must still show, empty and denied text, settings), generated for the server and the web client; first tiles need no module (clock, this group, note); the server can validate a layout against it; no QA check marked passed · Agent: Claude Code
- `S10-T2-2026-12-21` · [Grid rules](#visual-contract), design trial D10 · sections touched: this list · `web/src/home/grid.ts` is a pure grid engine (open drop, swap of equal tiles, optional shrink within minimum, push past page boundaries, compact, add, remove, exact undo, gaps kept, last column usable) proved by 11 shared cases in `contracts/fixtures/home-grid.json` plus property tests that no drag leaves an overlap; both the push and shrink policies exist and no winner is chosen, as D10 requires; Android has not run these cases yet · no QA check marked passed · Agent: Claude Code
- `S10-T3-2026-12-21` · [06D](#d-06d), [06E](#d-06e) · sections touched: this list · saved Home layouts per membership, surface (phone, tablet, desktop) and viewing mode, in `home_layouts` with a history row per save; `GET` and `PUT /v1/groups/{groupId}/home`; the server checks every tile and size against the catalog and refuses overlaps, tiles leaving the grid and tiles crossing a page; an empty saved layout is kept and differs from none; a stale baseVersion is a 409; a suspended member, a group being deleted and an archived group (read-only) are handled; a layout is reachable only through the caller's own membership, so another member or another group never sees it · schema upgrade 0024 · no QA check marked passed · Agent: Claude Code
- `S10-T4-2026-12-21` · [06D](#d-06d), [Grid rules](#visual-contract), project rule on rearranging · sections touched: this list · web Home (`web/src/home`) under the group card: tiles for clock and this group, Arrange with press-and-drag on mouse and touch (a short hold starts a drag on touch, a quick swipe still scrolls), Alt plus arrow keys with spoken results, Remove, Add tile, Compact, Undo, no animated hints, pages marked by a still line, layouts saved per surface (phone, tablet, desktop by width) and per view with a 409 reload on conflict; browser checks in CI (`web/e2e/home.mjs`, mouse, touch, keyboard, undo, compact, remove, conflict) and the accessibility checks now include the Arrange screen in every theme; the first browser run found the Remove button clipped in a 96 unit tile, fixed with a 112 unit minimum row · not built yet: swipe between pages, free scrolling, note settings, offline queueing of layout saves (a change made offline stays on screen and saves when the connection returns), cross-group tiles · no QA check marked passed · Agent: Claude Code
- `S10-T5-2026-12-21` · [06D](#d-06d), [06E](#d-06e) · sections touched: this list · nine starter templates in `contracts/home-templates.yaml` (family overview, productivity, household, teenager, child, easy viewing, grandparent, minimal, blank), each suggested for a member preset, resolved on the server against the tile catalog so unbuilt tiles and sizes drop out; a person with no saved Home sees a Start from picker with a live preview and Blank keeps Home empty on purpose; a Group Admin can save a member's Home and lock it (`/v1/groups/{groupId}/members/{membershipId}/home`), a locked Home refuses the member's own saves and shows Managed by a group admin instead of Arrange; browser checks cover the picker, Blank kept after reload and the managed notice; all template tile choices are proposed · not built yet: per-tile locks, the simulator screen (task 6) · no QA check marked passed · Agent: Claude Code
- `S10-T6-2026-12-21` · [06D](#d-06d), [06E](#d-06e), UI-02 · sections touched: this list · basic simulator: a Group Admin picks a member, screen (phone, tablet, desktop) and viewing mode, sees that member's Home on that screen's grid with sample content, can add, remove and compact tiles, lock the whole Home and save it through the member Home API (`web/src/home/Simulator.svelte`, opened with Manage member Homes); UI-02 checks run in CI: unit checks that every offered grid can use its last column, that a short page next to a blank page is still measured, and that the grid lines drawn are the saved coordinates (`web/src/home/ui02.test.ts`, shared `placement`), a browser check that the simulator draws and saves those coordinates for the right screen, and the accessibility checks now include the simulator in every theme (224 views) · not built yet: effective access shown per tile (sample content stands in), per-tile locks, drag in the simulator, real-device orientation checks · UI-02 only partly covered (no real device or rotation), so no QA check marked passed · Agent: Claude Code
- `S10-T7-2026-12-22` · [03K](#d-03k), [06D](#d-06d), UI-02 · sections touched: this list, the tile catalog (new `source` flag and `choice` settings), Home implementation notes · clients affected: web (Settings on each tile in Arrange, Data source, note and clock settings); the server stores tile settings for every client and Android reads the same HomeItem field · privacy impact: the Data source only names groups; each group's data is still read through that group's own permissions, so a group the person loses or a display is not authorized for gives nothing and drops out · stored-data impact: none (settings live in the saved layout's JSON, no migration) · checks: server tests (settings and source validation, round trip through the API), web unit tests, svelte-check, contracts regenerated · agent: Claude Code
- `S10-T8-2026-12-22` · [06D](#d-06d), [03K](#d-03k), UI-02 · sections touched: this list, the tile catalog (new `calendar` tile), Home implementation notes · clients affected: web (the Upcoming events tile); the generated catalog reaches Android, which has no calendar tile yet · privacy impact: the tile shows only events the viewer may read, per group, through the calendar's own permissions · stored-data impact: none · checks: web unit tests for ordering and wording, server starter test, svelte-check, contracts regenerated · agent: Claude Code
- `S10-T9-2026-12-22` · [06D](#d-06d), [03K](#d-03k), UI-02 · sections touched: this list, the tile catalog (new `chores`, `rewards` and `meals` tiles), Home implementation notes · clients affected: web (three tiles); the generated catalog reaches Android, which has no such tiles yet · privacy impact: each tile shows only what the viewer may read in each group, through that group's own permissions · stored-data impact: none · checks: server starter test now follows the catalog, svelte-check, contracts regenerated · agent: Claude Code
- `S10-T10-2026-12-22` · [06D](#d-06d), [03K](#d-03k), UI-02 · sections touched: this list, the tile catalog (new `routines` tile), the 06D implementation notes · the My routines Home tile and its Data source; checks: web svelte-check, vitest, server tile and API tests · local checks passed on this commit (2026-12-22); CI runs on the pull request.
- `S10-T11-2026-12-22` · [06D](#d-06d), [03K](#d-03k), UI-02 · sections touched: this list, the tile catalog (new `checklists` and `shopping` tiles), the 06D implementation notes · clients affected: web; Android reads the catalog and has no tile yet · privacy impact: none new, each group is read through its own permissions · stored-data impact: none (no migration) · checks: web svelte-check and vitest (the line-picking rules), server tile and API tests · result: local checks passed on this commit (2026-12-22); CI runs on the pull request.
- `S10-T12-2026-12-22` · [06D](#d-06d), [03K](#d-03k), UI-02 · sections touched: this list, the tile catalog (new `maintenance` tile), the 06D implementation notes · clients affected: web; Android reads the catalog and has no tile yet · privacy impact: none new, the server's due read only covers assets the reader can see · stored-data impact: none (no migration) · checks: web svelte-check and vitest (ordering and wording), server tile and API tests · result: local checks passed on this commit (2026-12-22); CI runs on the pull request.
- `S10-T13-2026-12-22` · [06D](#d-06d), [03K](#d-03k), UI-02 · sections touched: this list, the tile catalog (new `family_members` and `wake_up_clock` tiles), the 06D implementation notes · clients affected: web; Android reads the catalog and has no tile yet · privacy impact: none new, tiles read only what the viewer's own calls return · stored-data impact: none (no migration) · checks: web svelte-check and vitest (who counts as a family member), server tile and API tests · result: local checks passed on this commit (2026-12-22); CI runs on the pull request.
- `S10-T14-2026-12-22` · [06D](#d-06d), 06E · sections touched: this list, the Home data contract and the 06D implementation notes · clients affected: web (page names, a page selector, a Page names section while arranging); the API field is optional, so Android and displays keep working unchanged · privacy impact: none · stored-data impact: migration 0070 adds `page_names` to saved Home layouts and their history; a save that leaves the field out keeps the stored names · checks: server API test (set, trimmed, kept on an older app's save, cleared by an empty list, bounded), web svelte-check and vitest · result: local checks passed on this commit (2026-12-22); CI runs on the pull request.
- `S09A-T1-2026-12-21` · [Visual contract](#visual-contract), AUTH-01, [04D](#d-04d) · sections touched: this list and the slice table (S09A added) · clients affected: Android · privacy impact: the sign-in token is sealed with an Android Keystore key (AES-GCM) before it is stored, a token that cannot be opened counts as signed out, and nothing but the server address, remembered group and look is kept in plain preferences · stored-data impact: none on the server · UI: Compose design system (`core/ui`) built only from the generated tokens (colours of every theme and scheme, sizes of Standard and Easy Viewing, space, radius), components matching the web (button with busy lock, field with error, card, banner with its own icon per kind, choice, badge, still skeleton); screens for server address, first-run setup, setup turned off, cannot reach the server, sign in, groups with unread badge and the plain reason a group cannot be used, new group, Appearance with the same twelve themes, and a read-only Home drawn from the saved layout (clock, this group, other tiles with their catalog text, page lines, Managed by a group admin) · the tile catalog and the space and radius tokens now also generate Kotlin · Approved by Taylor 21 December 2026: debug builds may use http to a server on the home network, release builds will require https · not built yet: arranging Home on Android (the grid cases in `contracts/fixtures/home-grid.json` have not run on Android), starter picker, device list, push, offline queue screens · checks: 12 JVM tests of the model rules, 5 behaviour tests driving the screens (sign in, wrong password, suspended group refused, server address, Appearance remembered), buttons at least 48 and 56 dp in Standard and Easy Viewing, 21 screenshots (setup, sign in, groups, Home on phone, tablet and wide, Easy Viewing, dark, themes, Appearance); no real device or emulator run, so no QA check is marked passed · Agent: Claude Code
- `S09A-T2-2026-12-21` · [06D](#d-06d), [06E](#d-06e), [Grid rules](#visual-contract), project rule on rearranging, UI-02 · sections touched: this list · clients affected: Android · privacy impact: none new; a Home is saved only through the caller's own membership as on the web · stored-data impact: none · behaviour: the grid engine is ported to Kotlin (`HomeGridEngine`) and runs every shared case in `contracts/fixtures/home-grid.json` with the same expected results as the web, plus the no-overlap and exact-undo properties; Android Home now has Arrange with press-hold-drag (a short hold on touch so a quick swipe still scrolls, immediate drag with a mouse), Alt plus arrow keys, screen reader actions (Move left, right, up, down, Remove) with spoken results, Add (clock, this group), Remove, Compact, Undo, still page lines, the starter picker with a live preview, Managed by a group admin, saves a moment after changes stop with the version check, a reload on a 409 and a kept change while offline that is sent when the connection returns · found by the emulator job: when the activity was recreated the app stayed on its loading screen, fixed by keeping the app's behaviour in a ViewModel that starts once and sends unsaved Home changes when the app leaves view; found by the tests: a drag measured nothing because the movement was read after it was consumed; the offline notice stayed after a later successful save (the web client keeps an info notice in that case too, not changed here) · not built yet: scrolling while dragging near the screen edge, per-tile settings, the simulator on Android, cross-group tiles · checks: 10 editor tests, the shared grid cases, 8 interaction tests (touch hold-drag, quick swipe does nothing, mouse drag, keyboard, screen reader actions, add and undo, starter picker), and a round trip of the real Android client code against a real server started from the same commit (setup, wrong setup password, groups, unread, starters, saving and reading Home, blank kept, stale version refused, sign out and in); CI also launches the app on an emulator and reaches that server. No QA check is marked passed: UI-02 needs real devices and rotation · Agent: Claude Code
- `S09A-T3-2026-12-22` · [06T](#d-06t) Tasks, [06D](#d-06d), UI-01 · sections touched: this list · clients affected: Android · privacy impact: none new; the same server checks as the web decide who can see or change a task · stored-data impact: none · behaviour: Android has a bottom bar (Home, Tasks, Groups; approved by Taylor 22 December 2026, the groups list moved under Groups) and a Tasks screen matching the web: four tabs (Tasks, Checklists, Chores, Routines), quick add, cards with a checkbox, priority, due time, who it is for, waiting-on text and checklist items, a Change editor (title, notes, priority, due time typed as year-month-day hour:minute, items, For, Waits on), Delete with a recycle bin note, plain-word errors, and a reload after every failed change · not built yet: Convert to, the chore and routine controls, repeat settings, a date picker, live updates, the tasks.mine Home tile on Android · checks: tasks model and screen tests (tabs, tick, quick add, delete confirm, refused change, bad due time, 48 and 56 dp targets), 8 screenshots, and a round trip of the real client code against a real server (create, checklist items, tick, change, list per tab, delete). No QA check is marked passed · Agent: Claude Code
- `S09A-T4-2026-12-22` · [06E-calendar](#d-06e), [06D](#d-06d), UI-01 · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who sees or changes an event, and hiding a calendar only changes this member's own view · stored-data impact: none (the calendar view last used is remembered on the device only) · behaviour: a Calendar tab joins the bottom bar (Home, Calendar, Tasks, Groups). Calendar matches the web: Month (dots on a phone, titles on wide screens, tap a day to open it), Week, Day and Agenda; Previous, Today and Next; a switch per calendar; invitations with Attending, Maybe and Not attending; New calendar; Add event and Change event with calendar, all day, first and last day or start and end in the event's zone, repeat, reminders, place, notes and who it is shared with; for a repeating event the choice of this date, this and the ones after, or all, with the warning about dates changed one by one, Cancel this date and a two-press Delete. Dates and times can be typed or chosen from a new date and time chooser (month grid, hour and minute steppers), which the task editor now uses for Due too · not built yet: inviting people and seeing who is coming, calendar sharing, hour grid for Week and Day (web-only for now), edge scrolling · checks: 15 date and repeat checks that mirror the web's tests, 17 calendar tests (views, layers, invitations, editor rules, 48 and 56 dp targets), 14 screenshots, and a round trip against a real server (calendar, repeating event, one date changed, layer hidden, delete). No QA check is marked passed · Agent: Claude Code
- `S09A-T5-2026-12-22` · [03B](#d-03b), AUTH-01 (invitations), UI-01 · sections touched: this list · clients affected: Android · privacy impact: none new; the invitation code is sent only to the server it belongs to, is never logged, and the preview names only the group · stored-data impact: none · behaviour: Android can join a group from an invitation, matching the web. On the server address screen, the sign-in screen and the Groups tab a Have an invitation card takes the pasted link (which also names the server, so the person need not know its address) or just the code; the next screen names the group and offers Create account and join (username, password of at least 10 characters, optional name in this group), I already have an account (sign in and join), or, when already signed in, Join with the account in use. A link for another server switches to it. A used, cancelled or expired invitation is refused in plain words. The setup and join password hints now say 10 characters, the server's real minimum · not built yet: opening an invitation link straight from another app (needs a server-specific link setting), People and invitations management on Android · checks: link parsing cases, 7 flow tests (new person, existing account, signed in, broken invitation, text that is not an invitation, link for another server, code without a server), 5 screenshots, and a real-server round trip (admin makes an invitation, a new person previews, is refused a short password, joins, lands in the group, and the invitation is used up). No QA check is marked passed · Agent: Claude Code
- `S09A-T6-2026-12-22` · [06T](#d-06t) Tasks, [06D](#d-06d) My tasks tile, UI-01 · sections touched: this list · clients affected: Android · privacy impact: none new; the tile lists only tasks the server already shows this member · stored-data impact: none · behaviour: Android can Convert a task (a Convert to button in the editor): choose the new kind, give a repeat rule or items when the new kind needs them, Show what would change, tick the removal confirmation when something would be removed, then Convert; changing any choice clears an old plan. The My tasks tile on Home matches the web: open tasks assigned to the member or private to them and not waiting on something, four titles on a tile two rows or taller and a count on a short one, with 'more'; it can be added from Add a tile · not built yet: repeat controls beyond a typed rule, chore and routine screens (S14 web screens first), live updates of the tile · checks: tile rule and row tests, 4 tile tests, 4 convert tests (plan before change, confirmation gate, stale plan cleared, tile data), 2 screenshots, and a real-server convert (plan, then change, items kept). No QA check is marked passed · Agent: Claude Code
- `S09A-T7-2026-12-22` · [06B](#d-06b) Joining a group, [03B](#d-03b), UI-01 · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may list people, invite or change roles, and a member who is not a Group Admin sees names only · stored-data impact: none · behaviour: the Groups tab shows a People card for the open group, matching the web. Everyone sees the members, with Group admin, Waiting for approval and Suspended tags. A Group Admin also sees each member's role and a Change role choice, Approve and Decline for people waiting, and Invite someone: choose the starting role, optionally require approval, make a link, Share it through the phone's share sheet or Copy it, see invitations still waiting and cancel one. Someone who joins an invitation that needs approval sees a plain notice on the Groups tab that an admin has to approve them first · not built yet: suspending and removing other members, group admin changes, preset editing · checks: 9 People tests (admin and member views, approve, decline, role change, link with role and approval, share and copy, cancel, a refusal in the server's words, link form), 2 screenshots, a flow test for the approval notice, and a real-server round trip (invite needing approval, join and wait, approve, change role, remove). No QA check is marked passed · Agent: Claude Code
- `S09A-T8-2026-12-22` · [06Q](#d-06q) Event invitations · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who sees or changes invitations, the screen only hides the section for people with neither · Android event editor gains Invitations: the organiser or a calendar editor picks who is invited and who is needed and sees the answer summary; an invited person answers Attending, Maybe or Not attending, sets extra guests (0 to 20) and may answer for one date of a repeating event · checks: Android unit and screenshot tests, real-server round trip · no QA check marked passed
- `S09A-T9-2026-12-22` · [03F](#d-03f), [03G](#d-03g) Calendar sharing · sections touched: this list · clients affected: Android · privacy impact: none new; the server enforces every level · Android Calendars list gains Sharing (shown when the person may change sharing): one choice for everyone, a different choice per person that replaces it, a custom rule kept as it is, outside calendars limited to View · checks: Android unit and screenshot tests, real-server round trip · no QA check marked passed
- `S09A-T10-2026-12-22` · [05C](#d-05c) Recovery kit in first-run setup · sections touched: this list · clients affected: Android · privacy impact: none new; the kit passphrase is kept in memory only until the saved file is checked, the server seals and checks the kit · after Create account on a server whose kit is not saved, Android holds the person on a Save your recovery kit step: passphrase twice plus account password, then save the file to their own storage, then choose it again so the server checks it opens · checks: Android unit and screenshot tests, real-server round trip (short passphrase refused, wrong passphrase refused, confirmed kit counts as saved) · no QA check marked passed
- `S09A-T11-2026-12-22` · [06T](#d-06t) Chores and stars · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides every action and who may read the approval queue, the screen only hides what a person has no grant for · Android Tasks area: the Chores tab lists what is to do and what was done, with tick and undo, claim and give up, offering and answering trades, and grown-up approval or refusal (with a reason) of stars; a Stars view shows the balance, history, rewards, requests, and for people with the grants adding and removing rewards and changing someone's stars · not on Android yet: making a chore from scratch (use Convert), habits, fairness · checks: Android unit and screenshot tests, real-server round trip for rewards · no QA check marked passed
- `S09A-T12-2026-12-22` · [06T](#d-06t) Routines · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who sees which runs and the help queue · Android Tasks area: the Routines tab shows what is going on now with a progress bar, ticking and undoing steps, asking for more time or help once per step, ending a routine, the help queue for grown-ups (give 2 more minutes, I am helping, not now), and the bank with Start · not on Android yet: making or editing a routine · checks: Android unit and screenshot tests, real-server round trip for the routine lists · no QA check marked passed
- `S09A-T13-2026-12-22` · [06AP](#d-06ap) Profiles · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who sees each section and what is kept sealed · Android Groups tab: a Profiles card under People lists people and pets, opens a card (names, pronouns, birthday and age, account), changes or deletes it (asking first), adds, changes and deletes sections from the same kinds and starters as the web, and for pets logs fed, walked and medicine given with a warning when someone just did, and makes a memorial · not on Android yet: care cards (shared links), linking a card to an account, section audiences · checks: Android unit and screenshot tests, real-server round trip for a pet card, section and care log · no QA check marked passed
- `S09A-T14-2026-12-22` · [06T](#d-06t) Making a chore · sections touched: this list · clients affected: Android · privacy impact: none new; the server checks who may make chores · Android Chores tab gains New chore: what needs doing, who does it (anyone, one person, first to claim, takes turns, picked at random, each person, everyone together) with the people it needs, how often, the first date and time, hours to do it in, stars, and whether a grown-up checks it first; it makes a repeating task and sets the chore on it, as the web does · not on Android yet: habits, fairness · checks: Android unit tests, real-server round trip · no QA check marked passed
- `S09A-T15-2026-12-22` · [06T](#d-06t) Fairness view · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may see it, and the app only asks · Android Chores tab gains Fairness for people who hand out chores: week by week (Earlier week, Later week, never past this week), counted by number of chores, time spent, effort or stars earned (the choice is saved for the group), each person with a bar and a line such as "3 of 3 done, 2 days away"; nobody is ranked and days away are not held against anyone · unit and screenshot tests; real-server check passed against a fresh server · no QA check marked passed (emulator and unit tests only).
- `S09A-T16-2026-12-22` · [06T](#d-06t) Habits · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may switch habits on, add them and record them · Stars view gains Habits: Use habits and Allow taking stars off (people who manage the reward catalog), Add a habit (earns stars, or takes them off when that is allowed), Record for someone (a reason is required when taking stars off), Remove; habits are off by default and hidden when off · unit and screenshot tests; real-server check passed against a fresh server · no QA check marked passed (emulator and unit tests only).
- `S09A-T17-2026-12-22` · [06AP](#d-06ap) Care Cards · sections touched: this list · clients affected: Android · privacy impact: none new; the link carries a secret after the # and the server decides who may share · Profile detail gains Care Cards: the list with status and how often each was opened, New care card (who it is for, a starting point, how long it works, tick each detail; gift ideas are never offered; Allow printing with its warning), the link shown once with Copy and Share, a preview of exactly what the recipient sees with the opening times, and Stop this card · unit and screenshot tests; real-server check passed against a fresh server · no QA check marked passed (emulator and unit tests only).
- `S09A-T18-2026-12-22` · [06AP](#d-06ap) Contacts · sections touched: this list · clients affected: Android · privacy impact: none new; notes are read from the single-contact call and sent only for contacts the person wrote · Groups tab gains Contacts: find by typing, open to see phone and email as tappable links, Looks after, my notes; New contact and Change (ways to reach them, emergency, link to profiles, share with the group; a look-alike asks before Add anyway; notes only on contacts the person wrote), Make personal or Share with the group, Save as vCard (with or without my notes) to a file the person picks, Import vCard from a file with look-alikes left unticked, and Delete after asking · unit and screenshot tests; real-server check passed against a fresh server · no QA check marked passed (emulator and unit tests only).
- `S09A-T19-2026-12-22` · [06T](#d-06t) Tools · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may switch tools on · Groups tab gains Tools: the catalog with plain words for what switching a tool on or off will do, Switch on and Switch off for Group Admins, and Hide or Show my shortcut for anyone, in the same words as the web · unit tests; real-server check passed against a fresh server · no QA check marked passed (emulator and unit tests only).
- `S09A-T20-2026-12-22` · [06R](#d-06r) Routine setup · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may make routines · Routines list gains New routine and Change for people who hand out tasks: name, picture, a routine to follow or a reference to read, who it is for, starts by itself with how often, first start, how long it lasts, ends when every step is done, bring steps left undone to the next time, guided with times; steps with an optional picture and minutes (about this long, or at least this long); steps are reordered with screen-reader actions (Move step up, Move step down), and press-and-hold drag for steps is not built yet (**Proposed**: it follows the grab-and-drag default once the shared drag list exists) · unit tests; real-server check passed against a fresh server · no QA check marked passed (emulator and unit tests only).
- `S09A-T21-2026-12-22` · [06C](#d-06c) Calendar connections · sections touched: this list · clients affected: Android · privacy impact: none new; the app password, feed address and server address are shown once, with the same warnings as the web · Calendar gains Connect other calendars: Calendar apps (name an app, make its app password, see the server address, user name and password once, stop it), Feeds (a private read-only address for everything or one calendar, shown once, stopped from the list) and Follow a calendar (https or webcal link, optional time zone); a followed calendar gets Details (where it comes from, last checked, last worked, events and any the file has that could not be carried over, Check now, Stop following for people who manage its sharing) · unit tests; real-server check passed against a fresh server (a link the server cannot reach is refused with a plain message) · no QA check marked passed (emulator and unit tests only).
- `S09A-T22-2026-12-22` · [06TM](#d-06tm) Timers · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may watch, change and share a timer · Tools gains Open Timers when the tool is on: New timer (a countdown with minutes or a stopwatch, shown to the group or not), presets as one-tap buttons, each timer counting down to the instants the server holds (so a restart or a second device agrees), Start, Pause, Resume, Reset and Cancel as fit its state, Lap and Save result for stopwatches, Share to watch or to watch and change or stop sharing; someone who can only watch is told so · unit tests; real-server check passed against a fresh server · no QA check marked passed (emulator and unit tests only; no sound or alert on timer end yet, **Proposed** to follow with notifications).
- `S09A-T23-2026-12-22` · Android picture gallery · sections touched: this list · clients affected: Android · privacy impact: none; made-up Cedar people only. A failed chores load no longer says there is nothing to do
- `S09A-T24-2026-12-22` · Vault card · sections touched: this list · clients affected: Android · privacy impact: none new; only Group Admins see the card, and the server decides who may choose the editor and mark edits handled
- `S09A-T25-2026-12-22` · Birthdays in the calendar · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides which birthdays each person sees
- `S09A-T26-2026-12-22` · Maintenance card · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may see assets, costs and history, and Android hides cost fields when the server says costs are not visible
- `S09A-T27-2026-12-22` · Timelines · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may see, edit and assign a timeline
- `S09A-T28-2026-12-22` · Wake Up Clock · sections touched: this list · clients affected: Android · privacy impact: none new; a child sees only their own clock and the server refuses changes from anyone without permission. The clock runs from the last schedule held in the app while the server cannot be reached; it is not yet kept across app restarts (Proposed)
- `S09A-T29-2026-12-22` · Recipes · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may see, make, revise and retire a recipe. Scaling is a preview from the server and never saves
- `S09A-T30-2026-12-22` · Family Feed and Birthdays layer on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may read, post and remove, and who sees birthdays. The Feed opens from a Home tile as its own screen (not a bottom-bar place), matching the web, with the same words (Family Feed, Write a post, Pin to the top, Post, Remove, Older posts, No posts yet). The Birthdays switch uses the pink event colour and is remembered like any calendar layer. Check: unit tests for the feed model, screen, Home tile and calendar switch, a real-server round trip (post, pin, page, remove), and emulator launch in CI. Emulator and unit tested only, never on a real phone.
- `S09A-T31-2026-12-22` · Home care on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may tick. The Maintenance card shows What the home has for a home asset, with the web's words; ticking plans upkeep once and unticking keeps history. Check: unit tests (tick, vehicle has no list), real-server round trip not added because the web check covers the server. Emulator and unit tested only, never on a real phone.
- `S09A-T32-2026-12-22` · Meal plan on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may plan, change and remove. Weeks start on Monday as on the web; a meal moves by press, hold and drag (short hold so a swipe still scrolls) or by screen reader actions for earlier and later day and slot, with no visible arrow buttons. Check: unit tests for words, planning, details, moves and week shifts, a real-server round trip (plan, move, cook, remove), gallery pictures. Emulator and unit tested only, never on a real phone.
- `S09A-T33-2026-12-22` · Expiring things and documents on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may see and add. The Maintenance card shows Expires (with Renew) and Documents (search, add by web address, open a link) in the web's words. Attaching a file from the phone and opening a stored file need Android's file picker and a download; not built yet and noted as a gap. Check: unit tests, a real-server round trip (add and renew, add a link, search). Emulator and unit tested only, never on a real phone.
- `S09A-T34-2026-12-22` · Bulletin Board on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides which boards a person can read, post to and remove. The Board opens from a Home tile as its own screen (not a bottom-bar place), matching the web, with the same words; a take-down date is the start of that day, as on the web. Check: unit tests for the model, screen, Home tile and importance order, a real-server round trip (make a board, post, read, remove, delete), gallery pictures. Emulator and unit tested only, never on a real phone.
- `S09A-T35-2026-12-22` · Vehicle driver card on Android · sections touched: this list · clients affected: Android · privacy impact: the server decides who may see or edit the card (its own permission; with no access no card shows). The device keeps only lines chosen for the card and not marked private, in the app's private settings, and shows them read-only as held on the device when the server cannot be reached (Proposed, decision file). Printing the glovebox sheet is not built. Check: unit tests (show, edit, offline copy, no access, text round trip) and a real-server round trip (read and save a card). Emulator and unit tested only, never on a real phone.
- `S09A-T36-2026-12-22` · Fuel and mileage on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may see and log (its own permission; with no access no section shows). The vehicle shows economy between full fills in the web's words (with US mpg alongside L/100 km), the last fill, and Log a fill-up (litres, US or UK gallons, meter reading, price, filled the tank). Check: unit tests (words, log, no access) and a real-server round trip (log and read a fill). Emulator and unit tested only, never on a real phone.
- `S09A-T37-2026-12-22` · Controls follow permissions and collection days on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server still refuses everything a hidden control would do. The Feed hides the post form without canPost and Remove without canRemove; the Board hides Post notice, Remove and the make-a-board form the same way, and the share choice only when both kinds may be made. A home asset has Collection days (what is collected, next date, every 1 to 4 weeks, calendar, reminder none, 6 pm the evening before or noon the day before; Stop). Check: unit tests for each hidden control, collection days add and stop, and a real-server round trip (board and feed capabilities, add and stop a collection day). Emulator and unit tested only, never on a real phone.
- `S09A-T38-2026-12-22` · Pantry on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may see and change stock. The Pantry card matches the web: stock with where it is kept, Record a purchase (only what came home), Add a stock item, adjust with a reason (Used, Thrown away, Given away, Moved to the freezer, Correction) with the history, and Remove this item; a bad amount asks again and sends nothing. Check: unit tests (words, add, purchase, bad amount, adjust, remove) and a real-server round trip (add, purchase, adjust, history, retire). Emulator and unit tested only, never on a real phone.
- `S09A-T39-2026-12-22` · Groups layout on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server still decides every action, and the list only hides parts the person may not view (read from their effective permissions; if that cannot be read, only People, Contacts and Appearance show). Groups lists the groups, then the parts in the web's order, each opening on its own screen with Back to Groups; Appearance moved here from the top bar once signed in. · checks: Android unit tests (GroupFeatureTest) · not tried on a real phone
- `S09A-T40-2026-12-22` · Profile and pet photos on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may change a photo (the permission to edit the card) and who may read it (whoever may read the card). A photo is chosen from the phone's pictures, cropped to a square the same way as the web (move, zoom 1 to 4, turn; what shows in the circle is kept), kept as a 512 pixel JPEG, uploaded for profile_photo and attached at once, apart from Save; Remove photo takes it off. The list, the card and the editor show the photo in a circle, or the emoji or first letter when there is none. · checks: Android unit tests (PhotoCropTest, a photo test on the card) and a real-server round trip (keep, fetch byte for byte, remove) · not tried on a real phone
- `S09A-T41-2026-12-22` · Managed Home on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server checks that only a Group Admin may read or save another member's Home, and what the member sees is still decided by their permissions. A Group Admin opens Manage member Homes under Home, picks the member, screen (Phone, Tablet, Desktop) and viewing mode, adds (Clock, This group, My tasks), removes or compacts tiles, optionally locks the Home so the member cannot rearrange it, and saves; a change made on a stale version is refused and reloaded. Sample content is not drawn: tiles are listed with their size and place. Per-tile locks are not available, as on the web. A QR code for an asset opens the web app; Android does not open web links from other apps yet. · checks: Android unit tests (ManagedHomeTest) and a real-server round trip (save with a lock, read back, stale save refused) · not tried on a real phone
- `S09A-T42-2026-12-22` · Polls on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may make, vote in and close a poll and whether results (and who voted) are shown. Under each board and in a planned meal's details the poll control shows each question and its options, lets the person vote (one choice, or several where the poll allows), add an option or close the poll when the server says they may, and make a poll (question, two to twenty options, choose more than one, anonymous, people can add options, when results show, optional close time). Results show only when the poll's setting lets this person see them, with the web's words. · checks: Android unit tests (PollsTest) and a real-server round trip (make, vote, results, add an option, close) · not tried on a real phone
- `S09A-T43-2026-12-22` · Change a job's schedule from a date, on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may change a schedule. Each due job without an end date has Change schedule: the person gives days (or use, for a job counted by a meter) and the date it starts, today or later. The old rule keeps counting until the day before, a new one takes over on it, and reminders already made and past services stay as they are. A job shows (starts date) before the change and (until date) on the old rule, in the web's words. · checks: Android unit tests (MaintenanceTest) and a real-server round trip (old rule ends, new rule starts and replaces it) · not tried on a real phone
- `S09A-T44-2026-12-22` · Tile settings on Android · sections touched: this list · clients affected: Android (and `tools/contracts/tiles-kt.mjs`, which now writes each tile's settings and source flag into the Android catalog) · privacy impact: none new; the server checks every setting and each group's data is still read through that group's own permissions. A tile's settings are now kept exactly as read on every save, including ones this client has no screen for (the Data source setting among them), so saving on the phone no longer drops what was set on the web. In Arrange, Tile settings lists each tile's settings from the catalog: the clock's 24-hour time (the tile follows it), a note's text (shown on the tile), and the calendar look-ahead (stored; the Upcoming events tile is not drawn on Android yet). Not offered on Android yet: choosing the Data source, and the board setting; tiles draw the active group's data only. · checks: Android unit tests (HomeEditorTest: settings survive moving and are changed or reset) and a real-server round trip (boolean, choice, note text and data source read back) · not tried on a real phone
- `S09A-T45-2026-12-22` · Feed reactions, comments and polls on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may react, comment, remove a comment or make a poll (making one needs the same permission as posting). Under each Family Feed post: the six reactions (like, love, funny, wow, sad, thanks) that a person with permission can add or take back, with counts shown to everyone; Comment or N comments, which opens the comments, adds one and removes ones the person may remove; and Polls, which opens the polls on that post. Without permission only the counts and existing comments show. · checks: Android unit tests (FeedTest) and a real-server round trip (react and take back, comment and remove, make a poll on a post) · not tried on a real phone
- `S09A-T46-2026-12-22` · Home tiles for chores, stars, meals, routines and upcoming events on Android · sections touched: this list · clients affected: Android · privacy impact: none new; each tile reads only what the person may already see in that group, and the server decides. My chores (open chores assigned to me, soonest due first), My stars (balance and the latest entry on a tall tile), Meals today (Breakfast, Lunch, Dinner), My routines (mine, not retired, earliest start first) and Upcoming events (not finished yet, soonest first, following the Look ahead setting) show four rows on a tile two rows or taller and one otherwise, with the web's empty and failure lines. Choosing a Data source for them is not offered on Android yet; an existing choice is kept and the tiles draw the active group. · checks: Android unit tests (TileRulesTest, DataTilesTest) with screenshots in Standard and dark · not tried on a real phone
- `S09A-T47-2026-12-22` · Family Meetings on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may run a meeting (plan, start, notes, add jobs, finish, remove) and who may take a job, and the screens only reflect what it says. Under Tools, once Family Meetings is switched on for the group: Family meetings (list, Plan a meeting with title, optional date and one topic per line), then topic by topic with Notes, Jobs (I'll do it, Give it up, Add job with Open or a named person), Minutes, Start the meeting, Finish with a preview of the tasks to make (tick which; each job becomes one task however often Finish is pressed), Close the meeting, Back to meetings, Remove. Notes and minutes are saved with Save notes and Save minutes, on changing topic and on Finish (the web saves when the box loses focus). · checks: Android unit tests (MeetingsTest) and a real-server round trip (refusal while switched off, plan, start, notes and a named job, preview, close, one task made, remove) · not tried on a real phone
- `S09A-T48-2026-12-22` · Food tags and the meal check on Android · sections touched: this list · clients affected: Android · privacy impact: none new; the server decides who may see or add a tag (a person who may not see tags sees no Food section) and who is covered by a check. Food on a person's card (not shown for pets) lists each tag with its kind, how firm and any end date, with Remove, and Add a food tag (What, Kind, How firm, Only until); a tag added on your own card is marked as self-added, otherwise as added by a planner. In a planned meal's details, Check this meal against food tags matches the recipe's ingredient names against the tags of everyone with a person card here and names each conflict, lists the ingredients it could not place as not checked, and shows the server's note; a meal with no recipe says to add one, and a check that cannot run says so. Nothing shown ever says a meal is safe. · checks: Android unit tests (DietaryTest) and a real-server round trip (add, list, check with a conflict and an unplaced ingredient, remove) · not tried on a real phone
- `S09A-T49-2026-12-22` · Home tiles for checklists, shopping, maintenance due, family members and the wake-up clock on Android · sections touched: this list · clients affected: Android · privacy impact: none new; each tile reads only what the person may already see in the active group, and the server decides. Checklists (a count of lines left on a short tile, up to three lists with their first two lines on a tall one), Shopping list (the checklist chosen in the tile's List setting, else the first that looks like shopping, else the first; two, five or eight lines by size), Maintenance due (overdue first, then soon, with the due date or the use left), Family members (living people as badges, with names on a tall tile; not pets or remembered cards) and Wake Up Clock (the words and a different shape for each state, up to three schedules) use the web's names, order and empty and failure lines. Choosing a Data source is still not offered on Android. · checks: Android unit tests (TileRules2Test, MoreDataTilesTest) with screenshots in Standard and dark · not tried on a real phone
- `S11-T1-2026-12-21` · [06T](#d-06t), [06U](#d-06u), QA-SINGLE · sections touched: this list · tasks area added to `contracts/capabilities.yaml` with proposed preset values (adult may create, assign and edit; teenager and grandparent only their own; children can see and complete) · new `server/internal/tasks`: one record structure, kind (single, checklist, chore, routine) derived from recurrence and steps and never stored, title-only create that is private by default, assigning needs the assign grant and a shared place and never falls back to private, complete and reopen need only the complete grant and being an assignee (a child can finish an assigned task and still cannot create one), history that keeps every completion, edit, assign only to people who can already see the task, delete and restore through the record store · the record store gained `List` and `UpdateGranted` (a named grant instead of an edit grant) · not built yet: the HTTP API (task 2), prerequisites (task 3), conversion preview (task 4), screens, assigning later to someone outside a private or selected audience (needs a sharing change with confirmation), recurrence running (S13) · no QA check marked passed · Agent: Claude Code
- `S11-T2-2026-12-21` · [06T](#d-06t), [06U](#d-06u), [§12.6](#sync) · sections touched: this list · tasks API in `contracts/openapi.yaml` (list by tab, create, get, edit, complete, reopen, set assignees, delete, restore) with generated Go types and TypeScript schema, served from `server/internal/api/tasks.go`; every write carries a change id (repeats apply once) and a base revision (stale saves merge, clashes are kept); suspended members and groups being deleted are shut out and an archived group is read-only; a private task is never listed or readable by anyone else and a stranger sees no such group; web client methods added · API tests cover title-only private create, the child who completes an assignment but cannot create, assignee cannot edit, structure changing the kind and delete and restore · not built yet: prerequisites, conversion preview, screens, live change events for tasks beyond the record change feed that already carries them · no QA check marked passed · Agent: Claude Code
- `S11-T3-2026-12-21` · [06U](#d-06u) extension IDEA-108, QA-SINGLE · sections touched: this list · prerequisites: a task can wait on several others; a task cannot wait on itself and a loop is refused even when it passes through tasks the person cannot see; each prerequisite must be a task the person can see; a task waiting on others cannot be completed (409) until the last prerequisite is done, and a deleted prerequisite stops blocking until it is restored; what a task is waiting on is told per viewer (the open prerequisites they may see by title, and a count of any they may not, never named); `ready=true` lists only open tasks that are not waiting; an authorized override (the edit-shared grant, with a reason) completes only that task, is written into its history as an override with the reason, and never marks any prerequisite done · the record store gained `ListUnfiltered` for the server's own loop check only · not built yet: ready notifications (needs delivery wiring), cross-kind prerequisites for chores and routines (S13), prerequisite pickers and blocked-reason screens · no QA check marked passed · Agent: Claude Code
- `S11-T4-2026-12-21` · [06T](#d-06t), [06V](#d-06v), QA-CHECK · sections touched: this list · checklists in shared-progress mode: anyone who may complete the task can tick an item and the item records who ticked it and when, everyone sees the same ticks, editing text keeps who ticked, Uncheck all clears every tick for reuse and is an edit; Convert to... shows what converting would do before anything changes (kind follows what the task holds: a repeat makes a chore, steps make a checklist, both make a routine), shows what would be removed, and changes nothing until confirmed when something would be removed; identity, owner, assignments, sharing, history and links stay and the history records the conversion; Restore a version puts the earlier contents back as a new revision while the completion state and history stay, so a restore never erases a completion and a completion is never counted twice; the record store gained `RestoreVersionKeeping` · API: items tick, uncheck-all, convert (preview and apply), versions list and restore · not built yet: individual-progress and assigned-item modes, sections, quantities, templates, Markdown import and export, recurring checklists (S13), completion approval, drag ordering screens · no QA check marked passed · Agent: Claude Code
- `S11-T5-2026-12-21` · [06T](#d-06t), [06U](#d-06u), [06V](#d-06v), QA-TASKS · sections touched: this list · web Tasks screen (`web/src/tasks`) under Home: four tabs in the fixed order (Tasks, Checklists, Chores, Routines) with a still icon each, title-only quick add on Enter, a checklist added with a name and a first item, shared card anatomy (complete box, title, who it is for, due, priority, progress, repeat mark, change button), the editor with only a title at first and More options for notes, priority, due, items, who it is for and what it waits on, Convert to... with Show what would change before anything is applied and a confirmation when something would be removed, delete from the editor, a blocked task whose box is disabled and which says what it waits on (a hidden prerequisite is counted, never named), who ticked each checklist item, the list reloading when another device changes something; all on the shared tokens in every theme and both viewing modes; browser checks (`web/e2e/tasks.mjs`) and the accessibility checks now include the Tasks screen and the editor; the accessibility check now counts only the controls inside an open sheet, and only the selected tab as a Tab stop, since tabs move with the arrow keys · Chores and Routines tabs list what exists but have no quick add and say repeats are still being built (S13) · not built yet: drag ordering, filters and saved views, bulk edit, snooze, reminders, versions screen, individual-progress checklists, offline queueing of task changes · no QA check marked passed · Agent: Claude Code
- `S11-T6-2026-12-21` · [06D](#d-06d), [06U](#d-06u), QA-TASKS · sections touched: this list · Home tile `tasks.mine` (My tasks; 2x1, 2x2, 4x2, in Easy Viewing too) added to `contracts/tiles.yaml` and the generated catalogs: it lists my open tasks that are ready (assigned to me or private to me, never one that is waiting on others), up to four in a 2-row tile, with how many more; it reloads when I change a task on this screen or another device changes one; Group Admins can place it for a member in the simulator; starter templates now name `tasks.mine` instead of the placeholder `tasks` · browser check covers the tile showing a ready task, leaving out a blocked one, and dropping a task once completed · S11 is built for the web: tasks, checklists (shared progress), prerequisites, conversion, restore from history · not built yet: `tasks.todos`, `tasks.chores` and `tasks.routines` tiles (S13 onward), per-tile settings, Android screens · QA-TASKS, QA-SINGLE, QA-CHECK and FLOW-01 not marked passed: they need chores and routines (S13), clients on Android, and a real-device run · Agent: Claude Code
- `S14-T1-2026-12-21` · [06W](#d-06w), [06T](#d-06t), QA-CHORES, TIME-01 · sections touched: this list · a recurring task becomes a chore through `PUT .../tasks/{id}/chore` (assign grant; the task keeps the repeat rule so its kind stays derived; settings: assignment mode fixed, individual, shared, collaborative or open, who is on it, time zone, start, rule, how long before its start it can be done, how long after its start it counts as missed); rotating and random are refused until the rotation engine exists; the jobs engine makes one occurrence per scheduled time (individual makes one copy per person), keyed so a restart or second server never makes it twice, and with catch-up run_all so an outage leaves no gaps; a completion is stored apart from the occurrence under a unique index, so a retry, a replay from the offline queue or a second device returns the one completion that counts, a second person on a one-person chore is told it is taken, an adult can record it for someone else and it is marked as recorded on their behalf, and collaborative credits every participant; undo restores the occurrence and a replay of the old request never revives it; skip (assign grant), missed (deadline passed, swept on every read, after every occurrence and each minute) and completed are separate states, and a missed or skipped occurrence cannot be completed; retire stops new occurrences and keeps history and the schedule; a chore the actor cannot see never appears in their lists · tests cover QA-CHORES first bullet (two devices, replay, one undo, the next occurrence still exists), eight simultaneous completions making one, the window, skip, missed, retire, deleted and private chores, and TIME-01 across the 8 March gap in America/New_York · not built yet: rotation, claim and bonus, seasonal ranges, rewards, habits, trades, the web screens; QA-CHORES is not marked passed
- `S14-T2-2026-12-21` · [06W](#d-06w), QA-CHORES · sections touched: this list · rotating and random assignment now work: rotating follows the chosen order with optional weights (A:2 B:1 gives A B A); the turn passes either when an occurrence is made or, if chosen, when the person whose turn it was has done it, and an undone completion gives the turn back; random is deterministic per chore and occurrence so a retried run picks the same person; members who are away (added by an adult with the assign grant, by date range) are passed over for those dates on chores that skip unavailable members, and nobody is named when everyone is away so the chore stays open; a one-off substitute (assign grant; rotating, random and fixed chores) is remembered before the occurrence exists, applies while it is open, can be handed back, gives the credit to the substitute and never moves the turn, and the occurrence shows whose turn it was; the preview lists the next occurrences with who gets each and why, changes nothing, and matches what is made; tests cover the cycle, weights, absences, completion-advance with undo, substitutes (QA-CHORES substitute case), random spread and repeatability, and preview equals reality · not built yet: claim and bonus, seasonal ranges, rewards, habits, trades, the web screens, Day Profiles and Away mode as the source of absences; QA-CHORES is not marked passed
- `S14-T3-2026-12-21` · [06W](#d-06w), QA-CHORES · sections touched: this list · open chores can be claimed: a claim is one compare-and-set on the occurrence, so simultaneous claims leave one winner and the rest are told it is taken, claiming what is already yours does nothing, and a claimed chore can be completed only by its claimant (or an adult recording for them); release gives it up (claimant or assign grant) and does nothing if nobody holds it; an optional bonus (base, step, interval, cap; open chores only) grows after the start and is locked by a claim, is earned by the completion (`bonusStars`, recorded, not yet paid: paying it is an adult's approval in the rewards ledger, task 4), and an unclaimed chore completed directly earns the bonus at that moment; an optional fall-back hands an unclaimed open chore with named people to the next person in the order once, after a set time, and a release afterwards does not fall back again · tests cover QA-CHORES second bullet (twelve simultaneous claims, one winner, one claim line, one bonus), the growing and locking bonus, release rules, fall-back once, the claim rules and settings checks, and the API · not built yet: the payout, seasonal ranges, rewards, habits, trades, the web screens; QA-CHORES is not marked passed
- `S14-T4-2026-12-21` · [06Z](#d-06z), QA-REWARDS · sections touched: this list · the star ledger is append-only (database triggers refuse any edit or delete) and every entry carries its kind, reason, who made it and any correction that reverses it; earning is keyed by event so a retry or a second device pays once; a chore pays `stars` to each performer on completion, held for an adult with the approve grant when `requiresApproval` is on (a completion by an adult is verified already), and undoing the chore reverses what it paid with a linked entry; a bonus always waits for an adult (approve pays it once, decline pays nothing and needs a reason); the reward catalog (add and retire need manage_catalog); redemption spends at once for someone who can approve or for a reward needing no approval, otherwise it waits as a pending request that approve, decline (reason) or the asker cancels, and approval is a compare-and-set so the last affordable reward has one winner and a replay debits once; adjust and reversal need the adjust grant and a reason, adjust never takes a balance below zero, a reversal is once per entry and is never refused for a low balance · tests cover QA-REWARDS first and second bullets, the append-only ledger, earn-once, linked reversal, the chore payout, approval queue and the API; the migrator now refuses to start when a migration numbered below a database's highest was never applied (rewards is 0034 because 0033 landed first) · not built yet: habits and deductions, trades, savings goals, the web screens; QA-REWARDS is not marked passed
- `S14-T5-2026-12-21` · [06Z](#d-06z), QA-HABITS · sections touched: this list · habits and deductions are opt-in: both switches are off until an adult with manage_catalog turns them on (deductions need habits, and turning habits off turns deductions off; history stays); a habit is a named behaviour with a value, either to build (recording earns stars) or to curb (recording takes stars off); recording needs the adjust grant and a change id, so a retry is the same entry; a deduction needs a reason, takes the habit's value or what the member has if less, never takes the balance below zero, and stores the amount actually taken (a member with nothing left has nothing taken and the adult is told); the entry is an ordinary ledger entry that names its habit, so a manual deduction is told apart from other entries, its reason is seen only by the member and those who may view everyone's ledger (the deduction list itself is shown only to those who may record), and a correction is a linked reversal that restores exactly what was taken · tests cover the off-by-default switches, the floor and stored amount, the private reason, retries, reversal and the API; no automatic deduction exists for missed, late or offline events · not built yet: trades, the web screens, linking a missed routine (S15); QA-HABITS is not marked passed
- `S14-T6-2026-12-21` · [06AA](#d-06aa), QA-TRADE · sections touched: this list · a person holding a chore that has one named person offers that one occurrence to someone who may do it (not shared, collaborative or individual chores), optionally for stars; the offer lasts 48 hours or until the deadline, one offer is live per occurrence, a retry is the same offer; the recipient accepts or declines and the offerer can withdraw until it takes effect, and an answer on an old screen to a withdrawn, expired or decided offer is refused as no longer open; between people who both have the assign grant, both agreeing makes it effective; if either is a managed child (no assign grant) it waits for a guardian with the assign grant, the original assignment stands until then, and the occurrence is checked again on approval (done, missed or moved means the trade is void); a guardian can reject with a reason (assignment and balances stand) and can give an effective trade back while the occurrence is open; only that one occurrence moves, the next run follows the chore's own rule, a missed traded chore stays with the new holder and earns nothing; agreed stars move from the offerer to the person who did it only on a verified completion, once, are checked at acceptance, are skipped with a history line if the offerer no longer has them, and an undo returns them · tests cover both QA-TRADE bullets, retries, the stale-screen cases, expiry, void-on-approval, the stars moving once and undo, and the API · not built yet: the web screens, offer-expiry notices; QA-TRADE is not marked passed
- `S14-T8-2026-12-22` · [06W](#d-06w), QA-CHORES · sections touched: this list · seasonal chores: a chore can carry a yearly active range (month-day to month-day in the chore's own time zone, both ends inclusive, may wrap the new year, 29 February allowed), out-of-season runs are not made (so the rotation does not advance and nothing is missed), what already exists keeps its history, and an outage across the boundary makes the in-season days once through catch-up; the weekly fairness view is for those with the assign grant only, weeks start on Monday (UTC dates), shows for each member in join order what was assigned, done, missed, the value in the group's chosen measure (count, minutes, weight or stars, set by an adult and overridable per request), the days away and the days left available, counts adult chores, never ranks or totals and has no leaderboard; chores gain an effort estimate (minutes, weight) for the measure · tests cover the range rules, the year boundary after an outage, history after the season ends, the measures, absences, privacy and the API · not built yet: following Day Profiles, sharing the view beyond authorised adults, the web screens; QA-CHORES is not marked passed
- `S14-T7b-2026-12-22` · [06W](#d-06w), [06AA](#d-06aa), QA-CHORES, QA-TRADE, UI-01 · sections touched: this list · clients affected: web · behaviour: the Chores tab is now a screen of its own: To do and Done views; each chore shows who it is for, when it is due, its stars and any bonus; one tap marks it done and one tap undoes it; an open chore can be claimed and given up; a chore held by one named person can be offered to someone for optional stars; offers made to me can be accepted or turned down and my own taken back; a grown-up sees what waits for them (stars to check, bonuses to pay, accepted trades of children) with Approve and a reason-required Decline or Say no; New chore makes a repeating chore with who does it (one person, anyone, first to claim, takes turns, random, each person, everyone together), how often, first time in the browser's time zone, hours allowed, stars and whether a grown-up checks it first; a finished chore says in plain words what is still waiting for a grown-up and what was earned; occurrences now carry their mode and stars so clients need no second lookup · tests cover the labels, a browser run of claim, give up, done, undo, approval, trade accept and New chore, and 256 accessibility screen views including the new screens in 12 themes · not built yet: the rewards screens, the chores Home tile, editing a chore, seasons, fairness view and effort fields in the screen, the Android chores screens; QA-CHORES and QA-TRADE are not marked passed (they need real devices)
- `S14-T7c-2026-12-22` · [06W](#d-06w), [06AA](#d-06aa), QA-REWARDS, UI-01 · sections touched: this list · clients affected: web · behaviour: the Chores tab gains a Stars view: my balance in plain words, the rewards on offer with their cost and how many stars are still needed (a reward I cannot afford cannot be asked for), Ask for it (or Get it when no approval is needed), my requests with their status, the history of stars earned, spent and corrected with the reason and who changed it, and for grown-ups with the matching grants the requests waiting with Approve and a reason-required Decline, Add a reward, Remove, and Change someone's stars with a reason; what a person sees follows the server's effective permissions · tests cover the labels and a browser run of balance, ask, approve, add a reward, plus accessibility screens in 12 themes · not built yet: the habits screen, the fairness view, the chores Home tile; QA-REWARDS is not marked passed
- `S14-T7d-2026-12-22` · [06W](#d-06w), [06AA](#d-06aa), QA-HABITS, QA-FAIRNESS, UI-01 · sections touched: this list · clients affected: web · behaviour: habits sit in the Stars view: grown-ups with the catalog grant turn habits and deductions on or off (both start off), add and remove habits, and those with the adjust grant record a habit for a person, a deduction asking for a reason first; everyone sees the habits list only when habits are on; a new Fairness view in the Chores tab appears only for people with the task assign grant: one week at a time with earlier and later week, members in join order and never ranked, what each did in the chosen measure (chores, time, effort or stars, saved as the group's choice), done and missed counts and days away that are not held against anyone · tests cover the wording and weeks, a browser run of a deduction and the fairness lines, 288 accessibility screen views · not built yet: editing a chore or habit, the chores Home tile, Android chores and rewards screens; QA-HABITS and QA-FAIRNESS are not marked passed
- `S15-T1-2026-12-22` · [06X](#d-06x), QA-ROUTINES, TV-01 · sections touched: this list · clients affected: server and API (web next) · behaviour: a routine is a reusable bank entry with ordered steps (words, a picture from the person's emoji or a few everyday words, optional suggested or minimum time), the people it is for, an optional repeating start in a named time zone, an optional length and whether it ends when every step is ticked; the bank is shown to anyone who can view tasks and managed with the assign grant; a scheduled start makes one run per person with its own copy of the steps, once however many times the server restarts; a run ends at its scheduled end, when all steps are ticked, when the next scheduled start comes, or by hand, and unfinished steps stay incomplete with no penalty and no credit; the next run starts clear and marks quietly the steps left undone last time, optionally carrying them over; starting a different routine from a tile runs it once and leaves the original run and its progress alone; a reference routine is read and never run; a person asks for more time or help on a step and an adult answers, extra time up to an hour; ticking a step answers its open request; a timer expiry never completes or penalises a step · tests cover permissions, validation, snapshotting, once-only starts across ticks, end rules, next-day clearing and marks, one-time launches, help requests, banking and the API · not built yet: conditions that start or end a run on arriving or leaving a place (needs places), picture timers and spoken steps (clients, with Timers in S16), the Done for today celebration preference, day profiles and away mode, the web screens, Android and TV; QA-ROUTINES and TV-01 are not marked passed
- `S15-T2-2026-12-22` · [06X](#d-06x), QA-ROUTINES, UI-01 · sections touched: this list · clients affected: web · behaviour: the Routines tab is now a screen: what is going on now (each run with its steps as large pictures, progress, a time note, the current step outlined, one tap to tick or untick a step, steps left undone last time marked quietly, End this routine), Ask for more time and Ask for help on the current step, a Waiting for a grown-up list for those with the assign grant (Give 2 more minutes or answer without time), the bank (when it starts and for whom, Start, and for grown-ups New routine, Edit and Bank), and a New routine dialog for the words, a picture, who it is for, how often and when, how long it lasts, ends when done, carry over and guided timing per step, with steps that can be moved and removed by buttons (drag to rearrange is still to do) · tests cover the wording and a browser run of tick, untick, ask, answer, start and New routine, plus accessibility screens in 12 themes · not built yet: the guided one-step view with picture countdowns and spoken steps, Done for today, conditions on places, the Home start tile, drag to rearrange steps, Android and TV; QA-ROUTINES is not marked passed
- `S16-T1-2026-12-22` · [06AJ](#d-06aj), QA-TOOLS · sections touched: this list · clients affected: server, API, web · behaviour: the Tools shell lists every planned tool in the spec's order with whether it is built; a Group Admin switches each built tool on or off for the whole group (all start off), and a tool that is not built cannot be switched on; switching off keeps the tool's records and settings and tells the tool so it can pause its own jobs, switching on tells it again so it checks rights again; a member can hide or show their own shortcut, which changes only what they see and never grants access to a tool the group has not enabled; every member except a friend can view the catalog, the effects of each switch are said in plain words before it is used; the catalog sits in the Groups section of the web app until the shared navigation gains a place for Tools · tests cover who may switch, unbuilt tools, change notifications, per-member hiding, showing a shortcut not granting access, and the API · not built yet: any tool itself (Timers and stopwatches next), the Tools Home tile, Android and the launcher, explaining the effect of disabling a parent module; QA-TOOLS is not marked passed
- `S16-T2-2026-12-22` · Q09, [06AJ](#d-06aj), QA-TIMERS · sections touched: this list · clients affected: server and API (web next) · behaviour: timers and stopwatches are the first built tool; the server keeps each as instants (a running timer's end, a stopwatch's start and time before) so any device reads the same state, handing one to another device needs no restart, and a timer that ended while nobody looked shows as done; start, pause, resume, reset and cancel are harmless to repeat; a timer can name a next timer that starts at the very instant it ends; stopwatches take laps and splits and save a result; presets are personal; a timer is private, shared to named people to view or to manage (separate), or shown to the whole group (managed by those who may edit shared timers); a viewer sees the timer's own name only, never its source; expiry only marks the timer done and never completes a task, step, chore or check-in; switching the tool off for a group pauses its running timers and switching it on resumes exactly those, not ones a person paused, with nothing duplicated; the new timers area gives adults everything, teenagers, children and grandparents view and personal timers, friends nothing (Proposed) · tests cover the lifecycle, chains, laps and results, privacy and sharing, off and on, validation, presets and the API · not built yet: expiry alerts by push and to chosen devices, sounds, interval and sequence sets beyond a next timer, picture countdowns and Home tiles (clients), Family Display, Pebble, web screens; QA-TIMERS is not marked passed
- `S16-T3-2026-12-22` · Q09, QA-TIMERS, UI-01 · sections touched: this list · clients affected: web · behaviour: once a group has switched Timers and stopwatches on, the Tools card opens a Timers workspace: each timer shows its name, state, owner when it is someone else's, what it is for (to the owner), large digits that count down to the end instant the server holds (so a second device and a restart agree), a bar, and the buttons that fit its state (Start, Pause, Resume, Reset, Cancel, Lap, Save result); a timer someone shared to watch has no controls and says so; New timer makes a countdown or stopwatch, optionally shown to the whole group; Share offers watch or watch and change separately, or stop sharing; presets appear as one-tap timers; a timer that reaches its end asks the server what follows so a next timer shows at once · tests cover the time words and counting from instants, a browser run of showing, view-only, start, counting, pause and New timer, and accessibility screens in 12 themes · not built yet: sounds and push alerts, picture and ring countdowns, Home tiles, Family Display, Pebble, Android; QA-TIMERS is not marked passed
- `S16-T4-2026-12-22` · 06AM, QA-TIMELINES · sections touched: this list · clients affected: server and API (web next) · behaviour: Timelines are the second built tool. A timeline is a day of non-overlapping blocks (overnight allowed, gaps stay blank) in a named zone; edits take effect when the running block ends unless applyNow is chosen; people and shared displays follow a timeline per weekday; routine links are stored, launching them is still to build. No QA check is marked passed.
- `S16-T5-2026-12-22` · 06AM, QA-TIMELINES, UI-01 · sections touched: this list · clients affected: web · behaviour: once a group has switched Timelines on, the Tools card opens a Timelines workspace: a bar for each day, blocks in words, edits that wait for the running block, and who follows each timeline on which weekdays. Browser and accessibility checks added. No QA check is marked passed.
- `S16-T6-2026-12-22` · 06AN, QA-WAKE · sections touched: this list · clients affected: server and API (the spec names Launcher, display and Android as its clients, so no web screen) · behaviour: the Wake Up Clock is the third built tool. An adult sets nearly time, wake time and bedtime per child per weekday with a label, icon and colour; the server says stay in bed, nearly time or time to get up, each with a symbol that does not rely on colour. Home time zone by default, optional travel zone, one-day exceptions. A child sees only their own clock. Sunrise brightness and offline use belong to the clients. No QA check is marked passed.
- `S22-T1-2026-12-22` · [06AC](#d-06ac), QA-RECIPES · sections touched: this list · clients affected: server and API (web next) · behaviour: recipes with numbered revisions (title, servings, ingredient groups with quantities and units, steps, source, notes), private or shown to the group, retired but kept for planned meals, and a scaling preview that changes only numeric amounts and leaves to-taste lines and the saved original alone. Import, Cooking Mode and unit conversion are separate tasks. No QA check is marked passed.
- `S22-T2-2026-12-22` · [06AC](#d-06ac), QA-RECIPES, UI-01 · sections touched: this list · clients affected: web · behaviour: a Recipes card in the Groups section lists recipes, opens one with its ingredients and steps, previews other servings from the server without changing the saved recipe, and saves, edits and retires recipes. Browser and accessibility checks added. No QA check is marked passed.
- `S22-T3-2026-12-22` · [06AB](#d-06ab), [06AC](#d-06ac), QA-MEALS · sections touched: this list · clients affected: server and API (web next) · behaviour: the meal plan holds meals by day and configurable slot, each a description or a recipe pinned at the revision it was planned with, with servings, leftovers, a cook and a deliberate update to the newest recipe revision. The shopping preview is worked out from the plan each time, so moving a meal never duplicates ingredients, leftovers add nothing and no stock changes. No nutrition log. Dietary tags, the dinner poll and cook rotation are separate tasks. No QA check is marked passed.
- `S22-T4-2026-12-22` · [06AB](#d-06ab), QA-MEALS, UI-01 · sections touched: this list · clients affected: web · behaviour: a Meal plan card in the Groups section shows a week of days and slots, plans a meal from a recipe or a description, moves a meal by pressing, holding and dragging it (a finger needs a short hold so a swipe still scrolls) or with Alt and the arrow keys, edits servings and cook, updates a meal to the newest recipe version on request and shows the week's shopping preview. Browser and accessibility checks added. No QA check is marked passed.
- `S22-T5-2026-12-22` · [06AB](#d-06ab), QA-MEALS · sections touched: this list · clients affected: server and API (web card follows) · stock as dated adjustments, confirmed purchases, shortages against the plan, and the once-only checklist handoff · migration 0060 · Proposed, see docs/decisions/2026-12-22-S22-pantry.md · no QA check marked passed.
- `S22-T6-2026-12-22` · [06AB](#d-06ab), QA-MEALS, UI-01 · sections touched: this list · clients affected: web · Pantry card (stock, add, use, purchase review, history) and send-the-week-to-a-checklist in the meal plan · no new rules · no QA check marked passed.
- `S22-T7-2026-12-22` · [Meals](#area-meals), IDEA-129, QA-MEALS · sections touched: this list · clients affected: server, API and web · cooks follow a linked chore's rotation (`GET/PUT /meals/cooks`, `POST /meals/cooks/fill`), previewed from the chore without moving its turn · migration 0062 · Proposed, see docs/decisions/2026-12-22-S22-cook-rotation.md · not built: dietary tags (need shared profile tags), the dinner poll (the shared polls service hosts a record and a meal is not one) · no QA check marked passed.
- `S22-T8-2026-12-22` · [Meals](#area-meals), [XC-POLLS](#xc-polls), IDEA-128, QA-MEALS · sections touched: this list · clients affected: server · a planned meal can host a shared poll (host kind `meal`, resolver in the meal plan, registered in main.go) · Proposed, see docs/decisions/2026-12-22-S22-dinner-poll-host.md · web: the shared poll component is shown in the meal details; not built: applying the count to servings automatically at the deadline · no QA check marked passed.
- `S22-T9-2026-12-22` · [06AC](#d-06ac), IDEA-121, QA-MEALS · sections touched: this list · clients affected: web · Cooking Mode from a recipe (large step, ingredient checklist, timers for times in a step, screen kept awake, place kept on this device) · no server change · Proposed, see docs/decisions/2026-12-22-S22-cooking-mode.md · not built: offline use of a recipe, continuing on another device, read-aloud and hands-free commands, Android · no QA check marked passed.
- `S19-T1-2026-12-22` · [Places, fences and reminders](#area-fences), [06H](#d-06h), QA-FENCES · sections touched: this list · clients affected: server and API only · saved places (circle or polygon, personal or shared, archive) with the point-in-place test, migration 0068, capability area map (order 130) · Proposed, see docs/decisions/2026-12-22-S19-places.md · not built: sharing, positions, history, fences, journeys, privacy zones, the web map, Android · no QA check marked passed.
- `S19-T2-2026-12-22` · [Map](#area-map), [06F](#d-06f), QA-MAP · sections touched: this list · clients affected: server and API · own sharing settings per group, readings kept only while sharing (sealed), blurred reads by precision, freshness states, who can see me; migration 0069 · Proposed, see docs/decisions/2026-12-22-S19-location-sharing.md · not built: guardian-managed sharing, schedules, history, battery sharing, journeys, privacy zones, the web map, Android · QA-MAP not run.
- `S22-T10-2026-12-22` · [Meals](#area-meals), dietary tags, QA-MEALS · sections touched: this list · clients affected: web · food tag check from a meal's details (conflicts by person and tag, not-checked list, standing note, pets left out) · no server change · Proposed, see docs/decisions/2026-12-22-S22-dietary-flags.md · not built: flags on the week view itself, guests as diners, Android · no QA check marked passed.
- `S22-T11-2026-12-22` · [Meals](#area-meals), pantry, QA-MEALS · sections touched: this list · clients affected: web, API · what can I make (recipes against the pantry, missing lines named, unsure units, optional servings) · Proposed, see docs/decisions/2026-12-22-S22-what-can-i-make.md · not built: filtering by food tags or time, Android · no QA check marked passed.
- `S26-T1-2026-12-22` · [06AL](#d-06al) Progress Tracker, IDEA-103, QA-PROGRESS · sections touched: this list · clients affected: server, API and web (Android to follow) · privacy impact: a private tracker is invisible to everyone but its owner, enforced on the server and tested, including against a Group Admin · built: trackers (count or level, target, deadline, unit), dated entries, bar, chart, gentle streak, archive; the Progress tracker tool is now available in the catalog and opens in Tools · migration 0064, area `progress` · Proposed, see docs/decisions/2026-12-22-S26-progress-tracker.md · not built: shared goals with contribution rights and milestones, routine streaks with excused days, the Home tile per tracker, Android · no QA check marked passed.
- `S26-T1-2026-12-22` · [06AL](#d-06al) Progress Tracker, IDEA-103, QA-PROGRESS · sections touched: this list · clients affected: server, API and web (Android to follow) · privacy impact: a private tracker is invisible to everyone but its owner, enforced on the server and tested, including against a Group Admin · built: trackers (count or level, target, deadline, unit), dated entries, bar, chart, gentle streak, archive; the Progress tracker tool is now available in the catalog and opens in Tools · migration 0065, area `progress` · Proposed, see docs/decisions/2026-12-22-S26-progress-tracker.md · not built: shared goals with contribution rights and milestones, routine streaks with excused days, the Home tile per tracker, Android · no QA check marked passed.
- `S14-T7a-2026-12-22` · [06T](#d-06t), UI-01 · sections touched: this list · clients affected: web · behaviour: the signed-in web app has real navigation instead of one long page: a bar of destinations (Home, Tasks, Calendar, Groups) in the one order every client uses (Home, Calendar, Tasks, Groups) with the same names and icon paths as the Android bottom bar, shown along the bottom on a phone and under the title on a wide screen, each destination reachable by its address (`#/home`, `#/tasks`, `#/calendar`, `#/groups`) so the back button and a bookmark work; the groups list, New group and Sign out live under Groups, and with no usable group the only place is Groups; Taylor said on 22 December the phone bottom bar is a decent way to get around · tests cover the destination names, order and hash round trip, and the existing 240 accessibility screen views and the home and tasks browser checks run through the bar · not built yet: Chores and Rewards screens (next in this slice), a tablet or TV layout; no QA check is marked passed
- `UI-NAV-2026-12-22` · [06T](#d-06t), UI-01 · sections touched: this list · **shared navigation rule:** every client with a main navigation shows the same destinations in the same order with the same names and icon paths: Home, Calendar, Tasks, Groups (Android bottom bar and web bar; the web bar sits along the bottom on a phone and under the title on a wide screen). The order was settled on 22 December 2026 by following the Android bar as built (Home, Calendar, Tasks, Groups), after the web bar first listed Tasks before Calendar; the Calendar icon path is the Android one. A new destination is added to every client's bar in one change, and chat, budget and the rest are added the same way. Taylor said the phone bottom bar is a decent way to get around and has not named an order, so the order is **Proposed** for Taylor to change · web test pins the order · no QA check is marked passed
- `UI-LAYOUT-2026-12-22` · [06D](#d-06d), UI-01, UI-NAV · sections touched: this list · clients affected: web (Android to match: same list, same order, same permission rule) · privacy impact: none new; the list follows the member's own effective permissions and the server still decides every action · built: Hello card on Home only; Appearance under Groups; Groups as a short permission-aware list with one screen per part at `#/groups/<name>`; off tools shown to Group Admins only; Feed and Board in the Family overview and Grandparent starters (the Family overview named `bulletin`, which is not a catalog tile, so the board was always dropped); titles on the Feed and Board tiles; pending-approval message first · **Proposed**, see docs/decisions/2026-12-22-UI-groups-layout.md · screenshots in /mnt/project-files/screenshots/layout/ · no QA check marked passed.

- `IDEAS-2026-12-13` · owner ideas review Q01–Q15, B01–B11, L01–L15 ([§13](#ideas-review)) · sections touched: §1 launch boundaries, §3 (REQ-09), §6, §7, §8 workspaces and tool index, cross-cutting features, coverage, §10.2, decision finder, §11.4, §12.4, §12.7, §12.8, §12.9, §12.11, §13, §14 · clients affected: all · privacy impact: new sharing, export, handover, camera preview, announcement and location rules, each stated in its workspace and enforced on the server · stored-data impact: new records listed in each affected build contract · checks and evidence: new `QA-…` lines, all not run · remaining uncertainty: none open; slice placements and the Timers preset letters confirmed by the owner on 14 December 2026
- `S02-T1-2026-12-20` · OPEN-07 (c), [02E](#d-02e) · sections touched: §12.4 key mount, QA table (KEY-01) · clients affected: none (server and deployment files) · privacy impact: the master key now lives only on a separate mount, never in the data volume or backups · stored-data impact: none yet (no encrypted data is written until task 2) · checks and evidence: KEY-01 covered by Go tests in `server/cmd/famlogic` and `server/internal/crypto`, run 20 December 2026 on the server · remaining uncertainty: none
- `S02-T2-2026-12-20` · OPEN-07 (c), [02E](#d-02e), [02F](#d-02f) · sections touched: §12.4 envelope encryption, QA table (KEY-02) · clients affected: none (server only) · privacy impact: private and sensitive payloads can be sealed per group and class; a copied database holds only wrapped keys · stored-data impact: migration 0005 adds `group_keys` and `data_keys`; nothing is encrypted yet because no record store exists · checks and evidence: KEY-02 covered by Go tests in `server/internal/crypto` and `server/cmd/famlogic`, run 20 December 2026 on the server · remaining uncertainty: none
- `S02-T3-2026-12-20` · OPEN-07 (c), [02E](#d-02e), [05C](#d-05c) · sections touched: §12.4 backup key and recovery kit, QA table (KEY-03), S02 exit check · clients affected: none (server only; setup screens come with the setup slice) · privacy impact: backups can be sealed under a key that is useless without the kit; the kit is passphrase-protected · stored-data impact: new `backup.key` file on the key mount; no database change · checks and evidence: KEY-03 and the S02 exit check covered by Go tests in `server/internal/crypto`, run 20 December 2026 on the server · remaining uncertainty: none; the owner confirmed the 12-character passphrase minimum on 20 December 2026
- `S03-SETUPPW-2026-12-20` · AUTH-01, [06B](#d-06b) · sections touched: 06B setup password paragraph, QA table (SETUP-01), contracts (`/v1/setup`) · clients affected: all clients with a setup screen (none built yet): ask for the setup password and show a plain notice when `setupEnabled` is false · privacy impact: nobody who merely reaches the server can claim it · stored-data impact: none · checks and evidence: SETUP-01 covered by Go tests in `server/internal/api` and `server/internal/config`, run 20 December 2026 on the server · remaining uncertainty: none
- `S04-T1-2026-12-20` · [02A](#d-02a), [03A](#d-03a) · sections touched: §12.4 groups API (create, list, switch) · clients affected: none yet (server and contracts) · privacy impact: a non-member gets the same answer as a missing group, so group existence is not revealed · stored-data impact: migration 0008 adds `accounts.can_create_groups` (default on) · checks and evidence: Go tests in `server/internal/api/groups_test.go` at the commit of this PR (creator is a Group Admin; permission off gives 403; non-member and missing group both 404); QA-GROUPS not yet passed · remaining uncertainty: the permission's per-role defaults (Adult, Teenager, Grandparent) wait for the roles slice.
- `S04-T2-2026-12-20` · [02A](#d-02a) · sections touched: §12.4 invitations API (create, list, revoke, preview, accept) · clients affected: none yet (server and contracts) · privacy impact: invitations are stored only as hashes; unknown, expired, used and revoked invitations all give the same answer · stored-data impact: migration 0009 adds `invitations` · checks and evidence: Go tests in `server/internal/groups/invitations_test.go` and `server/internal/api/groups_test.go` at the commit of this PR (one-time use, 7-day expiry, two-way race has one winner, non-admins refused, preview does not use the invitation up); QA-GROUPS not yet passed · remaining uncertainty: the 7-day lifetime is proposed; QR invitations with admin approval (IDEA-324) are not built.
- `S04-T3-2026-12-20` · [02A](#d-02a), [03B](#d-03b) · sections touched: §12.4 members list and Group Admin appointment API · clients affected: none yet (server and contracts) · privacy impact: only active members see a member list; outsiders get the same answer as for a missing group · stored-data impact: migration 0010 adds `admin_appointments` (who appointed or removed whom, when) · checks and evidence: Go tests in `server/internal/groups/admins_test.go` and `server/internal/api/groups_test.go` at the commit of this PR (03B acceptance example: founder appoints a second admin then steps down, the remaining admin cannot; two racing demotions leave exactly one admin; unconfirmed change refused; refused changes are not logged); QA-GROUPS not yet passed · remaining uncertainty: the audit log has no reading endpoint yet; Server Admin intervention in an inaccessible group (02A) is not built.
- `S04-T4-2026-12-20` · [06A](#d-06a), [03B](#d-03b) · sections touched: §12.4 archive, reactivate and delete API, purge job · clients affected: none yet (server and contracts) · privacy impact: a purge removes the group, its memberships, invitations, appointment log, journal and keys, and never accounts · stored-data impact: migration 0011 adds deletion columns to `groups`; the purge job runs at start and hourly · checks and evidence: Go tests in `server/internal/groups/closing_test.go` and `server/internal/api/groups_test.go` at the commit of this PR (06A acceptance example: with two admins one cannot finalize alone, the requester cannot approve, a deleted group is restorable inside the recovery period and purged after it, accounts survive; archive keeps content readable and refuses new invitations; configurable recovery period); QA-GROUPS not yet passed · remaining uncertainty: notifying members, moving members' private records to the Personal Archive (02P) and Server Admin intervention need parts that do not exist yet; the recovery period is a server-wide value defaulting to 30 days, with no setting screen yet; archived groups do not yet stop reminders because none exist.
- `S04-T5-2026-12-20` · [03B](#d-03b), 02P · sections touched: §12.4 leave and remove API · clients affected: none yet (server and contracts) · privacy impact: a member who leaves or is removed loses sight of the group at once (404 like a missing group); the departure is written to the group journal so readers can drop open previews and subscriptions · stored-data impact: none (no migration; uses `memberships.removed_at` and the journal) · checks and evidence: Go tests in `server/internal/groups/leaving_test.go` and `server/internal/api/groups_test.go` at the commit of this PR (03B acceptance example: founder leaves after appointing, the remaining admin cannot; removed member can be invited back; last admin may leave a group being deleted); GRP-02 and QA-GROUPS not yet passed · remaining uncertainty: moving a leaver's private records to their Personal Archive (02P) waits for the records and archive slices; GRP-02 suspension and reinstatement as a distinct state (versus remove and re-invite) is not built and needs an owner decision.
- `S04-T6-2026-12-20` · [02Q](#d-02q), GRP-02 · sections touched: 02Q owner decision, §12.4 suspension API · clients affected: none yet (server and contracts) · privacy impact: a suspended member is refused the group's member list and switch (403 with a plain reason); only Group Admins see who is suspended · stored-data impact: migration 0012 adds suspension columns to `memberships` (when, by whom, reason, optional end) · checks and evidence: Go tests in `server/internal/groups/suspension_test.go` and `server/internal/api/groups_test.go` at the commit of this PR (Cedar suspension leaves Lake unaffected, reinstating restores the same membership, optional expiry, suspended members cannot act as admins, a suspended member can still be removed); GRP-02 not yet passed · remaining uncertainty: sessions are per account, so 'fresh login after reinstatement' is not enforced by this change; revoking agent permissions and pausing personal automations wait for those features; suspension does not yet block a member from being appointed Group Admin.
- `S05-T1-2026-12-20` · [03H](#d-03h), [03I](#d-03i), §12.4 · sections touched: §12.4 `contracts/capabilities.yaml` now holds areas and the preset matrix, `policy.Decide`, preset, override and effective-permissions API · clients affected: none yet (server and contracts) · privacy impact: a Group Admin holds every action grant in their own group only; a suspended member holds none; a Deny never strips a Group Admin and overrides never confer admin authority; joiners start on Friend so joining never widens access · stored-data impact: migration 0013 adds `memberships.preset` and `member_overrides` · checks and evidence: Go tests in `server/internal/policy/` and `server/internal/api/policy_test.go` at the commit of this PR (03I acceptance example: allowing board posting for one Younger Child changes nothing else; overrides are per member; authority does not cross groups; expected outcomes written by hand); ISO-01 and ADM-02 not yet passed · remaining uncertainty: **every preset value is Proposed** until the owner approves the preset-by-module matrix, and only six starting areas exist (modules add their own); record-level checks (owner, audience, sharing) sit on top of Decide and come with S05 task 4 and the record slices; the catalog is mirrored to `server/internal/policy/catalog.gen.json` by the contracts generator.
- `S05-T2-2026-12-20` · [03H](#d-03h), [03I](#d-03i) · sections touched: §12.4 group presets, impact preview, reset to Inherit, plain-sentence preview · clients affected: none yet (server and contracts) · privacy impact: any active member can read their group's preset definitions; only Group Admins edit; presets never carry `manage_area` or `operate_device`; one group's edits never touch another's · stored-data impact: migration 0014 adds `group_presets` and `group_preset_grants`, seeded from the catalog the first time a group's policy is read · checks and evidence: Go tests in `server/internal/policy/presets_test.go` and `server/internal/api/policy_test.go` at the commit of this PR (03H acceptance example: preset gains access, Inherit follows, Deny stays blocked, an explicit Allow survives the preset changing back, resetting one grant leaves other overrides; save-as-new leaves the original unchanged); ADM-02 not yet passed · remaining uncertainty: preset values stay Proposed; there is no preset delete or rename yet, and a member's current preset is not yet returned by the members list.
- `S05-T3-2026-12-20` · [OPEN-10](#open-10), AUTH-02, AUTH-04 neighbours · sections touched: §12.4 Server Admin elevation, audit and subject disclosure · clients affected: none yet (server and contracts) · privacy impact: elevation needs the password again, is tied to one session, device and group, slides 15 idle minutes (proposed), ends on sign-out, group switch or device change, and is refused from displays, TVs, agent keys and Steward; every audited private open writes actor, subject, group, record, reason and device; the person whose record was opened can list it at `GET /v1/me/private-access` · stored-data impact: migration 0015 adds `elevations`, `elevation_events` and `private_access_audit` · checks and evidence: Go tests in `server/internal/identity/elevation_test.go` and `server/internal/api/elevation_test.go` at the commit of this PR (ADM-03 steps: reauthenticate, open a private record through `AuditPrivateAccess`, let elevation expire and be refused; display and agent refusal; throttle); ADM-03 not yet passed because no private records exist to open · remaining uncertainty: the optional authenticator-app second factor and recovery codes decided in OPEN-10(b) are NOT built here (password only); the wording and placement of the disclosure are proposed; `AuditPrivateAccess` is the single call every future private-record read under elevation must make.
- `S05-T4-2026-12-20` · [03C](#d-03c), [03D](#d-03d), [03E](#d-03e), [03F](#d-03f), [03G](#d-03g) · sections touched: §12.4 audience, sharing and history rules as tested library code in `server/internal/policy` (no API yet: records use them) · clients affected: none · privacy impact: only currently eligible members are ever returned, so leaving ends access under every audience; history rules only narrow access and unknown record classes stay hidden; a tag grants nothing · stored-data impact: none · checks and evidence: Go tests in `server/internal/policy/audience_test.go` at the commit of this PR, with expected outcomes written out by hand from the spec examples (03C Everyone versus Select all, 03D new-member history, 03E Tag, Share and Assign, 03F levels and custom, 03G conflicts and the administrative-restriction preview, AUD-02 deliberate resolution, AUD-03 stale confirmation); AUD-01 to AUD-03, GRP-01 and ISO-01 are NOT marked passed because they need records, clients and a real server to run end to end · remaining uncertainty: the four sharing tiers are modelled on the shopping-list actions the spec uses, so each module still has to map its own actions to the tiers; the 03D default table covers the classes the spec names, and Group Admin per-member history settings have no storage or API yet; AUD-01 (shared-only authorized display) needs the display device model.
- `OWNER-2026-12-20-REPO` · owner decisions 20 December 2026 · sections touched: §12.4 (preset matrix marked approved), `docs/STATUS.md`, `docs/Decisions.md`, `AGENTS.md`, `docs/agents/Workflow.md`, README · clients affected: none · privacy impact: none · stored-data impact: none (preset `proposed` flags in the catalog are now false) · checks and evidence: contracts check and CI at the commit of this PR · remaining uncertainty: STATUS.md is hand-kept, so it can drift; GitHub wins when they disagree.
- `S05-TOTP-2026-12-20` · [OPEN-10](#open-10) (b) · sections touched: §12.4 elevation now asks for an authenticator-app code when the admin turned one on, and the `/v1/me/totp` endpoints · clients affected: none yet (server and contracts) · privacy impact: the secret is stored sealed under the key hierarchy and never returned after setup; recovery codes are stored as hashes and work once; signing in and elevating never require the app unless the account turned it on · stored-data impact: migration 0016 adds `totp` and `totp_recovery_codes` · checks and evidence: Go tests in `server/internal/identity/totp_test.go` and `server/internal/api/elevation_test.go` at the commit of this PR (RFC 6238 test vectors, optional by default, a half-finished setup locks nobody out, replay refused, recovery code once, disable needs the password, sign-in never needs it) · remaining uncertainty: setup, confirmation and recovery-code screens do not exist yet (no client); the proposed 30-second step with one step of skew and ten recovery codes are engineering defaults; wrong-code throttling reuses the elevation limiter.
- `S06-T1-2026-12-20` · [02E](#d-02e), [02N](#d-02n), §12.5 · sections touched: §12.5 record envelope, revisions, conflict handling and change ids as the `records` package · clients affected: none yet (library only; no HTTP API for records) · privacy impact: private and sensitive payloads, their revisions and their preserved conflict values are sealed per group and class; a private record is readable by its owner only, whatever anyone's role (a Group Admin gets a not-found); records are read through the audience rules and `view`, and written through `create_*` and `edit_*` grants; envelope fields cannot be set by a patch, so ownership cannot be forged · stored-data impact: migration 0017 adds `records`, `record_revisions`, `record_changes` and `record_conflicts` · checks and evidence: Go tests in `server/internal/records/records_test.go` at the commit of this PR (DATA-01: compatible stale edits merge, same-field conflicts keep the newer value and preserve the other for authorized review, forged ownership refused with the last valid state kept; DATA-02: a replayed change id makes one record and one revision; racing saves both survive); DATA-01 and DATA-02 are NOT marked passed because they need external edits and a running client to reproduce end to end · remaining uncertainty: the merge works per top-level field (nested objects conflict as a whole); external Markdown edits (vault bridge) are not connected yet; who may review a private record's conflicts is the owner only (proposed).
- `S13-T1-2026-12-21` · [§12.7 jobs](#delivery), TIME-01 · sections touched: this list and the Jobs bullet in 12.7 · clients affected: none (server library only; nothing calls it yet) · privacy impact: none, it holds no records · stored-data impact: none (the job table is task 2) · engine: `server/internal/jobs` expands RFC 5545 rules (daily, weekly, monthly, yearly with the BY parts listed in its README, EXDATE and RDATE) in a named IANA zone; an occurrence key is its wall-clock start in that zone, so it does not change when daylight saving moves the instant · checks: server unit tests for the RFC 5545 examples, week start, numbered weekdays, last day, leap day, skipped months, windows that skip whole periods, spring-forward gap and fall-back overlap in four hemispheres and a half-hour zone, and rule parsing; TIME-01 is not marked passed (it also needs the job table and the overnight and custom-day-end cases from the Tools and routines slices) · Agent: Claude Code
- `S13-T2-2026-12-21` · [§12.7 jobs](#delivery) · sections touched: this list and the Jobs bullet in 12.7 · clients affected: none (server only) · privacy impact: a source carries a group id and a module's own small payload, never record contents; the group id is handed to the handler so it can scope its work · stored-data impact: migration 0026 adds `job_sources` and `job_runs`; a backup and restore carries them, and after a restore jobs stay paused with the outbound channels until a Server Admin releases the hold · engine: a source is one schedule with a catch-up policy (`run_once`, `skip`, `run_all`) and a grace period; each occurrence becomes one run keyed by its wall-clock start, claimed with a lease, retried with backoff (1 minute doubling, 5 attempts, proposed), and settled only by the engine that still holds the lease · delivery guarantee: a run is recorded once; a handler can be called again if the server stopped mid-run, so handlers dedupe on `Run.Key()` · checks: server tests for no backfill before a source existed, once-only runs across two engines running at the same time, the three catch-up policies after three days down, grace, pausing and resuming, retry and give-up, a panicking handler, a stalled engine whose lease was taken over, a restart, the restore hold, validation and delete; TIME-01 is not marked passed (task 3 adds the simulations) · Agent: Claude Code
- `S13-T3-2026-12-21` · TIME-01 · sections touched: this list · clients affected: none (server only) · privacy impact: none · stored-data impact: none · checks: server simulations drive the job engine with a stepped clock and server restarts through the spring change in New York (a time in the gap) and Berlin, the fall change in New York (a repeated time) and Sydney, and a half-hour change in Lord Howe, and require exactly one run per day with one effect; a server that was offline through the New York gap and reconnects runs the occurrence once under both `run_once` and `run_all`; a leap-day birthday and a last-day-of-month schedule run once in the right places; a handler that is delivered twice after a crash has one effect. **TIME-01 is not marked passed:** the overnight block and custom day end belong to Timelines and routines (S15, S16), which do not exist yet, so only the daylight, leap-date and reconnect parts have results (21 December 2026, server tests, this pull request) · Agent: Claude Code
- `S17-T1-2026-12-21` · [06P](#d-06p), [06Q](#d-06q) · sections touched: this list and the Calendar workspace's implementation notes · clients affected: none yet (server package only, no API until task 2) · privacy impact: a calendar is private unless an audience is named; an event follows its calendar unless given its own audience, so one event can be shared from a private calendar and its recipient gets the event but not the calendar or its other events; reads go through the common record store so nobody sees what the audience rules hide · stored-data impact: none (records in the common store, family `calendar`, payload kinds `calendar` and `event`; no migration) · checks: server tests for private-by-default, sharing one event, inherited audience, validation, expansion across a daylight-saving change, windows and overlaps, single-occurrence edit/move/cancel/reset, series edit with an impact preview, this-and-following split with its own UID and the remaining COUNT, delete and restore; QA-CAL is not marked passed (no clients, invitations, reminders or feeds yet) · Agent: Claude Code
- `S17-T2-2026-12-21` · [06P](#d-06p) · sections touched: this list and the Calendar implementation notes · clients affected: none yet (the web client arrives in a later task) · privacy impact: every read and write goes through the record store's audience rules, and the occurrence list holds only what the caller may read; hiding a layer is stored per membership and never changes access; a member can hide only calendars they can read · stored-data impact: migration 0027 adds `calendar_layers_hidden` · API: calendars (list, create, get, edit, delete), the occurrence window (`GET /v1/groups/{g}/calendar/occurrences`, at most 400 days), layers (`GET` and `PUT /calendar/layers`), and events (create, get, edit with scope `series`, `occurrence` or `following`, delete, restore, and an impact preview) added to `contracts/openapi.yaml` · checks: server tests for hidden layers per member, and an API test through real sign-in covering a private calendar, a shared event, expansion, a bad window, cancelling one date, splitting a series, the impact preview, layers, delete and restore, and a child refused an edit; QA-CAL is not marked passed · Agent: Claude Code
- `S17-T3-2026-12-21` · [06P](#d-06p), [06Q](#d-06q), [Visual contract](#visual-contract) · sections touched: this list and the Calendar implementation notes · clients affected: web · privacy impact: the screens show only what the occurrence list returns, so nothing is hidden by the page; hiding a layer is saved for the member on the server · stored-data impact: none · UI: a Calendar section on the signed-in page with Month, Week, Day and Agenda views, a switch per calendar layer, new calendars, add and change event (a repeating event asks whether to change this date, this and the ones after it, or all of them, and warns before a series change drops single-date edits), cancel one date, delete; no animation, a still dot or bar for each calendar's colour; times show in the viewer's zone and all-day events on their own date · design tokens: `event-colors` added to `contracts/design/tokens.yaml` (eleven names, a light and a dark value each, generated into web CSS and Android constants, every colour tested at 3:1 against every theme's page and card colour) · checks: web unit tests for date arithmetic (month grid, week start for either first day, daylight-saving day, all-day span across zones) and the editor helpers; token contrast tests; typecheck and build; driven in a real browser against a running server with screenshots on the pull request. Week and day views are lists, not hour grids, and the Android screens are not built: QA-CAL is not marked passed · Agent: Claude Code
- `S17-T4-2026-12-21` · [03C](#d-03c), [03F](#d-03f), [03G](#d-03g), [06P](#d-06p) · sections touched: this list and the Calendar implementation notes · clients affected: web · privacy impact: a calendar's sharing now decides who can see and change it and its events; events that follow it update with it; no access hides it entirely; the sharing list is visible only to its owner and managers · stored-data impact: migration 0030 `record_shares`; records move between sealed and plain form when sharing starts or ends · UI: a Sharing dialog per calendar (one choice for everyone, one per person, a line for what each person ends up with) and a share-with-everyone choice on a new calendar; controls the person may not use are not offered, and the server refuses them anyway · QA: not marked passed
- `S17-T5-2026-12-21` · [06Q](#d-06q) · sections touched: this list and the Calendar implementation notes · clients affected: web · privacy impact: an invitee can open only the invited event; the RSVP list is limited to the organiser, editors and invitees; a person answers only for themselves · stored-data impact: migration 0033 `calendar_invites`; an invited event moves from private to shared with the invitee as a reader · UI: an Invitations section in the event editor (who is invited, needed or optional, how each answered, your own answer buttons and extra guests, answer for one date) and an Invitations strip above the calendar for unanswered ones · QA: not marked passed
- `S17-T6-2026-12-22` · [06P](#d-06p), [06Q](#d-06q), [Notifications](#delivery) · sections touched: this list and the Calendar implementation notes · clients affected: web · privacy impact: a reminder names only the event to people who may already open it, through the outbox so permission, mute, quiet hours and preview level are rechecked at send time; sent marks hold ids only · stored-data impact: migration 0035 `calendar_reminders_sent`; a `reminders` list on each event · UI: a Remind choice in the event editor (when it starts, 5, 15, 30 minutes, 1 hour, 1 day, 1 week before) · QA: not marked passed
- `S17-T7-2026-12-22` · [06P](#d-06p), [06R](#d-06r) · sections touched: this list and the Calendar implementation notes · clients affected: web · privacy impact: a download or feed carries only what the person could already read, never guest lists or sharing; a feed secret is a credential, stored only as a hash, shown once, revocable, and checked against the member's membership at every fetch · stored-data impact: migration 0039 `calendar_feeds` · UI: a Download link per calendar, Download .ics in the event editor, and a Feeds dialog to make, copy once and stop feed links · QA: not marked passed
- `S17-T8-2026-12-22` · [06P](#d-06p) · sections touched: this list and the Calendar implementation notes · clients affected: web · privacy impact: the server now makes web requests to addresses people type, so the reader refuses private and local addresses at connect time and on redirects (tests for loopback, link-local, shared ranges and a redirect to a local server); a followed address is shown in full only to managers; followed calendars are private until shared and shareable to view only · stored-data impact: migration 0041 `calendar_sources` · UI: Follow a calendar dialog, an outside marker and Details dialog (last checked, last error, check now, stop following) · QA: not marked passed
- `S17-T9-2026-12-22` · [06P](#d-06p) · sections touched: this list and the Calendar implementation notes · clients affected: web · privacy impact: none beyond T8 · stored-data impact: migration 0042 adds `zone` to `calendar_sources` · UI: an optional time zone on Follow a calendar · QA: not marked passed
- `S17-T10-2026-12-22` · [06P](#d-06p), [03C](#d-03c) · sections touched: this list and the Calendar implementation notes · clients affected: web, server, any CalDAV app · privacy impact: a new way in. App passwords are one per app, long and random, hashed at rest, shown once, stoppable, scoped to calendars only and refused anywhere else (tests: not usable as a login or for the API, wrong user or scope refused, stopped at once); CalDAV applies the app's own permission checks (tests: another person's private calendar is not listed, found, read or written; a view-only share cannot change or delete); guest lists and organiser details are never written · stored-data impact: migration 0043 `app_passwords` · UI: a Calendar apps dialog to make, show once and stop app passwords · QA: not marked passed, and not yet tried with a real calendar app
- `S17-T11-2026-12-22` · [06R](#d-06r) · sections touched: this list and the Calendar implementation notes · clients affected: web, server · privacy impact: a new way in for people with no account. A link is one long random secret per guest, hashed at rest, shown once, expiring and stoppable; the page shows only what the organiser ticked and never the guest list, other events or account details (tests: notes and place hidden unless chosen, no label or organiser name in the page, a stopped, expired, made-up, deleted-event or departed-organiser link all answer 404, a stranger cannot make, list or stop links); no sign-in is accepted or needed on these routes, and a guest's secret opens nothing but its own page · stored-data impact: migration 0051 `event_guest_links` · UI: Guests without an account dialog for organisers; a guest page at `#/guest/<secret>` · QA: not marked passed\n- `S04-JOIN-2026-12-22` · [06B](#d-06b), [02A](#d-02a), [03I](#d-03i) · sections touched: this list; §12.4 invitations API · clients affected: web (Join screen from a `#/join/<token>` link; People card with invite link, pending invitations and role per member) · privacy impact: the join link carries its token in the address hash, so it is not sent in a page request; preview is open to anyone holding a valid token and gives only the group name; a joiner starts on Friend and only a Group Admin sees or changes members' presets · stored-data impact: none (no migration) · UI: new `POST /v1/invitations/join` creates the account, uses the invitation, adds the membership and signs in in one transaction, and a failed part (taken username, weak password, used invitation) creates nothing and leaves the invitation usable · checks and evidence: Go tests in `server/internal/api/groups_test.go` (join, taken username, weak password, reuse, revoke, admin-only preset view) and `web/src/lib/join.test.ts`; hand run through a real server and browser (admin invites, second person joins, admin changes the role) with screenshots in `screenshots/join`; QA-GROUPS not marked passed · remaining uncertainty: an invitation cannot yet carry a starting role or need admin approval (IDEA-324); the 7-day lifetime is still Proposed; Android screens not built.
- `S17-T12-2026-12-22` · QA-CAL · sections touched: this list and the Calendar acceptance list (a pointer to the how-to-test guide only; no check is marked passed) · clients affected: none · privacy impact: none (the guide uses made-up people) · stored-data impact: none · checks: documentation only; links checked · agent: Claude Code
- `S17-T13-2026-12-22` · [06AP](#d-06ap), QA-CAL · sections touched: this list and the Calendar implementation notes · clients affected: none yet (server and API; the web toggle follows when the profiles side is wired) · privacy impact: the layer shows only dates the profiles side returns for that viewer; birthday-only access never carries a year · stored-data impact: none (nothing is stored; no migration) · checks: server tests with a fake source (own dates only, nothing for others, Feb 29, no showing before birth year, layer toggle, source off); contracts regenerated · agent: Claude Code
- `S21-T1-2026-12-22` · [06M](#d-06m), [06N](#d-06n), QA-FEED · sections touched: this list, Family Feed (implementation notes), §12.4 capability catalog (new `feed` area) · clients affected: server and API only (the web feed screen is the next task) · privacy impact: a post is a shared record readable only by members with the feed's view permission; nothing is copied elsewhere · stored-data impact: none (posts use the records store; no migration) · checks: server tests (permissions for posting and removing, expiry, pinning, paging, empty and over-long text) and API tests; contracts and catalog regenerated · agent: Claude Code
- `S21-T2-2026-12-22` · [06M](#d-06m), [06O](#d-06o), [06AP](#d-06ap), QA-FEED, QA-CAL · sections touched: this list, Family Feed and Calendar implementation notes, the tile catalog (new `feed` tile) · clients affected: web (the feed screen and tile, the Birthdays switch); the generated tile catalog reaches Android, which has no feed tile yet · privacy impact: none beyond task 1 (the screen shows only what the server returns for the viewer) · stored-data impact: none (no migration) · checks: web unit tests for day grouping and paging, svelte-check, server tile and API tests, contracts regenerated · agent: Claude Code
- `S21-T3-2026-12-22` · [06O](#d-06o), QA-BOARD · sections touched: this list, Bulletin Board (implementation notes), §12.4 capability catalog (`create_personal` on the board area) · clients affected: server and API only (the web board screen and tile are next) · privacy impact: a notice always takes its board's audience, so only people who can read the board can read its notices; private boards are visible to their maker alone · stored-data impact: none (boards and notices use the records store; no migration) · checks: server tests (private, selected and everyone boards, child permissions, priority and pin order, expiry, bad input, removal) and API tests; contracts and catalog regenerated · agent: Claude Code
- `S21-T4-2026-12-22` · [06O](#d-06o), QA-BOARD · sections touched: this list, Bulletin Board (implementation notes), the tile catalog (new `board` tile) · clients affected: web (the board screen and tile); the generated tile catalog reaches Android, which has no board tile yet · privacy impact: none beyond task 3 (the screen shows only what the server returns for the viewer) · stored-data impact: none (no migration) · checks: web unit tests for ordering and wording, svelte-check, contracts regenerated · agent: Claude Code
- `S17-T14-2026-12-22` · [06P](#d-06p), [06Q](#d-06q), QA-CAL · sections touched: this list and the Calendar implementation notes · clients affected: none new (the calendar a group is made with shows in the existing web calendar) · privacy impact: the Family calendar is shared with everyone in the group, as its name says; a rule for everyone now keeps a record shared with everyone even while its owner is the only member · stored-data impact: none (no migration; existing groups are not changed) · checks: server and API tests (a new group starts with one shared Family calendar, an existing group gains none, a later member reads it) · agent: Claude Code
- `S17-T15-2026-12-22` · [06P](#d-06p), [06O](#d-06o) · sections touched: this list and the Calendar implementation notes · clients affected: web (Polls in the event editor); the API already serves it · privacy impact: a poll on an event follows the event's audience and is re-aligned whenever the event's audience changes, so a person who loses the event loses its polls · stored-data impact: none (no migration) · checks: server test (a child sees an event's poll, then loses it when the calendar is unshared; it fails without the re-align), web svelte-check and vitest · result: local checks passed on this commit (2026-12-22); CI runs on the pull request.
- `S21-T5-2026-12-22` · [06M](#d-06m), [06O](#d-06o), QA-FEED, QA-BOARD · sections touched: this list, Family Feed and Bulletin Board (implementation notes) · clients affected: web (the Feed and Board screens show a form or a Remove button only to people who may use it); Android reads the same new fields · privacy impact: none (the fields repeat what the server already enforces for that viewer; every request is still checked) · stored-data impact: none (no migration) · checks: server tests for who may post, make boards and remove, web unit tests, svelte-check, contracts regenerated · agent: Claude Code
- `S21-T6-2026-12-22` · [06M](#d-06m), QA-FEED · sections touched: this list and the Family Feed implementation notes · clients affected: web (Combined, Posts and Activity views on the Feed screen); the API reaches Android, which has no Activity view yet · privacy impact: Activity is built from the change journal and the source record at the moment someone looks, with the viewer's own permissions, so an entry shows only what they may open and disappears when they lose access; nothing is copied or stored · stored-data impact: none (no migration) · checks: server tests (private records never shown, removed sources drop out, one entry per record, paging), API test, web unit tests, svelte-check, contracts regenerated · agent: Claude Code
- `S21-T7-2026-12-22` · [06M](#d-06m), [06N](#d-06n), QA-FEED · sections touched: this list, Family Feed and Feed history (implementation notes) · clients affected: web (comments and reactions under each post); the API reaches Android, which has no comments or reactions yet · privacy impact: comments and reactions are shared with everyone who can read the post and need the interact permission; automated activity older than 90 days drops out of the Feed view while its source record stays · stored-data impact: none (no migration; comments and reactions are records of the feed family) · checks: server tests (who may comment and react, one reaction per person and kind, removal rules, retention window with the source record kept), API test, web unit tests, svelte-check, contracts regenerated · agent: Claude Code
- `S21-T8-2026-12-22` · [06O](#d-06o), QA-BOARD · sections touched: this list and the Bulletin Board implementation notes · clients affected: web (Ask people to acknowledge it, I have read this, and the publisher's list); the API reaches Android, which has no acknowledgement control yet · privacy impact: an acknowledgement is readable only by the person who gave it and the notice's author; seeing a notice never records anything · stored-data impact: none (no migration; acknowledgements are records of the board family) · checks: server tests (seen is not acknowledged, only the author sees who, twice changes nothing, read-only members cannot), API test, web unit tests, svelte-check, contracts regenerated · agent: Claude Code
- `S21-T9-2026-12-22` · [06O](#d-06o), [06N](#d-06n) · sections touched: this list and the Family Feed implementation notes · clients affected: web (a Polls link under each Feed post); the API already serves it to Android, which has no poll control yet · privacy impact: a poll follows its post's audience; results follow the poll's own setting · stored-data impact: none (no migration) · checks: server test (an adult makes a poll on a post, a younger child votes but cannot make one), web svelte-check and vitest · result: local checks passed on this commit (2026-12-22); CI runs on the pull request.
- `S04-JOIN2-2026-12-22` · [06B](#d-06b), [03I](#d-03i) · sections touched: this list; §12.4 invitations and members API · clients affected: web (People card: starting role and approval choice when inviting, Approve and Decline for people waiting) · privacy impact: someone waiting for approval is a suspended membership, so every access check already refuses them; other members do not see them in the member list; only Group Admins see a member's role and waiting state · stored-data impact: migration 0041 adds `invitations.preset`, `invitations.needs_approval` and `memberships.awaiting_approval_at` · checks and evidence: Go test `TestInvitationStartingRoleAndApproval` in `server/internal/api/groups_test.go` (unknown role refused, role applied on joining, waiting person refused then admitted on approval, hidden from other members); hand run on a real server and browser with screenshots in `screenshots/join` · remaining uncertainty: the QR picture of an invitation for a TV is not drawn (the link, role and approval are built; the TV client and a QR library come later); IDEA-324 QA line not marked passed; 'Decline' removes the membership, so the person can be invited again.
- `S23-T1-2026-12-22` · [06AP](#d-06ap), QA-PROFILES · sections touched: this list, Profiles (implementation notes), §12.4 capability catalog (new `profiles` area) · clients: server and API only (web is S23 task 2; Android follows) · privacy impact: a profile is one card record (everyone in the group) plus one record per section, each with its own audience, so a section a person may not read is absent from every answer, list and change feed; health sections are stored sealed as sensitive; a gift ideas list is refused any audience that includes its subject and is hidden from them even when they are a Group Admin · stored-data impact: no migration; records of family `profiles` in the common record store (backup, recycle bin and versions apply) · checks and evidence: Go tests `profiles` and `TestProfilesAPI` pass (the first and third QA-PROFILES lines are exercised server-side; the check stays not run until a client shows them) · remaining uncertainty: preset values for the `profiles` area are Proposed; Care Cards, pets, contacts, photos, freshness reminders and the Calendar birthday layer are later S23 tasks
- `S23-T2-2026-12-22` · [06AP](#d-06ap), QA-PROFILES · sections touched: this list, Profiles (implementation notes) · clients: web (Profiles card under Groups; phone and wide, light and dark) · privacy impact: none beyond task 1; the web offers no way to include a gift list's subject as a reader and never lists a section the server did not return · stored-data impact: none · checks and evidence: `web/e2e/profiles.mjs` (mocked API) passes, vitest and typecheck pass; QA-PROFILES stays not run (needs a real server and the sitter card) · remaining uncertainty: edit buttons are shown to everyone and the server refuses with a plain message when the grant is missing; photos, Care Cards, pets and contacts are later tasks
- `S23-T3-2026-12-22` · [06AP](#d-06ap), QA-PROFILES · sections touched: this list, Profiles (implementation notes), §12.4 API · clients: server, API and web (Care Cards block on a card, recipient page at `#/care/<secret>`) · privacy impact: a card is a link whose secret is stored only as a hash and shown once; it names exact details, never gift ideas; the recipient needs no account and an unknown, expired or revoked secret all answer the same 404; what is shown is read live from the profile, so a deleted detail or profile disappears; every opening is logged; printing is off unless chosen, with a warning that printed copies cannot be recalled · stored-data impact: migration 0045 (`care_cards`, `care_card_access`) · checks and evidence: Go tests `TestCareCards` and `TestProfilesAPI`, `web/e2e/profiles.mjs`; the sitter-card lines of QA-PROFILES are exercised, the check stays not run until run against a real server and device · remaining uncertainty: the 90-day cap, the 2-day default and the one-link-per-recipient model are Proposed; the access log records time only, not device
- `S23-T4-2026-12-22` · [06AQ](#d-06aq), QA-PETS · sections touched: this list, Profiles (implementation notes), §12.4 API · clients: server, API and web (pets under Profiles, care log on a pet's card, memorial) · privacy impact: the vet section is sealed and limited like health; the care log shows names and times to anyone who can see the card · stored-data impact: migration 0046 (`pet_care_log`), `species` and `memorial` on the profile record · checks and evidence: Go tests `TestPets` and `TestProfilesAPI`, `web/e2e/profiles.mjs`; QA-PETS stays not run: the vet-visit-to-calendar line needs the calendar link, and nothing has run against a real server and device · remaining uncertainty: the feeding windows (3 hours, 6 hours) and "any card viewer may log care" are Proposed
- `S23-T5-2026-12-22` · [06AR](#d-06ar), QA-CONTACTS · sections touched: this list, Profiles (implementation notes), §12.4 API, capability catalog (`profiles` gains `create_personal`) · clients: server, API and web (Contacts card under Groups) · privacy impact: notes are stored as a separate private record so they cannot reach other readers by any route; a contact link shows only profiles the reader may already read; vCard export leaves notes out unless asked · stored-data impact: none beyond records (no migration) · checks and evidence: Go tests `TestContacts`, `TestVCard`, `TestProfilesAPI`, `web/e2e/contacts.mjs`; QA-CONTACTS stays not run: tile tap and revoked-tile checks need the Home contact tile, and nothing has run against a real server and device · remaining uncertainty: `create_personal` for adults, teenagers, older children and grandparents is Proposed; matching by last nine digits of a phone number is Proposed
- `S12-T1-2026-12-22` · [02L](#d-02l), DATA-01, [OPEN-09](#open-09) · sections touched: this list, §8 Vault bridge (implementation notes), §12.4 API · clients: server, API and web (Vault card for Group Admins) · privacy impact: only tasks shared with everyone are written to disk, readable by anyone with access to the vault folder; private and sensitive records and tasks shared with chosen people are never written; edits run as a chosen editor under that person's permissions; a forged owner, status or audience line changes nothing · stored-data impact: migration 0053 (`vault_files` with the content as last written, `vault_settings`, `vault_review`); a vault folder with notes and `_Review` copies · checks and evidence: Go tests in `internal/vault` (mirroring rules, an added line applied, forged fields ignored, malformed notes restored, stale merge and clash kept, rename, same title, removal, unknown metadata, path safety, the watcher) and `TestVaultSettingsAPI`; `web/e2e/vault.mjs`; DATA-01 and the 02L acceptance example run on the server side only, not yet against a real vault in Obsidian · remaining uncertainty: mirroring only `everyone` audiences, the one editor per group, the 20-second timed pass and 700 ms settle, and rewriting a note after any applied edit are Proposed
- `S23-T6-2026-12-22` · [06AP](#d-06ap), IDEA-142, QA-PROFILES · sections touched: this list, Profiles (implementation notes), settings catalog (`profiles.size_reminders`) · clients: server (weekly job and setting); the notice shows through the existing notification outbox on web and Android · privacy impact: the notice carries the card id and never a size; recipients must be able to read the sizes section; a person can turn it off · stored-data impact: migration 0053 (`profile_size_reminders`) · checks and evidence: Go test `TestSizeReminders` (fresh sizes quiet, opt-out, one reminder per period, restart and repeat safe, a changed size is fresh again) · remaining uncertainty: six months, three months between reminders and the weekly Monday 09:00 UTC sweep are Proposed; there is no settings screen for the opt-out yet
- `S23-T7-2026-12-22` · [06AP](#d-06ap), IDEA-084 · sections touched: this list, Profiles (implementation notes) · clients: server only (the Calendar layer is built by the calendar thread against this provider) · privacy impact: only dates on cards or contacts the viewer can already read, nothing copied into events, no year unless the card has one, memorial pets left out · stored-data impact: none · checks and evidence: Go test `TestSignificantDates` · remaining uncertainty: the provider shape was agreed with the calendar thread and is Proposed; anniversaries and adoption dates are not modelled
- `S23-T8-2026-12-22` · [06AP](#d-06ap), QA-PROFILES · sections touched: this list, Profiles (implementation notes), §12.4 API, stored files · clients: server, API and web (crop, keep and show photos for people and pets; Android to follow) · privacy impact: a photo is readable by whoever may read the card, through the stored files service; the old file is deleted when replaced · stored-data impact: records and stored files, no migration; the stored files service gains `ForgetAttached` · checks and evidence: Go tests `TestCardPhotoReplaceRemoveAndWhoMaySeeIt`, `TestProfilesAPI`, `web/e2e/profiles.mjs` · remaining uncertainty: none
- `S27-T1-2026-12-22` · [06AE](#d-06ae), [06AF](#d-06af), [06AG](#d-06ag), [06AH](#d-06ah), QA-MAINT, QA-ASSET, QA-VEH · sections touched: Maintenance (implementation notes), §12.4 API, capability catalog (`maintenance`, `maintenance_costs`) · clients: server, API and web (Maintenance card under Groups) · privacy impact: costs sit in their own record family and permission area, so no amount reaches a reader without it, in the detail, history or totals; tested over HTTP · stored-data impact: records only (no migration) · checks and evidence: Go tests `TestMetersRulesAndDue`, `TestRemindersAreKeyedAndRuleOffStopsThem`, `TestCostsFollowTheirOwnPermission`, `TestRenameMoveAndArchiveKeepHistory`, `TestMaintenanceAPI`, `web/e2e/maintenance.mjs`; QA-MAINT, QA-ASSET and QA-VEH stay not run: the fuel entry, documents and QR checks need later tasks, and nothing has run against a real server and device · remaining uncertainty: the preset values, the lead times and the one-meter-history rule are Proposed
- `S27-T2-2026-12-22` · [06AF](#d-06af), QA-HOUSE · sections touched: this list, Maintenance (implementation notes) · clients: server only (the job) · privacy impact: a reminder is made as the member who planned the job, so it can never exceed that person's permissions, and carries only the job and asset names, never a cost · stored-data impact: none (job source `maintenance.remind` in the existing job tables) · checks and evidence: Go tests `TestRemindersAreKeyedAndRuleOffStopsThem`, `TestSweepMakesOneRealTask`; QA-HOUSE stays not run: it needs the home care features · remaining uncertainty: the 06:00 UTC time and the plan-maker acting as the creator are Proposed
- `S27-T3-2026-12-22` · [06AF](#d-06af), QA-HOUSE · sections touched: this list, Maintenance and Home care (implementation notes), §12.4 API · clients: server, API and web (What the home has, on a home asset) · privacy impact: none beyond Maintenance; the same permissions apply · stored-data impact: records only (a rule remembers the feature that planned it) · checks and evidence: Go tests `TestHomeFeaturesPlanOnceAndUntickKeepsHistory`, `TestMaintenanceAPI`, `web/e2e/maintenance.mjs`; QA-HOUSE stays not run: the trash day and calendar checks need later tasks, and nothing has run against a real server and device · remaining uncertainty: the feature list and intervals are Proposed
- `S27-T4-2026-12-22` · [06AG](#d-06ag), QA-VEH · sections touched: this list, Maintenance and Vehicles (implementation notes), §12.4 API · clients: server, API and web (Expires on an asset) · privacy impact: none beyond Maintenance; renewal costs are not stored here, so they cannot bypass the cost permission · stored-data impact: records only · checks and evidence: Go tests `TestRenewalsRemindOnceAndKeepHistory`, `TestMaintenanceAPI`, `web/e2e/maintenance.mjs`; QA-VEH stays not run: the fuel entry and driver card checks need later tasks · remaining uncertainty: the 30-day lead and the kinds list are Proposed
- `S26-T1-2026-12-22` · [06AK](#d-06ak), QA-MEETING · sections touched: Family Meetings (implementation notes), §12.4 API (`/v1/groups/{groupId}/meetings`), capability catalog (`meetings`), Tools catalog (family meetings now built) · clients: server, API and web (Family meetings under Tools); Android to match · privacy impact: a meeting is shared with the group; taking a job needs only interact and grants nothing else; no personal lists are opened · stored-data impact: records only, no migration · checks and evidence: Go tests `TestEndMakesEachAcceptedTaskOnce`, `TestEndAfterAFailureFinishesTheRest`, `TestAssigneesAndTheToolSwitch`, `TestMeetingsAPI`, `web/e2e/meetings.mjs`; QA-MEETING stays not run: the offline reconnect check needs the Android outbox, and votes are not built · remaining uncertainty: the preset values are Proposed
- `S22-DIET1-2026-12-22` · [dietary](#dietary), IDEA-125, QA-MEALS · sections touched: Meals (implementation notes), §12.4 API (`/v1/groups/{groupId}/dietary-tags`, `dietary-check`), capability catalog (`dietary`) · clients: server and API (web and the meal plan use it next) · privacy impact: tags are sealed and gated by their own area, separate from Health; a person who may not view tags cannot run the check; nothing is shown on a display · stored-data impact: records only, no migration · checks and evidence: Go tests `TestTagsAndTheCheck`, `TestDietaryAPI` · remaining uncertainty: preset values and the starting food group lists are Proposed
- `S27-T13-2026-12-22` · [06AE](#d-06ae), [06AG](#d-06ag) · sections touched: Maintenance (implementation notes), §12.4 API (`GET …/maintenance/due`) · clients: server and API (the web Home tile uses it next) · privacy impact: none; only assets the reader can see · stored-data impact: none · checks and evidence: Go tests `TestDueAcrossAssets`, `TestMaintenanceAPI` · remaining uncertainty: none
- `S22-DIET2-2026-12-22` · [dietary](#dietary), IDEA-125 · sections touched: Meals (implementation notes) · clients: web (Food on the profile card) · privacy impact: none new; the server still decides who sees or adds a tag · stored-data impact: none · checks and evidence: `web/e2e/profiles.mjs` · remaining uncertainty: none
- `S26-T2-2026-12-22` · [06AK](#d-06ak), [XC-POLLS](#xc-polls), QA-MEETING · sections touched: Family Meetings (implementation notes) · clients: web (Votes on a meeting) · privacy impact: a poll follows the meeting's audience and the poll's own results setting · stored-data impact: none · checks and evidence: Go test `TestMeetingVotesUseSharedPolls`, `web/e2e/meetings.mjs` · remaining uncertainty: none
- `S26-T3-2026-12-22` · [06AK](#d-06ak), IDEA-220, IDEA-221, QA-MEETING · sections touched: Family Meetings (implementation notes), §12.4 API (`/v1/groups/{groupId}/meetings/settings`, `chair` on a meeting, `standing` and `carried` on a topic, state `skipped`) · clients: server, API and web (Set up, Chair); Android to match · privacy impact: none new; setting up needs edit on shared meetings; the chair gains presenter authority on one meeting only · stored-data impact: records only (a settings record in the meetings family), no migration · checks and evidence: Go tests `TestRecurringItemsCarryOverAndTheRotatingChair`, `TestMeetingsAPI`, `web/e2e/meetings.mjs` · remaining uncertainty: the chore picker lists chores with open occurrences; carry-over only looks at meetings dated before the new one, both Proposed
- `S22-DIET3-2026-12-22` · [dietary](#dietary), IDEA-125, QA-MEALS · sections touched: Dietary integration (implementation notes), §12.4 API (`event` and `guest` on a dietary tag; `event:<id>` as a diner in the check) · clients: server, API and web (Note a food need on a guest's answer); Android to match · privacy impact: guest notes are sealed like all dietary tags and follow the same permissions, and need the right to change the event · stored-data impact: records only, no migration · checks and evidence: Go tests `TestGuestTagsEndWithTheEvent`, `TestDietaryAPI` · remaining uncertainty: a manual step rather than automatic parsing is Proposed
- `S27-T12-2026-12-22` · [06AF](#d-06af), [06AG](#d-06ag) · sections touched: Maintenance (implementation notes), §12.4 API (`POST …/rules/{ruleId}/change`, rule fields `effectiveFrom`, `effectiveUntil`, `replaces`) · clients: server, API and web (Change schedule on a due job); Android to match · privacy impact: none · stored-data impact: records only, no migration · checks and evidence: Go tests `TestScheduleChangeIsProspective`, `TestMaintenanceAPI`, `web/e2e/maintenance.mjs` · remaining uncertainty: counting a use-based change from the meter now is Proposed
- `S27-T11-2026-12-22` · [06AG](#d-06ag), IDEA-201 · sections touched: Maintenance (implementation notes) · clients: web (QR code and Print the label on an asset; asset links open the asset after sign-in) · privacy impact: the code holds a link only and grants nothing; the server decides what is shown · stored-data impact: none, no migration · checks and evidence: web unit test `asset links` in `features.test.ts`, `web/e2e/maintenance.mjs` (label, link opens the asset) · remaining uncertainty: the label size (6 cm wide) is Proposed
- `S27-T10-2026-12-22` · [06AG](#d-06ag), [06AI](#d-06ai), QA-FUEL · sections touched: Maintenance (implementation notes), §12.4 API · clients: server, API and web (warranty kind, Remove on the last fill-up) · privacy impact: none · stored-data impact: records only, no migration · checks and evidence: Go tests `TestFuelEconomyFullToFullWithPartialAndMixedUnits`, `TestMaintenanceAPI`, `web/e2e/maintenance.mjs` · remaining uncertainty: none
- `S27-T9-2026-12-22` · [06AF](#d-06af), QA-HOUSE · sections touched: Maintenance and Home care (implementation notes), §12.4 API · clients: server, API and web (Collection days on a home) · privacy impact: none; the calendar entry follows the chosen calendar's own audience · stored-data impact: records only, no migration; creates calendar events through the calendar service · checks and evidence: Go tests `TestBinDaysMakeAndRetireTheCalendarEntry`, `TestMaintenanceAPI` (real calendar), `web/e2e/maintenance.mjs`; QA-HOUSE stays not run: the chore and filter-change checks need later tasks · remaining uncertainty: the reminder choices are Proposed
- `S27-T8-2026-12-22` · [06AI](#d-06ai), QA-FUEL · sections touched: Maintenance (implementation notes), §12.4 API, capability catalog (`fuel`) · clients: server, API and web (Fuel and mileage on a vehicle; Android to follow) · privacy impact: new separate permission area; no access shows no log and no price · stored-data impact: records only, no migration · checks and evidence: Go tests `TestFuelEconomyFullToFullWithPartialAndMixedUnits`, `TestMaintenanceAPI`, `web/e2e/maintenance.mjs`; QA-FUEL stays not run: it also needs the display-unit switch and the Budget link · remaining uncertainty: the `fuel` presets are Proposed
- `S27-T7-2026-12-22` · [06AG](#d-06ag), QA-VEH · sections touched: Maintenance (implementation notes), §12.4 API, capability catalog (`vehicle_card`) · clients: server, API and web (card and glovebox sheet; Android to follow) · privacy impact: new separate permission area; lines stored sealed; a line is on the card or sheet only when chosen; no access shows nothing · stored-data impact: records only, no migration · checks and evidence: Go tests `TestVehicleCardIsSeparateSealedAndChosenFieldByField`, `TestMaintenanceAPI`, `web/e2e/maintenance.mjs`; QA-VEH stays not run: the offline check needs the Android client · remaining uncertainty: the `vehicle_card` presets are Proposed
- `S27-T6-2026-12-22` · [06AG](#d-06ag), QA-MAINT · sections touched: Maintenance (implementation notes), §12.4 API, stored files · clients: server, API and web (Remove a document) · privacy impact: none; removal follows the same permissions as the document's family · stored-data impact: the file sweep now also deletes attached files whose record no longer exists · checks and evidence: Go tests `TestSweepRemovesFilesOfRecordsRemovedForGood`, `TestDocumentsLinkSearchAndReceiptsFollowCosts`, `TestMaintenanceAPI`, `web/e2e/maintenance.mjs` · remaining uncertainty: none
- `S27-T5-2026-12-22` · [06AG](#d-06ag), QA-MAINT · sections touched: this list, Maintenance (implementation notes), §12.4 API · clients: server, API and web (Documents on an asset) · privacy impact: receipts follow the maintenance cost permission; other documents follow the asset; files are stored and opened through the group's stored files service, never by path · stored-data impact: records only, no migration · checks and evidence: Go tests `TestDocumentsLinkSearchAndReceiptsFollowCosts`, `TestMaintenanceAPI`, `web/e2e/maintenance.mjs`; QA-MAINT stays not run: the offline card and QR checks need later tasks · remaining uncertainty: the kinds list is Proposed
- `S35-T1-2026-12-22` · [§12.11](#ops-plan), [05D](#d-05d), REST-01, QA-OPS · sections touched: this list and §12.11 · clients affected: none (server command line, deploy files and docs) · privacy impact: backups stay sealed with the separate backup key; the recovery kit passphrase is read from an environment variable, never a command line; restore refuses until the keys are back and never overwrites a database · stored-data impact: none (no migration); a daily sealed backup is written to the data folder's `backups` folder and the newest 14 kept (Proposed, `FAMLOGIC_BACKUP_KEEP`, 0 turns it off) · tools: `famlogic backup --stdout`, `restore -`, `kit export`, `kit import`, `release-outbound`; `tools/ops/restore-drill.sh` · docs: [`docs/Install.md`](Install.md) · QA: the drill ran on the built binary with made-up Cedar data; QA-OPS and REST-01 are not marked passed (no admin console, vault or attachments yet, and the Docker steps have not been run on a real Docker host)
- `S35-T3-2026-12-22` · [§12.11](#ops-plan), [05C](#d-05c), OPEN-07, REST-01 · sections touched: this list and §12.4 setup kit step · clients affected: web (Android setup screen still to do) · privacy impact: the kit is made only in Server Admin Mode (password again), sent `no-store`, never stored or logged, and the passphrase never appears in a response (tests for member, non-elevated admin, wrong passphrase, another server's kit, not-a-kit) · stored-data impact: one `instance_state` key, no migration · API: `GET/POST /v1/recovery-kit`, `POST /v1/recovery-kit/confirm` · UI: Save your recovery kit screen · QA: REST-01 not marked passed
- `S35-T4-2026-12-22` · [06BD](#d-06bd), QA-OPS · sections touched: this list and the 06BD built note · clients affected: web (Android later) · privacy impact: facts about the server only, no family records; every call needs Server Admin Mode on the server (tests for signed out, member, and an admin without the mode); `Me.serverAdmin` only decides which card is shown · stored-data impact: two `instance_state` keys (last backup check, who released the hold), no migration · API: `GET /v1/server/status`, `POST /v1/server/backups/check`, `POST /v1/server/outbound/release` · UI: This server card in Groups, for Server Admins · remaining: no general admin audit log yet (the spec asks for one); updates, connected clients and integrations are not on the page · QA: not marked passed
- `S35-T5-2026-12-22` · [05D](#d-05d), REST-01, QA-OPS · sections touched: this list and §12.4 backup key and recovery kit · clients affected: none (server and docs) · privacy impact: the vault and blob folders are sealed in the same archive under the backup key; restore refuses any entry that is not a plain file under `db/`, `vault/` or `blobs/` or that tries to leave the folder, links are never archived, and a restore never writes over a non-empty vault or blob folder (tests for each) · stored-data impact: archive format changed from the bare database to a sealed tar (`db/famlogic.db`, `vault/…`, `blobs/…`); old archives are recognised by the SQLite header and still restore and verify; no migration · agreed with the vault thread (S12): the notes and the `_Review` copies live only on disk and travel in the archive · QA: not marked passed
- `S35-T6-2026-12-22` · [backup destinations](#backup-destinations), IDEA-340, QA-OPS · sections touched: this list and the backup destinations note · clients affected: web (Android later) · privacy impact: copies are the sealed archive, so a destination holds nothing readable; the folder must exist (a missing drive is reported unavailable and never created, so nothing lands on the system disk by mistake), may not be inside the data or key folders, and a copy is opened with the backup key before it counts; every call needs Server Admin Mode on the server (tests for signed out, member, admin without the mode); forgetting a destination never deletes its backups · stored-data impact: migration 0050 backup_destinations · API: `/v1/server/backup-destinations` list, create, change, forget, run · UI: Copies of your backups card under This server · built: folder destinations (a second disk, a mounted network share, a USB drive); not built: SFTP, S3-compatible storage, bandwidth limits, immutability, monthly isolated restore tests · QA: not marked passed
- `S35-T7-2026-12-22` · [backup destinations](#backup-destinations), IDEA-340, QA-OPS · sections touched: this list and the backup destinations note · clients affected: web (Android later) · privacy impact: SFTP passwords, private keys and S3 access keys are sealed with the server's keys (group `server`, class `backup-destination`, bound to the destination id), kept out of the settings column, never sent to any client (the API returns only `hasSecret`), and a test checks they are not in the clear in either column; an SFTP server's host key is recorded when it is added and every later connection must match (test with a different server answering at the same address); S3 requests are signed with version 4 and plain http is accepted only for an address on the person's own network; archives are already sealed, so a remote place holds nothing readable · stored-data impact: migration 0052 rebuilds `backup_destinations` with `config` and `secret` columns · built: SFTP (password or private key), S3-compatible storage (single-request upload, so bounded by the service's largest single upload, 5 GB on AWS) · not built: resumable or multipart uploads, bandwidth limits, immutability settings, monthly isolated restore tests · QA: not marked passed
- `S35-T8-2026-12-22` · [backup destinations](#backup-destinations), QA-OPS · sections touched: this list · clients affected: none (the server administration card already shows the result) · privacy impact: none; the check opens the newest backup with the backup key in a scratch folder that is removed afterwards and reads no family record · stored-data impact: none (reuses the `backup_verified` state) · built: the newest backup is opened and checked by itself when no check has happened for 30 days (looked at every six hours, so a server that was off catches up), the result is shown where the manual check shows it, and the console warns when no check has happened for 40 days · not built: restoring into a second running copy and comparing record counts, a restore test for each backup destination · QA: not marked passed
- `S35-T11-2026-12-22` · [§12.4](#capabilities), [§12.9](#slices) · sections touched: this list, the repository layout and the capability notes in §12.4 · clients affected: none (the generated catalog has the same content) · privacy impact: none; a check proves the catalog built from the split files is the same as before, and the linter still refuses a preset that grants `manage_area` or `operate_device` · stored-data impact: none · built: `contracts/capabilities.yaml` is now `contracts/capabilities/` with `actions.yaml`, `presets.yaml` and one file per area holding that area's preset grants, so a module adding an area adds one file; the linter and generator read the folder · not built: the same split for the spec's own review-record list · QA: not marked passed
- `S35-T9-2026-12-22` · [server health tile](#remote-access), IDEA-341, QA-OPS · sections touched: this list and the tile catalog · clients affected: web (Android gets the catalog entry and can add the tile later) · privacy impact: the new `GET /v1/server/health` answers only Server Admins (everyone else gets 403, tested) and returns whether anything needs attention, a count and when the newest backup was made, never the sentences, which stay behind Server Admin Mode · stored-data impact: none · built: the `server.health` tile at 2x1 and 2x2, offered in the add list to Server Admins only · not built: tapping the tile to open the This server card, placing it in a starter template · QA: not marked passed
- `S35-T10-2026-12-22` · [guided remote access](#remote-access), IDEA-343, [§12.11](#ops-plan) · sections touched: this list · clients affected: none · privacy impact: the guide tells people to keep the server off the public internet where they can, never to forward the server's port, never to click through a certificate warning and never to share the setup password, kit, keys or tokens when asking for help · stored-data impact: none · built: a written remote access guide (`docs/RemoteAccess.md`) comparing home network only, Tailscale, WireGuard, a reverse proxy and a tunnel, with Caddy and Tailscale examples and troubleshooting; a TrueNAS and NAS section in the install guide; a CI step that builds the server for ARM64 · not built: the in-app guide in setup and the This server card, reachability, DNS and certificate diagnostics, sanitized reports, QR pairing for addresses; the TrueNAS and ARM64 steps have not been tried on real machines · QA: not marked passed
- `S35-T12-2026-12-22` · [§12.11](#ops-plan), IDEA-344, QA-OPS · sections touched: this list and the demo mode note · clients affected: web (a banner on every screen of a demo server; `GET /v1/setup` gains an optional `demo` flag so Android compiles unchanged) · privacy impact: the demo has only made-up people, its own folders and keys, no push, no outside calendar reads, no backups, and its outbound hold cannot be released (409); it wipes only folders that are empty or carry its marker, so it cannot erase a real install (tested) · stored-data impact: none · built: `FAMLOGIC_DEMO=1`, a seeded Cedar demo family (Jules, Sam, Robin, Pat with preset roles and four shared tasks), a reset to the baseline at every start, `deploy/demo/docker-compose.yml` on port 8091, a section in the install guide · not built: a fuller seeded history (events, chores, a year of data) from the synthetic family generator, a reset button inside the app, scenario choice · QA: not marked passed
- `S35-T13-2026-12-22` · [§12.8](#ci-release), REQ-08 · sections touched: this list and the §12.8 table · clients affected: server image, Android (version numbers only) · privacy impact: none; the dev signing key is made and kept by Taylor and reaches CI only as repository secrets, never the repository or a chat; agents never hold it · stored-data impact: none · built: `dev-release.yml` (rehearsal on pull requests, publishing only by hand on `main`), a multi-arch image build without emulation of the compiler, `deploy/install.sh` and `deploy/docker-compose.release.yml` for a one-line install and update, `versionCode` and `versionName` taken from the build, install and Obtainium notes in `docs/Install.md` · not built: the server offering the matching app version and the app updating itself (needs the install-apps permission and an update check that never assumes silent install, REQ-08), a full `release.yml` (S37) · checks: the installer ran against stub `docker` and `curl` (fresh and repeat run); the workflow runs as a rehearsal on its own pull request; nothing published · Agent: Claude Code
- `FILES-T1-2026-12-22` · [§12.2](#repo-layout), [02M](#d-02m), IDEA-201 (foundation only) · sections touched: this list · clients affected: none yet (API only; modules and screens add uploads) · privacy impact: each file is sealed with its own random key, wrapped by the group's data key and cleared on delete so the bytes cannot be read again from an old backup; a file is readable only by its uploader until a module attaches it to a record, then only by whoever may read that record (anyone else, in any group, gets not found; tested); the server decides the kind from the bytes and accepts only JPEG, PNG, GIF, WebP, PDF and plain text that does not open like markup, and serves files with the server's type, nosniff and a sandboxing policy · stored-data impact: migration 0060 adds `blobs`; files live under `blobs/` and are already in backups and restores · built: upload, download and delete of one's own pending upload, attach and forget for modules, a 25 MiB limit (Proposed), 20 waiting uploads per person, a daily sweep of unused uploads, closed groups' files and stray files · not built: thumbnails, picture metadata stripping, per-group storage limits, virus scanning, resumable uploads, a screen · QA: not marked passed
- `XC-POLLS-T1-2026-12-22` · [XC-POLLS](#xc-polls), IDEA-061 (foundation only) · sections touched: this list · clients affected: none yet (API only; each host adds its poll control) · privacy impact: a poll follows its host's audience, so anyone who cannot read the host cannot see, list or vote in the poll (tested); in an anonymous poll the stored voter is a one-way hash and no call returns who voted for what, to admins or anyone (tested) · stored-data impact: migration 0061 adds `poll_votes`; poll questions and options are sealed records in the `polls` family, so backups and restores already cover them; permanent delete removes the votes · built: polls on a record or on a registered kind of item (the meals thread registers `meal`), create on a host, list on a host, get, vote and change or withdraw a vote until close, participant-added options, close by hand or at a closing time, delete, results always or after you vote or after close, single or multiple choice, anonymity, polls capability area (Proposed grants), canVote, canClose and canMake so screens offer only what will work · not built: closing notification, send the result to Meal Planner or Calendar, participation requests, host screens, chat polls · QA: not marked passed
- `S24-T1-2026-12-22` · [06AX](#d-06ax), [04A](#d-04a), QA-DISPLAY · sections touched: this list · clients affected: server and API (web next) · behaviour: a display profile is a named, editable set of pages (the same grid and tile catalog rules as Home), page rotation, time-and-day page rules that may run overnight, automatic dimming with a night mode, a text scale, portrait or landscape and the persistent Timeline bar (a Timeline shared with the group, never a private one). Profiles are versioned and can be duplicated without changing the original. A registered display has its own permissions for an unidentified viewer (modules it may show, adding groceries, timers) independent of any account; personal tiles and server, group, vault, budget and health content can never be placed on one. Preview as unidentified viewer uses the screen's own permissions and lists each tile left out with the reason. Adults make and edit profiles; only Group Admins register screens. Pairing a device to a registered display, remote lock, offline content, identification on the screen and the Timeline and routine content are not built. No QA check is marked passed.
- `XC-POLLS-T1-2026-12-22` · [XC-POLLS](#xc-polls), IDEA-061 (foundation only) · sections touched: this list · clients affected: none yet (API only; each host adds its poll control) · privacy impact: a poll follows its host's audience, so anyone who cannot read the host cannot see, list or vote in the poll (tested); in an anonymous poll the stored voter is a one-way hash and no call returns who voted for what, to admins or anyone (tested) · stored-data impact: migration 0061 adds `poll_votes`; poll questions and options are sealed records in the `polls` family, so backups and restores already cover them; permanent delete removes the votes · built: polls on a record or on a registered kind of item (the meals thread registers `meal`), create on a host, list on a host, get, vote and change or withdraw a vote until close, participant-added options, close by hand or at a closing time, delete, results always or after you vote or after close, single or multiple choice, anonymity, polls capability area (Proposed grants: adults make polls, everyone who can see one votes; making one also needs the posting permission of the host's area, so teenagers cannot make one on the Bulletin Board by default, per Taylor 22 December), canVote, canClose and canMake so screens offer only what will work · not built: closing notification, send the result to Meal Planner or Calendar, participation requests, host screens, chat polls · QA: not marked passed
- `XC-POLLS-T3-2026-12-22` · [XC-POLLS](#xc-polls), UI-01 · sections touched: this list · clients affected: web · privacy impact: none new; the screen shows only what the server returns (results, voter names and controls all come from the server, which decides each) · stored-data impact: none · built: a poll control that any host screen can embed (vote by tapping, change until close, add an option, close, make a poll with single or multiple choice, anonymity, results setting and closing time), now shown under each board on the Bulletin Board screen; checked by hand on a phone-width screen with a made-up adult and child · not built: Android, other hosts (Feed, events, meals, meetings), closing notification, send-the-result actions · QA: not marked passed
- `S25-T1-2026-12-22` · [06AZ](#d-06az), QA-LAUNCHER, UI-01 · sections touched: this list · clients affected: server, web contract, Android core · behaviour: launcher rules engine, devices, policies, grants, requests, evaluation and usage, with 28 shared cases run in Go and Kotlin. No QA check is marked passed.
- `S25-T2-2026-12-22` · [06AZ](#d-06az), QA-LAUNCHER, UI-01 · sections touched: this list · clients affected: Android · behaviour: the launcher is a HOME app with one gate for every way to open an app, an app drawer, a closed-app screen that gives reasons and lets the person ask, a calm page at bedtime, and rules kept for offline use. Screenshot tests run in CI. Device-level enforcement and screen time are not proven on an emulator. No QA check is marked passed.
- `S24-T3-2026-12-22` · [06AX](#d-06ax), [06B](#d-06b), QA-DISPLAY, TV-01 · sections touched: this list · clients affected: server, web · privacy impact: a screen is its own principal with a token that reaches one route and never an account; it receives only tiles its viewer permissions allow, and is locked, unpaired or retired at once from Family Display · stored-data impact: `display_pairings` holds hashes of the code, the screen's secret and its token · behaviour: pairing by an eight-digit code a Group Admin enters (15 minutes or first use), one screen per display, a browser screen at `#/screen` with rotation, time rules, dimming, night mode, remote keys, the day bar and the clock tile; shared schedule cases run in Go and the browser · not built: content for tiles other than the clock, picture frame, Immich, Android TV app · checks: server tests (approval rights, one use, expiry, replacement, lock, retire, flooding) and API tests, browser checks `web/e2e/screen.mjs` and the pairing dialog in `web/e2e/displays.mjs`; real-hardware steps in `docs/RealPhoneChecks.md`; no QA check is marked passed · Agent: Claude Code
- `S25-T3-2026-12-22` · [06AZ](#d-06az), QA-LAUNCHER, UI-01 · sections touched: this list · clients affected: web · behaviour: Groups lists Screen time for people who may view it. A guardian adds a child's device (the person, mode, what it can enforce in plain words), opens its rules (default, daily total, bedtime with wind-down, school hours, always-open apps, per-app access, daily minutes and conditions on jobs, a part of the day or the Wake Up Clock), gives temporary access, approval or extra minutes, takes approvals back, removes the device, and approves or declines requests. The server decides every save and refuses a stale version. Browser check `web/e2e/screentime.mjs`; screenshots in `screenshots/s25`. Not built: choosing apps from the child's installed list, per-app time windows in the editor, the Android guardian screens. No QA check is marked passed · Agent: Claude Code
- `S24-T4-2026-12-22` · [06AX](#d-06ax), [04A](#d-04a), QA-DISPLAY · sections touched: this list · clients affected: server, web · privacy impact: a screen's token reaches only `/v1/display/` routes; the calendar route returns only events shared with the whole group, never private or selected-people events, with notes and place always empty, and only when the screen's viewer permissions include the calendar; the meal plan route leaves out cooks and recipe links and answers only when the screen may show meals · behaviour: the paired screen shows the household calendar and the meal plan in the same tiles as Home, through a `ScreenApi` that changes only where the reads go · not built: the other tiles' content, picture frame · checks: server tests for the filtering (private, selected, notes and place, long windows, other groups) and the routes (a module the screen may not show is not found, an account token is not a screen); browser check `web/e2e/screen.mjs` confirms the screen calls no account route; no QA check is marked passed · Agent: Claude Code
- `S24-T2-2026-12-22` · [06AX](#d-06ax), QA-DISPLAY, UI-01 · sections touched: this list · clients affected: web · behaviour: Groups lists Family Display for people who may view it. Shared screens list each screen's room, profile and what anyone standing at it can see; Group Admins add, change and remove screens and choose its modules, grocery adding and timers. Profiles open in an editor for pages (add and remove tiles from the catalog, never personal or server tiles), turning pages, time-of-day page rules, dimming and night mode, and the day bar. A profile can be copied. Preview as someone not signed in shows each page as the chosen screen would, with the reason for each tile left out. Browser check: `web/e2e/displays.mjs`; screenshots in `screenshots/s24`. No QA check is marked passed.
- `XC-POLLS-T4-2026-12-22` · [XC-POLLS](#xc-polls), IDEA-061 · sections touched: this list · clients affected: none yet (API only; the web screen for sending comes next) · privacy impact: the closing notice goes to the people the poll is for and no one else (tested), through the ordinary outbox so each person's modes and view permission apply; sending a result acts as the sender, so the destination's own permission decides (tested) · stored-data impact: migration 0070 adds `poll_closed_notices` and `poll_sent`; both are removed with a permanently deleted poll · built: a closing notice once per poll (by hand or at its closing time), send the winner or a named option to a meal slot or a calendar event once per destination, `sentTo` on a poll · not built: the web button for sending, Android, participation requests · QA: not marked passed
- `XC-POLLS-T4-2026-12-22` · [XC-POLLS](#xc-polls), IDEA-061 · sections touched: this list · clients affected: none yet (API only; the web screen for sending comes next) · privacy impact: the closing notice goes to the people the poll is for and no one else (tested), through the ordinary outbox so each person's modes and view permission apply; sending a result acts as the sender, so the destination's own permission decides (tested) · stored-data impact: migration 0066 adds `poll_closed_notices` and `poll_sent`; both are removed with a permanently deleted poll · built: a closing notice once per poll (by hand or at its closing time), send the winner or a named option to a meal slot or a calendar event once per destination, `sentTo` on a poll · not built: the web button for sending, Android, participation requests · QA: not marked passed
- `XC-POLLS-T5-2026-12-22` · [XC-POLLS](#xc-polls) · sections touched: this list · clients affected: none (server only) · privacy impact: a poll follows its host's audience after the host is shared or unshared, so someone who lost the host loses the poll (tested) · stored-data impact: none · built: `polls.Realign` and `records.AlignTo` · QA: not marked passed
- `XC-POLLS-T6-2026-12-22` · [XC-POLLS](#xc-polls) · sections touched: this list · clients affected: web · privacy impact: none new (the server decides who may send and where) · stored-data impact: none · built: a closed poll's Send the result on dialog (meal plan day and meal, or a calendar start and end), shown to people the server says may close it, and a Sent to line · not built: Android · QA: not marked passed

**How to evolve this document:** A change to a feature may be local; a change to a shared invariant needs a search for every dependent workspace. Keep the short in-app wiki separate from internal engineering guidance. Generate concise user-facing reference text from the approved rules, not from unreviewed brainstorming.

**Project instruction** (adopted 13 December 2026 in `AGENTS.md`, which every agent reads; the multi-agent way of working is in `docs/agents/Workflow.md`):

> `docs/FamLogic-Rebuild.md` is the master specification. Before changing behavior, visual design, settings, permissions, storage, Steward, the API or a supported client, read the orientation, the affected decision and the feature's workspace. In the same change, update the affected rules, data contracts, UI states, Steward actions, migration notes and `QA-…` checks. Record a review line. Never mark a check passed without a dated result tied to a revision and client. Never delete owner notes or unchecked owner lines.

**Review checklist for every change**

- [ ] Decision ID implemented, and no approved decision contradicted.
- [ ] Workspace Features, Functions and acceptance checks updated; owner lines preserved.
- [ ] Server-side check added for every new permission; UI hiding is not the control.
- [ ] Audience, preset, storage and test tables still agree.
- [ ] Group scoping covers caches, search, jobs, notifications, previews and Steward.
- [ ] New control documents its default, scope, editor and reset behavior.
- [ ] Clients affected listed; unsupported cells give reason and alternative.
- [ ] Schema-upgrade and backup impact noted; restore still covers every store.
- [ ] Results recorded in the [result format](#s10); untested items stay **not run**.

### Direction to preserve from earlier design discussions

These are product requests, not findings about what has shipped. Where the existing UX or a previous planning note differs, keep the behavior below unless the new brief explicitly overrides it. Do not treat unrelated implementation suggestions in this draft as owner mandates.

- **REQ-01** — The full responsive web interface and regular app should both support setup, management and personal configuration, subject to permission. No forced switch to another client to finish an ordinary task. Launcher must not withhold applicable controls from an authorized adult. Maintain the distinct shared display surface.
- **REQ-02** — Keep Home layouts, presets, selected theme and navigation choices with the account in the correct membership. A blank Home is a choice. Keep repeatable, individually editable tile settings; do not reconstruct them on every sign-in. Page-based is the default, Free scrolling the alternative. Manual Compact is distinct from automatic packing.
- **REQ-03** — Preserve the four task tabs and single/list × once/repeats distinction. A new single task has no date or recurrence by default. In an explicitly selected family calendar, no narrower sharing audience means group-wide. Use **Share with**, not a tag, to narrow readership. Offer Just me where permitted. Show the effective audience and keep one event.
- **REQ-04** — Use compact dropdowns for configuration, not button clouds. Keep actual action buttons and requested navigation tabs. Use friendly direct names. Child-facing theme names can differ from the adult labels without changing stored IDs. Keep the owner's designated last theme available to everyone; match its ID against the current catalog rather than guessing.
- **REQ-05** — Tools contains Family Meetings, Fuel & Mileage, Progress Tracker, Timelines, Wake Up Clock and Weather Alerts at minimum. Timelines supports overnight ranges and optional blank gaps. It and Wake Up Clock solve different problems. The latter is the current name; do not create a duplicate from an older label.
- **REQ-06** — Each Bulletin Board tile has a source and notification setting; use the active theme. Child posting and editing start off, not hard-coded. Apply authorized per-member overrides and recheck group access on every source (03I, 03K, 06O).
- **REQ-07** — Steward should be able to do what the authenticated requester may do, not what the integration technically can do. Keep a clear voice session, a desk bell rather than a notification bell, optional manual voice previews and natural pauses. A successful conversation turn is not proof of a successful write.
- **REQ-08** — Android distribution targets FamLogic and FamLogic Launcher, each with FOSS and Google variants. Keep edition identity, existing user data and a safe path from historical TV builds. Server-hosted update checks and invitation downloads must not assume silent installation. Keep channel-specific requirements as a verification task for the release owner.
- **REQ-09** — Convenience features complement existing capabilities, especially Home customization; they never replace or discourage them. Dashboards such as Today, Morning Board and trip day pages are optional, editable templates or pages, not fixed screens. Guided modes are optional and configurable. (Owner, ideas review of 13 December 2026, [§13](#ideas-review).)

<a id="add-module"></a>
### First-pass contract for adding a module

A new module supplies a stable key, current label and legacy aliases; parent or Tools membership; dependencies and available clients; actions and their prerequisites; supported scopes; setup and reset behavior; authoritative record types; import rules; navigation and tile definitions; Steward capabilities, HTTP and MCP coverage (including explicit unsupported actions); optional scheduled work; redaction rules and test IDs. The group enablement switch governs availability, not immediate installation of tiles or permission to read every record. An optional relationship must keep working in a reduced form if its destination is disabled.

**Worked registration proposal, not existing syntax:**

```yaml
id: tool.timelines
parent: tools
label: Timelines
surfaces: [android, web, launcher]
optional_links: [tasks.routines]
actions: [view, create, edit_own, manage_assignment, link_routine]
scopes: [personal, selected, group]
tile: {repeatable: true, binding: schedule_id, compact: current_block}
automation: {dedupe_by: [assignment_id, block_id, occurrence_start]}
on_disable: stop_future_triggers_keep_definitions
checks: [QA-TIME, TIME-01, ISO-01]
```

**Concrete negative example:** a developer adds a Weather Alerts shortcut and checks whether Map appears in the sidebar. That is insufficient. The relevant facts are the tool grant, the member's subscription, the subject's current consent, which location detail can be used, and the destination's permission to reveal a warning. Visiting a settings page or enabling a tile is not consent to start monitoring.

<a id="s4"></a>
## 4. Identity, groups and authority

### One account model, many memberships

A **group** is the outermost boundary for shared content. A family, a group of friends and a childcare circle can be independent groups. “Public,” “family-wide” and “Everyone” never mean the internet, the entire server or all groups a person belongs to. Within the active group, module access still applies.

A person has one account and can belong to multiple groups. They can switch groups or use authorized combined views under 03J–03K and 06P. They might administer one group and have the Friend preset in another. Scope the membership's permissions, personal spaces, preferences and Home layout accordingly. Define what happens to open screens, search results, drafts, offline changes, notifications, cached tiles, deep links and Steward conversations when someone switches groups or loses membership. Never retarget a pending write to the newly selected group.

### Roles are editable starting points

There is one underlying account type. A role is a named preset of permissions and account variables, not a permanent category or a permission check based on a name. Authorized Group Admins can adjust individual values and create, name, copy and reuse custom presets. Define how to preview effective access, show overrides, reset individual fields and safely apply preset revisions without erasing intentional choices.

| Starting preset | Intended experience, not a hard-coded ceiling |
|---|---|
| Adult | Broad controls, Standard interface, personal spaces available. May be granted admin authority; not automatically an admin. |
| Teenager | Limited changes to shared family information; growing independence in personal modules such as Budget and vehicle maintenance. |
| Older Child | More relevant modules, including a detailed calendar, but limited creation and editing. |
| Younger Child | Mostly view-only, Easy Viewing, managed Home, limited customization and no general settings by default. Can receive assignments and perform specifically allowed actions. |
| Grandparent | Mostly read-only check-ins and permitted messaging. Easy Viewing off by default. Calendar availability entry can be enabled independently. |
| Friend | Narrow, mostly read-only access, such as explicitly permitted location sharing and selected chats. No blanket access to family data. |

Turn this into a **preset-by-module matrix** with unapproved values marked proposed, not another paragraph per role. Separate view, create, edit own, edit shared, complete/acknowledge, delete, assign, share, export and manage where meaningful. Include disabled modules, personal-space eligibility and settings access. Show how to turn off Easy Viewing for one child without lifting other limits, and how to grant a grandparent calendar entry without granting general editing rights.

<a id="d-03h"></a>
#### 03H · Updating linked role presets

Members stay linked to their assigned preset. Each permission has three member-level states: **Inherit** follows the preset; **Allow** and **Deny** are explicit overrides. A preset update changes inherited permissions and preserves overrides by default. Preserve an explicit override even when its value matches the updated preset.

Before applying changes, show administrators which members and permissions would be affected. Allow them to reset selected overrides to Inherit, reset a member fully to the assigned preset, or save the edits as a new custom preset instead of changing the original.

Acceptance example: when Older Child gains access to a module, a member set to Inherit gains access, one set to Deny remains blocked, and an explicit Allow remains an override if the preset later changes back. Resetting only that module to Inherit leaves the member’s other overrides intact.

[Decision finder](#decisions)

<a id="d-03i"></a>
#### 03I · Editable role presets and universal safeguards

Role presets supply editable defaults. A preset name, including Younger Child, imposes no additional hard restrictions. Within their authority, administrators may enable calendar event creation, bulletin board posting, chore creation and assignment, shopping list management, Steward and personal spaces individually without changing the member’s preset.

Neither presets nor individual overrides may confer Group Admin or Server Admin authority, bypass privacy or group isolation, override server restrictions, disable mandatory security confirmations or grant powers beyond the configuring administrator’s authority. Administrative appointments remain separate.

Acceptance example: a Group Admin enables bulletin board posting for one Younger Child member. That member can post in the authorized group without gaining administrative authority or access to anyone else’s private records. Other members using the same preset are unaffected.

[Decision finder](#decisions)

**Approved preset defaults, independent of the proposed module matrix**

| Preset | May create groups¹ | May delete own account¹ | Chat Supervision in this membership² |
|---|---|---|---|
| Adult | Yes | Yes | Off |
| Teenager | Yes | No | Off |
| Older Child | No | No | Configurable |
| Younger Child | No | No | On |
| Grandparent | Yes | Yes | Off |
| Friend | No | Yes | Off |

¹ Editable server-account settings, not authority derived from whichever group is active. Preserve the last Server Admin safeguard. ² Coverage requires the separately authorized guardian, explicit participant notices and the applicable interval. See [02B](#d-02b), [02R](#d-02r) and [03A](#d-03a).

### Admin authority is explicit

<a id="d-02a"></a>
#### 02A · Administrative hierarchy

One account type. Authority is granted separately from editable role presets and is not always active. The approved self-hosted design distinguishes:

- **Standard User:** ordinary permissions in the active group. Even an administrator starts here in everyday use.
- **Group Admin Mode:** manage members, permissions, settings and shared content only within a group the person administers. No privilege to inspect other users’ private content, including children’s. Being a parent does not grant server authority.
- **Server Admin Mode:** rarely granted, explicit server-wide authority across groups, including access to private content. Manage server configuration, backups, restoration and grants of server administration. Reauthenticate to enter; expire on inactivity. Audit private-content access and clearly disclose the exception to users. Credentials and authentication secrets remain protected.

This supersedes blanket statements that no admin can access private data. Keep those denials for ordinary sessions and Group Admin Mode. Reconcile §§4–6, the area contracts, policy checks, examples, Steward and test expectations when merging; no implicit elevation for tools or shared displays. Do not assume the same trust model for future managed hosting. This is an application-level decision, not a selection of a storage encryption or key recovery scheme.

[Decision finder](#decisions)

Create the first Server Admin at initialization. Keep at least one active Server Admin even under concurrent requests. Only elevated Server Admins grant server authority. Confirm and audit group appointments separately; preserve one Group Admin unless deleting the group.

Distinguish eligibility from an active, reauthenticated session. **Group Admin Mode** manages members, policy and group-shared items; it never opens private records merely because the subject is a child. Supervision is a separate, narrowly scoped grant (02B–02D). **Server Admin Mode** permits exceptional audited private access under 02A. Simulators always use safe examples, not an elevated view of private data.

Show mode and scope, entry, expiry, exit, audit and reauthentication. A server grant does not add ordinary group memberships. The group creator becomes the first of equal Group Admins; preserve one while the group remains active (03A–03B). Distinguish application authorization from operator access to the underlying storage and key material.

### Authority invariants and proposed enforcement

- **AUTH-01 — bootstrap.** On the new-server path, one transactional first-run operation creates the first server admin, the initial group and its administrative membership. Competing setup requests cannot each become the first owner. Additional groups explicitly name a founding admin. Keep a server-admin floor and a separate active-group-admin floor; offer transfer or group closure rather than orphaning data.
- **AUTH-02 — ordinary use.** Admin eligibility is a grant, not an everyday mode or an implication of being Adult. Turn on Admin Mode deliberately after a fresh identity check, display a persistent indicator, expire it on timeout, sign-out or group switch, and default it off on a different device. Mark elevated writes with the true actor; never impersonate the creator in history.
- **AUTH-03 — private records.** Apply 02A–02D and 02O–02T. Never transfer ownership or convert records to shared content on disablement, suspension or departure. No administrative privacy reset. Make guardian coverage explicit and prospective. Protect authentication secrets in every mode.
- **AUTH-04 — linked presets.** Preview changes. Propagate inherited fields; preserve Allow/Deny overrides by default, including ones equal to the new value. Version the linkage for rollback. Reset only explicit selections. A preset cannot grant elevation or reset personal disclosure consent.
- **AUTH-05 — separate powers.** Group appointments, server maintenance, personal preferences and private access are distinct. No indirect escalation through previews, background jobs, shared devices, AI or APIs. Disclose server-managed key custody.

| Change | Intended outcome | Must remain unchanged |
|---|---|---|
| Younger Child learns to read | Set Easy Viewing off for that membership | Managed layout, module access, creation limits |
| Grandparent provides care | Permit creating and editing their own availability in Family Calendar | No all-event editing, no access to private calendars |
| Teenager starts budgeting | Enable Budget plus personal create and edit | No household ledger access by implication |
| Friend joins a hiking circle | Allow one thread and voluntarily shared map positions | Other chats, address book, home locations and groups |
| Adult becomes a Group Admin | Confirm and audit a grant for one group | No blanket private access, no server grant and no implied supervision |
| Server Admin enters elevated mode | Reauthenticate, show mode, audit each exceptional private access | No disclosure of authentication secrets or delegated elevation |
| Counter tablet accepts groceries | Allow adding lines to a chosen shared checklist | No access to the provisioning adult's session or unrelated lists |

<a id="s5"></a>
## 5. Personal spaces, tagging and sharing

Write one Tag / Share / Assign guide used by every module, client, API and Steward action. Distinguish the creator, owner, intended audience, assignees, mentions, notification recipients and people allowed to edit. A name in a note is not an access grant. Use stable identities; explain how people with identical names are disambiguated.

<a id="d-03c"></a>
### 03C · Everyone versus Select all

Wherever audience selection is supported, including calendars, tasks, checklists, routines and bulletin boards, **Everyone** dynamically includes current and future eligible group members. **Select all** selects the currently eligible members individually; later joiners are not added. Neither option overrides module permissions or preserves access after leaving the group. This supersedes the prototype’s use of Everyone as a select-all shortcut for the rebuild.

Acceptance example: a new eligible household member can see an ongoing recurring checklist shared with Everyone, but not an otherwise identical checklist shared using Select all before they joined. Leaving the household ends access through either audience.

[Decision finder](#decisions)

<a id="d-03d"></a>
### 03D · Historical access for new group members

Group Admins can configure access to pre-join information per member and per module at onboarding or afterward, within their authority. These settings apply only to records the member is otherwise eligible to see. Everyone (03C) does not override historical restrictions, and history settings cannot expand a fixed audience or expose private records.

- **Visible by default:** upcoming calendar events, active tasks and checklists, current routines, recipes and meal collections, home and vehicle maintenance history, and active bulletin board posts.
- **Hidden by default:** past calendar events, completed tasks and chores, financial history, group chat history, location history, and archived bulletin board posts.

Acceptance example: a new member with the relevant module permissions sees a pre-existing upcoming event and an old vehicle service record shared with Everyone, but not past events or pre-join group messages. Enabling past calendar access for this member changes neither their chat access nor any other member’s permissions.

[Decision finder](#decisions)

<a id="d-03e"></a>
### 03E · Tag, Share and Assign

Use three distinct actions throughout FamLogic:

- **Tag** associates a person with an item. A tag alone grants neither access nor responsibility.
- **Share** grants specified access to an item without assigning responsibility.
- **Assign** gives someone responsibility and automatically grants the access needed to carry it out, subject to administrative restrictions. Assignment permissions are configurable per module, with **View + Complete** as the standard default.

For chores, the default assignment permits viewing details, marking complete, adding completion notes and attaching completion evidence. It does not grant changes to the due date, recurrence or reward value, reassignment or deletion. The Everyone and Select all audience controls in 03C are not mere association tags.

Acceptance example: a child assigned “Take out the trash” can mark it complete and attach a photo but cannot increase the reward or reassign it by virtue of the assignment. A sibling tagged on the chore gains no access from the tag alone; a sibling with a view-only share can read it but is not responsible for completing it.

[Decision finder](#decisions)

<a id="d-03f"></a>
### 03F · Sharing permissions

Use four cumulative sharing levels consistently across FamLogic wherever applicable. Offer an expandable **Custom permissions** section for individual adjustments using the actions supported by each module. Sharing does not assign responsibility (03E).

For a shopping list, each tier includes the previous tier’s actions:

- **View:** read the list.
- **Contribute:** also add items and check them off.
- **Edit:** also edit and remove individual items.
- **Manage:** also rename the list, change sharing permissions and delete the entire list.

Acceptance example: a parent grants a child View plus Add items through Custom permissions. The child can read the list and add groceries but cannot check off, edit or remove items, rename the list, change sharing or delete the list.

**Hidden from the subject (13 December 2026, IDEA-143).** A gift ideas list is shared with chosen people and is never visible to the person it is about, whatever their role; this exclusion applies to every derived view ([Profiles](#area-profiles)).

[Decision finder](#decisions)

<a id="d-03g"></a>
### 03G · Conflicting sharing permissions

The most specific sharing rule wins. An explicit individual setting replaces broader sharing permissions, whether it expands or restricts access. Custom replaces the broader level; explicit No access blocks it. An unspecified individual setting inherits the broader rule. Administrative restrictions always take precedence over sharing grants.

Provide an **Effective permissions** preview showing which actions a person can perform and which rules grant or block each action.

Acceptance examples: Everyone → Contribute plus individual View yields View; Everyone → View plus individual Edit yields Edit. An individual No access setting overrides Everyone → Manage. If an administrator prohibits list deletion, an individual Manage grant still cannot authorize it, and the preview identifies the restriction.

[Decision finder](#decisions)

For a new item in a module supporting personal and shared spaces, apply these rules **after** checking the active group, module and requested action:

| Situation | Expected result |
|---|---|
| Creation not authorized | Deny. Editing an existing item does not implicitly grant creation. |
| Personal space enabled; no explicit destination, sharing or assignment | Default to the creator’s private space in this group. A descriptive tag alone cannot alter this. |
| No personal space; ordinary shared creation permitted | Preview the selected group before saving. An explicit private request never falls back. A combined view requires an explicit destination. |
| Explicit group audience | Require sharing authority. “Everyone” is bounded by this group and module access. |
| Specific people selected | Distinguish Tag, Share, Assign and Notify. Resolve members and preview effective grants, restrictions and any required approvals before saving. |
| A requested person cannot be resolved, or the requested destination is forbidden | Stop and request correction. Never drop a selected person or silently fall back to a wider audience. |

Explain how the shared-only rule works for an editable family display. For intrinsically shared or sensitive workflows, document which destinations exist and why. Do not expose private Health or Budget data merely because a setting was disabled. Specify how existing private records remain protected when a permission, preset, membership or module changes. Never infer visibility anew from an empty tag list when loading old records.

Diagram private → selected → group and back. Separate descriptive tags from grants. Re-evaluate assignments, series, changes of membership, revocation and historical access. Removing a tag cannot broaden an audience; removing the final recipient requires a deliberate choice. Show both a personal and a family calendar event, each with one source of truth.

Give one server-side authorization decision table or short pseudocode model. Show where client controls, API requests, background work and Steward use the same decision. Check indirect disclosures through counts, autocomplete, files, previews, exports, reminders, voice output and search. A hidden button is not authorization.

### Proposed decision procedure for all entry points

Run a combined read separately for each selected membership and merge only authorized projections. A combined view is not a write destination. Evaluate history windows and private conversation coverage before producing counts, previews, subscriptions or exports. Route confirmations through [02K](#d-02k).

```text
POL-01  Resolve verified actor, device, session mode and requested scope; exclude borrowed identities.
POL-02  Require current membership and capability per group, or a verified 02A exception.
        Use separate authorization for server, account, archive and limited guest-link requests.
POL-03  Resolve each object inside that boundary before disclosing even metadata.
POL-04  For a private record require ownership, an audited 02A access, or a valid 02B–02D chat read.
        Do not treat an elevated user as sender, participant, agent or owner.
POL-05  For creates, resolve the explicit destination or the permitted default once.
POL-06  Resolve every person and linked resource. Unknown, ambiguous or stale → no write.
POL-07  Intersect principal, object, group, action, device, policy, optional delegated scope and
        required confirmations. Apply specific sharing overrides under 03G. A denial cannot be approved away.
POL-08  Recheck authority, revision, audience, expiry and exact approval immediately before commit.
POL-09  Commit once. Project only allowed fields. Recheck rights before each delivery.
```

**Proposed sharing transitions**

| From → to | Require | Preserve / suppress |
|---|---|---|
| Private → selected | Owner chooses people and applicable tiers or Custom, previews access and confirms | Keep one source. Disclose the change in administration and require independent approval for AI sharing of private information. |
| Selected → group | Explicit group selection and preview, not simply deselecting the last name | Keep attribution; no automatic invitations outside the active group. |
| Group → selected | Named people, effect on assignments and reminders, conflict check | Remove ineligible previews and subscriptions; record existing external copies as non-retractable. |
| Shared → private | Owner and personal-space eligibility, warning about collaborators, resolve dependent actions | No group history entry containing the private title. Revoke links and pending previews. |
| Person leaves / private feature disabled | Departure → Personal Archive; disabling → owner read/export/delete only | No widening or transfer. Suspension pauses access instead; permanent deletion is separate. |

**Distinct controls.** `Who can see` controls reading. `Who can change` shows the actual 03F level, including any deletion or sharing rights, not a blanket delegation. `Assigned to` identifies who is responsible; preview any required View and Complete grants before saving. `Tag` and `Mention` are references only. `Notify` sends to an already authorized subset. A profile without a login can be the subject of an item but cannot receive a login grant. Apply the permitted assignment grant and flag any blocking restriction; never remove an unresolved recipient silently.

**Example labels:** “Only me · Cedar”, “Cedar · Everyone”, “Cedar · 2 people”, “Assigned to Robin”. Explain the audited Server Admin exception in the privacy disclosure. Store explicit scope: Everyone follows eligible membership; Select all records a fixed selection. Never infer a broader scope from an empty field.

<a id="s6"></a>
## 6. Account variables and settings

Language and regional format settings are in [XC-LANG](#xc-lang) (IDEA-382, owner review [13 December 2026](#ideas-review)).

Build a typed settings catalog. For each field give its key, plain-language label, allowed values, default by preset, scope, who can read/change it, whether an admin can lock it, dependencies, storage, sync behavior and what happens on reset. Distinguish “not set” from explicit false, zero or an empty layout.

Cover all approved settings, particularly personal spaces, action grants, linked presets, admin eligibility, Easy Viewing, Home locks, speech, quiet hours, location, device and offline policy. Specify additional preferences such as language, contrast and week start as proposals. The key names below are illustrative; approved defaults take precedence.

Separate server policy, group policy, membership defaults and overrides, personal preferences, device constraints and temporary session state. Show precedence with worked conflicts: a visible sidebar preference cannot enable a disabled module; a device without microphone permission cannot dictate; an admin lock on Home does not remove unrelated preferences. Explain what follows a user to a new device and what remains local.

<a id="d-03j"></a>
### 03J · Notifications across groups

The active group determines the current view, not notification eligibility. Each member independently configures notifications and quiet hours for each group. Provide configurable content previews for privacy.

- **All activity:** deliver all otherwise enabled notifications.
- **Important only:** direct messages, mentions, assignments and explicitly important alerts.
- **Silent:** update unread counters without audible or push alerts.
- **Muted:** suppress notifications and counters until the group is manually opened.
- **Temporarily mute:** mute for a specified duration.

Support individual-group and all-groups filters in the notification center, plus per-group unread counters in the group switcher. Identify the source group on every notification. Tapping a notification opens the corresponding group and item, subject to current access.

Acceptance example: while viewing Cedar, a member sees Lake’s unread count increase silently and receives a clearly labeled direct message alert from another group set to Important only. Tapping the alert opens the correct conversation in its own group. A muted group produces neither an alert nor a counter.

**Extended 13 December 2026 (IDEA-010, [§13](#ideas-review)).** Support per-person morning, evening and custom notification digests, multiple schedules, per-group and per-module settings, and immediate, digest-only or combined delivery, with authorized links and privacy-controlled previews. Allow important-alert exemptions; never silently hold emergency, time-critical or explicitly urgent notices. Digests work without AI; Steward summaries are optional. A digest is built at send time under current permissions, so a record no longer authorized is left out.

Acceptance example (IDEA-010): queue ordinary updates for an evening digest without AI. Keep urgent notices outside the digest delay and do not include a record that is no longer authorized.

**Tile badges (IDEA-024, 13 December 2026).** Home tiles distinguish an action badge (overdue, or waiting on this person) from an unread count. Badges follow each person's notification and mute settings and use symbols and text, not colour alone.

[Decision finder](#decisions)

### Proposed settings dictionary

**Scopes:** `S` server, `G` group, `M` membership in that group, `D` device, `L` current login. Store policy on the server. Sync group and membership choices only to eligible clients. Device/OS constraints may reduce but never increase permission. Session choices expire. If a value is absent, apply the current linked preset value. Reset one setting explicitly, never by treating false, zero or an empty list as missing.

| Key / UI label | Scope · shape · initial value | Editor and constraints |
|---|---|---|
| `server.admins` / Server admins | S · identity set · bootstrap account | Authorized server admin only; no empty set or preset import |
| `group.admins` / Group admins | G · membership set · first Group Admin, no founder privilege | Scoped grant after confirmation; never inherited from another group |
| `session.elevated` / Admin Mode | L · ordinary / group + ID / server · ordinary | Explicit reauthentication, visible context and expiry. Do not restore from layout or propagate to integrations |
| `group.modules` / Available modules | G · explicit set · chosen at setup | Group admin; preview blocked dependencies and effects on jobs |
| `group.tools` / Available tools | G · tool set · chosen at setup | Require Tools and linked capabilities; disabling leaves records in place |
| `member.preset` / Linked preset | M · preset ID and revision · explicit | Admin; overrides stored separately, preview revisions |
| `member.actions` / What they can do | M · area × grants · matrix below | Admin policy; view, create, edit own, edit shared, complete, assign, share, archive, restore, export and manage are separately representable |
| `member.spaces` / Personal spaces | M · eligible module set · preset | Admin controls capability, not ownership. Apply 02A and 02O–02P; no silent sharing |
| `member.settings` / Settings access | M · self, app, device, managed · preset | Admin limits editable panels. No self-granted authority |
| `ui.mode` / Viewing mode | M · Standard or Easy · preset | User if unlocked; otherwise manager. No change in grants |
| `ui.theme` / Look and feel | M · stable theme ID · system default | User if allowed. Map child-friendly and adult names to the same IDs; retain the designated final theme in its requested order |
| `ui.navigation` / Show in navigation | M · ordered IDs per surface · eligible defaults | User if unlocked. Removing a shortcut never disables a module |
| `ui.accessibility` / Reading and motion | M+D · scale, contrast, reduced motion · OS-aware | Honor device requirements even when a theme is locked |
| `home.editor` / Who designs Home | M · self or managed · preset | Admin sets policy. Editor cannot bind targets inaccessible to recipient |
| `home.layouts` / Saved layouts | M or paired D · versioned map · absent | Authorized editor; empty is valid. Reset with preview, not on reinstall |
| `home.scroll` / Scrolling | M · pages or continuous · pages | Preserve positions and page membership on mode change |
| `time.zone` / Schedule zone | G + event override · named time zone · required | Admin chooses group anchor. Travel changes display, not recurrence silently |
| `time.dayEnd` / End of day | G · local time · midnight proposed | Admin preview next transition and effects on active routines |
| `ui.locale` / Language and formats | M · locale, time format, units, week start · device seed | Personal choices affect presentation, not historical measurements |
| `calendar.layers` / Calendars shown | M · ordered layer IDs · eligible layers | Owner; intersect saved selection with current permission every time |
| `notice.rules` / Notifications | M+D · per-group mode, quiet hours, categories, preview, digest schedules and delivery (immediate, digest-only, both) | Member preference within OS limits. Follow 03J and explicit urgent exceptions. Limit shared disclosure under 04C |
| `map.sharing` / Location sharing | M+D · audience, precision, duration, history · off | User or explicitly authorized, disclosed guardian under 06F. OS grant required; history separate |
| `voice.input` / Dictation | M+D · source, locale, review policy · off until allowed | Local consent each required device. Never persist a hot mic |
| `voice.output` / Read aloud | M+D · voice, tone, accent, rate · 100% | Owner or authorized configurator; manual preview. Device can silence playback |
| `steward.scope` / Assistant | G+M · action level and separate processing policy per module | Apply 02H–02K; sensitive defaults, no silent fallback or delegated elevation |
| `external.grants` / Connected clients | G+M · scoped credentials · none | Separate issue/revoke grant. Show metadata, not reusable secrets |
| `display.policy` / Shared screen | G+D · panels, permitted actions, quiet schedule · restricted | Authorized configurator. No personal space or default speaker identity |
| `device.install` / Updates | D · product, edition, channel · installed identity | Match package and trusted signer; never silently switch variants |
| `storage.retention` / History | S · per-category schedules | 02N record recovery, 06G location, 06N feed and 05D backup retention are independent |
| `account.createGroup`, `account.selfDelete` | Account · separate flags | Apply 03A and 02R defaults, never implicit admin rights |
| `chat.supervision` | M · guardian and coverage intervals | 02B–02D; prospective and disclosed. Retain boundaries across changes |
| `history.visibility` | M × module · 03D defaults | Cannot widen a fixed audience or reveal private content |
| `home.sources` | M+D × tile · active, one, selected or all eligible | 03K; filter every result by origin and confirm creation destination |
| `display.disclosure` | M+D × category · separate screen/speech policies | Personal choice bounded by device authority; no default private speech |
| `voice.wake` | D · off | Supported devices only. Local detection, visible mute, no ambient retention |
| `launcher.conditions` | M+D × action · optional rules | Authorized managers; show actual enforcement level and preserve prerequisite access |
| `recovery.points` | S · 05D schedules and retention | Elevated Server Admin; recovery kit held separately |
| `integration.subscription` | G+M × credential × event · none | Reauthorize before delivery and retry; terminate on revocation |

| Starting preset | UI | Home | Personal settings | Suggested initial personal spaces |
|---|---|---|---|---|
| Adult | Standard | Self | Self and permitted app settings | All supported, with sensitive collection separately opt-in |
| Teenager | Standard | Self | Personal, not household policy | Tasks, Calendar, Budget, vehicle records and chosen trackers |
| Older Child | Standard | Managed; unlock selectively | Limited appearance and speech | Off initially except explicit personal tools |
| Younger Child | Easy Viewing | Managed | No general settings; permitted child choices only | Off initially |
| Grandparent | Standard | Self | Personal accessibility and notifications | Off initially; allow selected tools if needed |
| Friend | Standard | Managed minimal | Own session, consent and eligible alerts | Off initially |

**Conflict examples:** a group turns off Meals while someone still has a dinner tile → suppress content and actions, retain configuration. A member selects a new voice on web → sync the preference, but show a device-specific unavailable state rather than changing the account's selection. A locked Home still allows the user to control permitted personal notification settings.

<a id="s7"></a>
## 7. A recognizable, adaptable FamLogic interface

Typography, colour and input accessibility settings are in [XC-ACCESS](#xc-access) (IDEA-381, IDEA-383, IDEA-384, owner review [13 December 2026](#ideas-review)).

Give the three primary clients equivalent workflows wherever applicable. Use this launch contract for every milestone, not a count of three binaries. Treat personal Launcher and shared Family Display as distinct contexts.

<a id="d-06be"></a>
### 06BE · Launch platforms and client parity

**v1.0 server:** require Docker and Docker Compose, documented self-hosting and TrueNAS deployment, common x86-64 and ARM64 targets, configurable persistent storage, local-only or externally reachable operation, and applicable workflows without Internet access. No mandatory external authentication service or subscription.

**Primary clients:** responsive web and installable PWA, FamLogic Android and FamLogic Launcher. Ship both Android products in FOSS and Google editions. Keep FOSS independent of Google services with equivalent alternatives where practical; Google integrations are optional. Provide verified direct downloads and server-hosted distribution, with safe updates preserving product, edition and user data. Store publication (including Google Play and F-Droid) is not a release prerequisite.

**Web and parity:** web/PWA is a first-class client on desktop, tablet and phone, including iPhone and iPad access at launch. Support keyboard, mouse and touch, authorized administration, comprehensive modules, settings and setup, configurable Home, shared displays, approved offline use, and notifications and background features where supported. Require Standard and Easy Viewing on all primary clients. Keep terminology, design, permissions, creation/editing, synchronization and offline behavior consistent. Sync account preferences while preserving device-specific layouts. Do not unnecessarily require switching clients for configuration or administration. Document genuine hardware/OS exceptions, rationale and practical alternatives.

**Shared screens:** require Family Display and compatible Android-based TV support in applicable Android products. Offer intentional mode selection, remote and directional-pad navigation, distance-readable layouts, startup where permitted, picture frame, persistent daily Timeline and authorized camera viewing (06AW–06AZ). Do not treat all Launcher users as shared displays. Retire the separate TV APK for new releases, retain historical releases and document migration.

**Additional launch commitments:** Pebble FamLogic watchapp, FamLogic Face, Index 01 (06AT), HTTP API and MCP (06BC) remain required alongside the primary clients.

**Future clients:** design for adding clients without redesigning the server. Native iOS is the highest-priority future client. Taylor would personally use native iOS, Windows and Linux apps; all three are desired after v1.0, not release blockers. Browser/PWA is the accepted interim solution. Native macOS remains a future consideration; Wear OS and Apple Watch are later platforms. No delivery dates promised.

**Acceptance example:** a household using only the browser/PWA can complete setup and authorized administration without an Android device. Edit a shared routine on the web, verify it in both Android products and editions, and verify consistent effective permissions and distinct layouts. Navigate a shared TV dashboard by remote without exposing a personal profile. Test the supported server architectures, client modes, direct installation and migration paths; document platform-specific exceptions rather than claiming untested parity.

[Decision finder](#decisions)

**Acceptance matrix.** Cross each applicable workflow with phone, tablet and desktop PWA; both Android products × both editions; Standard and Easy Viewing; permitted display profiles with remote navigation; and applicable companion or API paths. Record unsupported cells with the reason, alternative and evidence, not a blank pass. Test first installation and administration with a browser alone.

Write a prescriptive visual and interaction guide grounded in the prototype's strongest patterns. Make it specific enough that two independent developers would produce compatible screens:

- Define named design tokens with proposed values for semantic colors, typography, icon sizes and strokes, spacing, radii, elevation, focus, touch targets and motion. Map them across themes and platforms. Show what may vary and what must remain recognizable.
- Specify page anatomy, navigation, menus, selection controls, forms, dialogs, buttons, destructive confirmations, back behavior and feedback. Cover loading, empty, disabled, denied, offline, error, success and undo. Use short, familiar labels; keep essential warnings next to the relevant action.
- Specify breakpoints and reflow for phones, tablets, desktop and shared screens. Include large text, keyboard and screen-reader use, contrast, reduced motion and long labels. Show one annotated screen in both modes at narrow and wide widths, with an example of a layout that fails and its correction.
- Easy Viewing must be usable without reading. Pair distinct, vibrant icons and stable placement with readily available dictation and text-to-speech. Do not depend on color alone. Walk through finding and completing an assigned task without reading, including a speech-unavailable fallback. UI mode never changes permissions.

**Home and tiles:** define the grid, sizing limits, essential content by size, tap and long-press behavior, accessible alternatives, configuration per instance, repeated tiles, collision handling, deliberate gaps, page boundaries and persistence. Explain how a new module adds tiles without inventing new layout rules. Distinguish first-run defaults from an intentionally empty Home.

Support self-designed Home when permitted and an admin-operated Home simulator when managed. Specify target account, group, device, orientation, mode, column count, preview, save, restore and conflict handling. Simulate the target's effective access with safe sample content. Test placement in the last usable column, not just the label on the selector. Compare the saved result on the real client with the preview.

### Visual contract to build on

**Master style document:** [`docs/Style-Guide.md`](Style-Guide.md) says how the tokens below are used on every surface (voice, colour, type, depth, icons, components, navigation, Home). Its palettes follow the prototype's, as Taylor asked on 24 December 2026.

**Design direction:** retain the prototype's friendly serif titles, straightforward controls, quiet rounded surfaces and small expressive accents. Use the selected theme, including on Bulletin Board. Keep operational labels like Map, Calendar and Tasks; don't expose internal IDs, migration notices or old nicknames as primary labels. Put lengthy explanations in the wiki for Steward to retrieve. Keep a clear warning where an action changes scope, deletes information or notifies others.

| Token or component | Working rule | Pass condition |
|---|---|---|
| Color | `bg`, `surface`, `surface-2`, `text`, `muted`, `line`, `accent`, `accent-soft`, `secondary`, `danger`, `sos`. Primary is action, secondary is small detail, danger is destructive, SOS is distinct | Light, dark and a non-default theme. No red/green-only state and no fixed post-it yellow |
| Type | Liberation Serif bold for page/card titles and names; system sans for body and controls; bold sans for SOS. Proposed title/card/body/hint scale 28/20/16/14, scalable | Large text reflows. No split words, clipped weekday or invisible action |
| Space and shape | 4-unit scale; 8 within groups, 12 between rows/cards, 16 phone margins, 24 on wide pages. Radii 8 badge, 12 field, 18 card/sheet, 22 tile, fully rounded button | Selection outline follows the same radius as its surface. One restrained elevation level per overlay |
| Controls | Proposed 48-unit interactive minimum, 56 in Easy Viewing. One obvious primary action per area. Compact dropdown for configuration; tabs for navigating views | Distinguish selection, disabled, focus, error and loading. Never rely only on hover, color or long press |
| Motion | Proposed 120 ms feedback and 200 ms panel transitions; preserve focus and scroll. Reduced motion uses a direct state change | No animated navigation hints, uncontrolled bounce, text flashing on polling or delayed alerts |
| Layout | Proposed narrow below 600 logical units, medium 600–959, wide 960+. Respond to actual usable width, not product name | One fluid column when narrow, split list/detail only when both fit. Sheets scroll as a whole; keyboard does not cover Save |
| Icons and photos | Consistent stroke family and filled or highlighted selection. Photos and emoji occupy the same framed circular bounds. Easy Viewing emphasizes large distinct shapes | A nonreader can tell what to tap. Action icons still have spoken names, focus labels and text equivalents |

**Worked view — assigned task.** Same action and server contract in all four views:

```text
Phone / Standard                    Phone / Easy Viewing
Cedar ▾         Tasks               [Cedar crest]  [Speak]
Tasks  Checklists  Chores  ›        [large goggles picture]
Pack swim goggles     [Listen]      Pack swim goggles
Assigned to Robin                   [✓ Done]     [Listen]
[Mark done]                         [Back]

Wide / Standard                     Wide / Easy Viewing
Navigation | Today's work | Detail  [Home] | [goggles] | [large picture]
Tasks      | Pack goggles | Robin   [Tasks]| [bag]     | [Listen] [✓ Done]
Calendar   | …            | Done    [Back] | …         | [Undo after save]
```

**Nonreader path:** recognize the checkmark on Home → choose the goggles picture → hear the instruction if desired → tap the large check → see the completed symbol and Undo. Without audio the picture and completion state must still be clear. Avoid treating a stock picture as an exact instruction when the task is ambiguous. Allow a caregiver-chosen cue for managed shared work.

**Component states:** show a stable loading skeleton, not zeros from stale data. Empty state says what belongs there and exposes Add only with permission. A write in progress prevents double-submit. Offline state distinguishes queued from saved. A conflicting edit offers reload and review. On loss of access remove content before rendering the denial. Restore focus when closing menus and provide keyboard, touch and remote control equivalents.

**Grid rules:** maintain a stable logical position and instance ID. Attempt an open drop, then a feasible swap, then a smaller-neighbor move. Trial reversible shrinking only within the tile's declared minimum; otherwise push, preview and allow undo. Keep a push-only alternative for evaluation. Reserve system bars and optional timeline edge before calculating the grid. Do not use a full-screen-height page inside a smaller scroll area. Measure the last page after refresh and rotation. A 1×2 in five columns that cannot display its essential action needs a deliberate compact variant or a larger minimum, not clipped text.

**Design trial D10.** Use identical aligned and staggered collision fixtures on a phone and in the simulator. Compare push-only with reversible minimum-safe shrinking. Measure moved neighbors, readability, kept gaps and exact undo. Do not set a permanent winner before evaluation. Alternate routine selection is already a one-time launch ([06X](#d-06x)).

### Tile reconciliation worksheet

**Observed at `b14168c`.** Three tile registries exist and do not match. They are not parity totals or verified working tiles; the selection UI is not proof of a working tap destination.

| Declaration | Literal IDs |
|---|---|
| Android `ALL_TILES` (`A: HomeScreen.kt`) | `apps`, `folder`, `map`, `chat`, `convo.new`, `sos`, `checkin`, `tasks.mine`, `chores`, `todos`, `calendar`, `routines`, `meals`, `profiles`, `maintenance`, `homestead`, `tools`, `meetings`, `fuel`, `progress`, `weatheralerts`, `screentime`, `display` |
| Android `GLANCE_TILES` | `today`, `whoshome`, `weather`, `clock`, `countdown`, `note`, `feed`, `quickadd`, `quiet`, `startroutine`, `frame` |
| Android `SOON_TILES` (switched on but still being built) | `outings`, `garage`, `ledger`, `pets`, `contacts` |
| Android `PLACEHOLDER_TILES` | `nudges`, `ride` |
| Android `TOOL_IDS` | `meetings`, `fuel`, `progress`, `weatheralerts`, `screentime` |
| Server `homeTiles` (`S: kids.go`, validates saved layouts) | the Android set minus `apps`, `folder` and `convo.new`, plus `steward` (retired, still accepted), `tasks.todos`, `tasks.chores`, `tasks.routines` |
| Server configured tiles (`S: kids.go` → `configuredTile`) | `startroutine.<id>`, `progress.<id>`, `checklist.<id>`, `countdown.<b64>`, `board.<id>`, `convo.<id>` |
| Web `TILE_GROUPS` (`W`) | `map`, `people`, `mine`, `todos`, `chores`, `routines`, `calendar`, `today`, `chat`, `meals`, `maintenance`, `homestead`, `tools`, `progress`, `meetings`, `fuel`, `weatheralerts`, `screentime`, `profiles`, `devices` |

**Counts:** 41 distinct literals across the four Android lists (up from 37: `apps`, `folder`, `weatheralerts`, `screentime`); 20 web IDs (up from 18). Server sizes are `WxH` up to 5×5 with `@col,row` placement (`gridSize`), plus legacy `half`, `wide`, `big`. Web-only IDs: `people`, `mine`, `devices`. Android-only: `apps`, `folder`, `sos`, `checkin`, `convo.new`, glance tiles, soon and placeholder tiles. `mine` (web) and `tasks.mine` (Android) need one migrated ID.

| Tile family | Smallest useful state | Expanded state / configured action |
|---|---|---|
| Map, People, Who’s home | Approved status and freshness | Authorized map or list, never include denied positions in bounds |
| Check in, SOS, Pickup, Nudges | Icon plus unmistakable action | Confirm destination where applicable; SOS keeps deliberate activation |
| Chat, Chat shortcut, Steward | Thread or assistant identity; private preview suppressed as needed | Open the exact authorized thread or start a scoped assistant session |
| Tasks, Checklists, Chores, Routines | Name or configured target and actionable state | Inline eligible completions, per-recipient progress. `mine` and `tasks.mine` are prototype tile names, for reference |
| Quick add, Start a routine | Add to a checklist or start the selected routine | A long press or equivalent accessible menu runs another routine once. A separate edit changes the default. |
| Calendar, Today, Countdown, Clock | Next event or time in chosen zone | Correct date rollover, sensitive titles redacted, no false zero on load |
| Meals, Maintenance, Home care, Vehicles | Next meal or due item | Authorized detail, one asset reference, no double count |
| Board, Feed, Family display, Quiet time | Labeled authorized source or device state | Recheck each bound source and display grant; expired posts disappear |
| Profiles, Pets, Contacts | Chosen profile label, if permitted | Selected card, not every care field. Map obsolete IDs to actual destinations |
| Health, Budget, Progress | Private-safe shortcut or value if permitted | Limited graph, explicit units, no sensitive shared-screen fallback |
| Tools and its individual utilities | Tool action or assigned target | Independent tracker, meeting, vehicle, timeline, wake cue or alert summary |
| Picture frame, Weather | Actual loaded image or dated summary | Bounded cache and fallback. Distinguish forecasts from Weather Alerts |
| Apps, app/folder, Devices | Eligible app/folder or device shortcut | Launcher policy and admin gate still apply; no bypass through a Home widget |

**Manual tile check matrix.** One row per tile ID and supported size: `ID · client · width×height · grid columns · view mode · required content · tap · secondary action · permission loss · result`. Distinguish names, semantic equivalents, dynamic IDs and unsupported combinations. Do not impose a universal default tile size before reviewing the rendered results. Starter rows (all **not run**):

| ID | Client | Size | Columns | Mode | Required content | Tap | Permission loss | Result |
|---|---|---|---|---|---|---|---|---|
| `tasks.mine` / `mine` | Android / web | 2×2 | 4 / 5 | Standard | Next assigned items, completable | Opens Tasks on Mine | Items vanish before denial | NOT RUN |
| `checklist.<id>` | Android, web | 2×1 | 4 | Easy Viewing | List name, remaining count | Opens list | Tile shows unavailable, no title | NOT RUN |
| `startroutine.<id>` | Android, TV | 1×1 | 5 | Standard | Routine name | Starts routine once | Says routine unavailable | NOT RUN |
| `board.<id>` | Android, web | 2×2 | 4 | Standard | Source label, latest post | Opens board | Source rechecked; posts removed | NOT RUN |
| `weatheralerts` | Android, web | 2×1 | 4 | Standard | Active alert or “no alerts” with time | Opens Weather Alerts | No location detail shown | NOT RUN |
| `frame` | Android, TV | 3×2 | 5 | Display | Loaded image | Next photo | No unauthorized image after restart | NOT RUN |
| `ledger`, `outings`, `pets`, `contacts` | Android | 1×1 | 4 | Standard | “Still being built” label | Opens Steward | — | NOT RUN |

<a id="s8"></a>
## 8. Module and tool directory — a working space for the owner

**Create the sections, not just an inventory or a reusable template.** The owner must be able to click any module or tool name in the master document and immediately add features and functions there, even if nobody has written a line of code for it.

### 8.1 Find every name, past and present

Take the union of this brief, the current codebase, locally available Git history (including deleted files, branches and tags), roadmaps, wiki pages, release notes, design documents, tests, placeholders, feature flags, client menus, saved IDs and any development batches, issue lists or prior planning notes the owner supplies. Search earlier versions of the registries and roadmaps, not just their latest contents. Do not assume a repository checkout contains the entire discussion history. Do not access private services or unrelated files to fill gaps.

Include active, partial, disabled, hidden, platform-only, placeholder, idea-only, deferred, abandoned, removed, renamed, merged and split entries. Inclusion preserves the idea; it does **not** approve building it or restoring an old menu item. Keep original names searchable. Map true aliases to one section, but preserve a separate editable subsection for each distinct former module even after consolidation. If uncertain, keep separate provisional sections and flag the possible overlap.

**Name crosswalk at `b14168c`** (full published history, 329 commits; “commits” counts commits whose diff adds or removes the name):

| Name | Commits | In current tree | Maps to |
|---|---:|---|---|
| Libre360 | first commit | no | Project's earlier name (alias only) |
| Thereabouts | 47 | ID `thereabouts` only | [Map](#area-map) |
| Chitchat | 30 | 1 file | [Chat](#area-chat) |
| Datebook | 34 | no | [Calendar](#area-cal) |
| Docket, Odds & Ends, Lists | 14, 15, — | `A: OddsEnds.kt` | [Single Tasks](#area-single) · [Checklists](#area-check) |
| Fair Share | 7 | no | [Chores](#area-chores) |
| Upkeep | 37 | 8 files (`upkeep_log.go`, `steward_upkeep.go`) | [Chores](#area-chores) · [Maintenance](#area-maint) (Upkeep now names service history) |
| Rhythms | 22 | no | [Routines](#area-routines) |
| Corkboard | 21 | no | [Family display](#area-display) · [Bulletin Board](#area-board) |
| Outings, Vitals | 7, 6 | ID `outings` | [Health](#area-health) |
| Driveway | 11 | no | [Vehicles](#area-veh) |
| Ledger | 10 | ID `ledger` | [Budget](#area-budget) |
| Dossier, Who's Who | 12, 9 | no | [Profiles](#area-profiles) |
| Huddle | 12 | no | [Family Meetings](#area-meeting) |
| Homestead | 17 | ID `homestead` | [Home care](#area-house) |
| Rolodex | 7 | no | [Contacts](#area-contacts) |
| Menagerie | 9 | no | [Pets](#area-pets) |
| Screen Time | new | `screen_time.go`, `ScreenTime.kt` | [Screen Time](#area-screentime) |
| Nudges, Where's my ride | — | `requests.go`, `Nudges.kt`, placeholder tiles | [Safety, check-ins and SOS](#area-safety) · [Chat](#area-chat) |
| Wrap-up (end-of-day summary) | — | `meals_stock.go` → `/api/wrapup` | [Meals](#area-meals) · [Notifications](#d-03j) |
| Trails, Trips | — | `trails.go`, `trips.go` | [Map](#area-map) (06G history) |
| Report a problem | — | `report.go`, `support.go`, `A: Report.kt` | [Server administration](#area-ops) |
| Driving detection | — | `driving.go`, `A: DriveDetector.kt`, `CarLink.kt` | [Map](#area-map) · [Safety](#area-safety) |
| Glance tiles | — | `A: GlanceTiles.kt` | [Home dashboard](#area-home) |

Planning sources outside the repository (owner batches B2–B7, the original drafts and worksheets) are summarized in this document and were not re-read.

### 8.2 How to use the directory

This is the minimum inventory. Expand both indexes after the audit. Distinct former modules keep a real editable home even when nested. Do not count pure aliases twice. Every new entry needs a stable ID, purpose, evidence, two editable lists, notes, permissions, validation and an index link. Keep user-facing Tools distinct from developer and Steward tools. Every individual tool must define its own setup, use, storage, effects of disabling, authorized Home tile and restoration. Preserve the owner’s unchecked lines; do not replace them with a combined summary.

**Proposed preset matrix.** Each row is a starting suggestion for that area, not a grant embedded in the role name. Apply only to eligible, enabled areas and valid audiences. Parent rows control navigation; a child row still needs its own grant. Apply module-specific restrictions from the section even when a row is broad. A restricted account can be granted a specific exception without changing presets.

| Code | Starting behavior |
|---|---|
| – | No routine access. Explicitly gated admin operations are separate. |
| V | View only what is shared with this membership. No editing or completion. |
| X | View plus an eligible interaction such as replying in an allowed chat, completing one's assignment or volunteering. No general editor. |
| O | Operate one's own controls, sessions or preferences. Never administer others. |
| P | Personal creation and editing plus eligible shared viewing and explicitly permitted participation. No general group editing. |
| S | Shared creation and own-item editing within the area. Additional shared edit, management or assignment needs explicit authorization. |
| B | Both P and S where the capability exists. Private by default when eligible. |

Never infer admin status, unrestricted delete, disclosure, export or tracking consent from a letter. `O` for Steward means permission to use an enabled interface, never to perform a forbidden underlying operation. A profile matrix is not a substitute for a per-action authorization table: each compound grant expands into per-action rows with their enforcement point (see the prototype's enforcement points in [§9.1](#s9)).

**Reading the matrix:** a dash on Cameras, AI & API access or Server administration means no automatic grant, not a deferred product. Separate a device’s permitted actions from the configuring member’s rights. Apply [03H](#d-03h) and [03I](#d-03i) to presets. A module marked P does not switch on tracking, cloud processing or sensor access. Each section’s linked decision sets the actual launch obligations; its editable checklist adds design detail and test candidates.

<a id="modules"></a>
### 8.3 Module and area index

44 editable module, child and platform areas plus 8 [individual tools](#tools) (Timers & Stopwatches was added by the owner's ideas review, [Q09](#d-q09)), and the [cross-cutting features](#cross-cutting) accepted in that review. These are workspaces, not a count of shipping modules. The phase column is a proposed first review or build milestone, not a delivery date.

| Workspace | Parent | First phase | Adult | Teenager | Older Child | Younger Child | Grandparent | Friend |
|---|---|---:|:---:|:---:|:---:|:---:|:---:|:---:|
| [Groups and membership](#area-groups) | — | M1 | V | V | V | V | V | V |
| [Family, accounts and settings](#area-family) | — | M1 | V | V | V | V | V | V |
| [Setup, invitations and devices](#area-devices) | Family, accounts and settings | M1 | O | O | V | V | O | O |
| [Home dashboard](#area-home) | — | M2 | P | P | V | V | P | V |
| [Home simulator and Account Experience Simulator](#area-sim) | Home dashboard | M2 | – | – | – | – | – | – |
| [Map](#area-map) | — | M4 | B | P | V | V | V | – |
| [Places, fences and reminders](#area-fences) | Map | M4 | S | P | V | V | V | – |
| [Safety, check-ins and SOS](#area-safety) | — | M4 | S | X | X | X | X | – |
| [Chat](#area-chat) | — | M4 | S | S | X | X | S | X |
| [Family Feed](#area-feed) | — | M4 | V | V | V | V | V | – |
| [Bulletin Board](#area-board) | — | M4 | S | V | V | V | V | – |
| [Calendar](#area-cal) | — | M3 | B | P | V | V | V | – |
| [Trip Planner](#area-travel) | — | M6 | B | P | V | V | V | – |
| [Tasks](#area-tasks) | — | M2 | B | P | X | X | V | – |
| [Single Tasks](#area-single) | Tasks | M2 | B | P | X | X | V | – |
| [Checklists](#area-check) | Tasks | M2 | B | P | X | X | V | – |
| [Chores](#area-chores) | Tasks | M3 | B | X | X | X | V | – |
| [Routines](#area-routines) | Tasks | M3 | B | P | X | X | V | – |
| [Rewards and stars](#area-rewards) | Tasks | M3 | S | X | X | X | – | – |
| [Habits and deductions](#area-habits) | Tasks | M3 | S | V | V | V | – | – |
| [Chore trades](#area-trade) | Tasks | M3 | S | X | X | – | – | – |
| [Meals](#area-meals) | — | M4 | S | X | X | V | V | – |
| [Recipes](#area-recipes) | Meals | M4 | B | P | V | V | V | – |
| [Pantry and shopping](#area-pantry) | Meals | M4 | S | X | X | V | V | – |
| [Profiles](#area-profiles) | — | M4 | O | O | V | V | V | – |
| [Pets](#area-pets) | Profiles | M4 | S | X | X | V | V | – |
| [Contacts](#area-contacts) | Profiles | M4 | B | P | V | V | V | – |
| [Health](#area-health) | — | M5 | P | P | – | – | – | – |
| [Budget](#area-budget) | — | M5 | P | P | – | – | – | – |
| [Bills and Subscriptions](#area-bills) | Budget | M5 | P | P | – | – | – | – |
| [Maintenance](#area-maint) | — | M5 | B | P | V | – | V | – |
| [Home care](#area-house) | Maintenance | M5 | S | X | X | V | V | – |
| [Vehicles](#area-veh) | Maintenance | M5 | B | P | – | – | – | – |
| [Other assets](#area-asset) | Maintenance | M5 | B | P | – | – | – | – |
| [Cameras](#area-cam) | — | M6 | – | – | – | – | – | – |
| [Tools](#area-tools) | — | M3 | V | V | V | V | V | – |
| [Family display](#area-display) | — | M4 | S | – | – | – | – | – |
| [Picture frame and media](#area-media) | Family display | M4 | O | O | V | V | V | – |
| [FamLogic Launcher](#area-launch) | — | M4 | O | O | V | V | O | – |
| [Steward](#area-steward) | — | M5 | O | O | O | O | O | – |
| [Speech, dictation and read-aloud](#area-voice) | Steward | M5 | O | O | O | O | O | – |
| [AI & API access](#area-api) | — | M5 | – | – | – | – | – | – |
| [Wearables and integrations](#area-companion) | — | M6 | O | O | O | – | O | – |
| [Server administration, backup and recovery](#area-ops) | — | M1 | – | – | – | – | – | – |

<a id="area-groups"></a>
### Groups and membership

`AREA-GROUPS` · M1 · v1.0 · approved behavior below · [Back to index](#modules)

One sign-in, separate memberships. A person can coordinate a household, check in with a care circle and join a friends group without pooling data.

**Current evidence · `b14168c`:** S: `circles.go` (`Circle`, `EnsureDefaultCircle`, `DeleteCircle`, `ErrLastCircle`), `/api/admin/circles*`, `/api/me/circles/*`; W: group admin pages; A: `FamilyGroupsTest.kt`. **Status:** observed partial. Circles are visibility filters inside one family data file; roles are server-wide on `Member`. **Gap:** no group tenancy, no Group Admin role, no archive, no second-admin approval or recovery period; the last-circle guard is not a last-admin guard.

**Related decisions:** [02A](#d-02a) · [02P](#d-02p) · [02Q](#d-02q) · [03D](#d-03d)

<a id="d-03a"></a>
#### 03A · Group creation

**Create groups** is a configurable server-account permission. Preset defaults are on for Adult, Teenager and Grandparent and off for Older Child, Younger Child and Friend. Membership roles in individual groups do not override the account setting. Server Admins can configure group creation limits.

The creator automatically becomes the first Group Admin of the new group, subject to the usual Group Admin Mode rules. Creation confers no additional authority in any existing group.

Acceptance example: a teenager with Create groups enabled can start a friends group and administer it without gaining administrative rights in their family group. Disabling the account permission blocks further group creation even if a membership preset would otherwise allow it.

[Decision finder](#decisions)

<a id="d-03b"></a>
#### 03B · Equal Group Admins

All Group Admins have equal authority. Record the original creator historically, without permanent privileges or a separate Group Owner role. Confirm and log administrative appointments and removals. Server Admins can intervene if a group becomes inaccessible.

Every existing group must retain at least one Group Admin. Unless deleting the group, the last Group Admin must appoint a replacement before leaving or relinquishing authority.

Acceptance example: after the founder appoints a second Group Admin, the founder may leave without transferring an ownership title. The remaining admin cannot step down while the group continues without a replacement.

[Decision finder](#decisions)

<a id="d-06a"></a>
#### 06A · Closing a group

**Archive** and **Delete** are separate actions. Archiving hides the group from normal navigation, preserves shared content and membership history, makes existing content read-only and suspends notifications, recurring tasks and automations. Authorized administrators can reactivate the group.

Deletion requires explicit confirmation and notification of current members. When there are multiple Group Admins, require approval from a second Group Admin before permanent deletion. Allow exceptional Server Admin intervention. Provide a configurable recovery period defaulting to 30 days. Move each member’s private records into their own Personal Archive (02P); permanently remove group-owned information after the recovery period without deleting individual accounts.

Acceptance example: archiving a vacation group stops its recurring reminders while keeping the itinerary readable to authorized members. Reactivation restores active use. In a group with two admins, one admin acting alone cannot finalize deletion. After approved deletion and expiry, members retain their accounts and private records, not the shared itinerary.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| One server holds one family. Inside it, "circles" (Family, Grandparents, Friends…) decide who sees whom, and whose location, but everything else is shared family-wide. | **Change** | Groups are separate spaces with their own members, data and settings ([03A](#d-03a)). |
| Roles (parent, grandparent, older child, younger child; teen defaults) apply across the whole server. | **Change** | Editable role presets per membership ([03I](#d-03i), [03H](#d-03h)). |
| A main admin (the console's admin password) and family admins; only the main admin appoints admins. | **Change** | Equal Group Admins ([03B](#d-03b)) and a separate, rarely used Server Admin Mode ([02A](#d-02a)). |
| The admin switches modules on or off for the family; apps hide what's off and the server refuses it. | **Keep** | Per group. Off stores nothing new. |
| The family's name, and an initial taken from it ("The Smiths" → S) used as its crest. | **Keep** | Per group. |
| No way to close a family. | **New in v1.0** | Closing a group ([06A](#d-06a)). |

#### Features

- [ ] Named groups with a recognizable crest, member directory, invitation status and a visible current-group switcher.
- [ ] Show the effective preset and overrides inside each membership, not as a global rank.
- [ ] Equal Group Admins, history controls and reversible archiving.
- [ ] Add a feature…

#### Functions

- [ ] Preview which group an invitation joins before accepting. Switch without a fresh sign-in but load that membership's permissions first.
- [ ] On removal, invalidate open subscriptions and previews. Keep an unsent edit bound to its old group for safe resolution, never silently repost it.
- [ ] Preview a new member’s historical access separately from current group membership; stop removal of the last manager without a handoff or closure.
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Treat group ID as part of every record lookup, cache key, search scope and delivery job. Discover whether old circles represented filtering rather than tenancy before mapping records. Never duplicate ambiguous history into several groups by default.

#### Build contract

| | |
|---|---|
| Key | `core.groups` |
| Records and storage | Group, membership, invitation, admin appointment (app DB, plaintext); archive state |
| Actions | create group (account flag 03A), invite, accept, switch, appoint/remove Group Admin, archive, reactivate, delete (second admin approval), leave |
| Clients | W A L; I read-only (`groups.list`) |
| Tiles | Group switcher badge counts (not a tile) |
| Jobs and notifications | Deletion recovery-period purge; invitation expiry |
| When switched off | Not switchable |
| Slice | [S04](#slices) |
| Checks | QA-GROUPS, GRP-01, GRP-02, ISO-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-GROUPS` · not run

- [ ] Sign in as an Adult in Cedar and a Friend in Lake. Switch while a Cedar search is pending. Its late result and counts never appear in Lake.
- [ ] Archive Cedar while Lake is active. Cedar jobs stop and its private owners keep their data; Lake jobs continue.

<a id="area-family"></a>
### Family, accounts and settings

`AREA-FAMILY` · M1 · v1.0 · approved behavior below · [Back to index](#modules)

Separate the account that signs in from the person a record describes. Support a dependent or other profile with no login, without creating another kind of user account.

**Current evidence · `b14168c`:** S: `accounts.go`, `owner.go`, `roles.go`, `kids.go` (younger, older, teen presets), `access_summary.go`, `deletes.go`, `password.go`, `app_prefs.go`; `DELETE /api/admin/members/{id}`; A: `FamilyAdmin.kt`, `Access.kt`, `Settings.kt`. **Status:** observed partial. **Gap:** deletion is immediate (no 02T grace period, Personal Archive or 02S handling); no suspension state; roles are not editable presets with overrides (03H/03I).

**Related decisions:** [02A](#d-02a) · [03H](#d-03h) · [03I](#d-03i) · [06AP](#d-06ap)

<a id="d-02o"></a>
#### 02O · Revoking a personal space

Across all supported modules, warn the administrator before disabling a member’s personal space. Existing records remain private and encrypted. The owner can still view, export or delete them under the usual deletion safeguards, but cannot create or edit personal records. Never transfer them to a shared space automatically. Restoring the permission immediately restores normal functionality for retained records. This decision does not cover account suspension or leaving a group.

Acceptance example: after a teenager’s personal Budget space is disabled, they can export past transactions but cannot edit them or add new ones. No private amounts appear in household totals. Re-enabling the space restores normal access without reimporting the data.

[Decision finder](#decisions)

<a id="d-02p"></a>
#### 02P · Leaving or being removed from a group

On voluntary departure or removal, place the member’s own private records in an encrypted account-level Personal Archive outside active groups. The owner can review, export or delete those records, recover them on rejoining the original group, or selectively import eligible records into a permitted personal space in another group. Review former group references and permissions before transfer to prevent disclosure. Never transfer automatically.

Shared content stays with the original group. Immediately revoke the former member’s access through that membership to shared content, conversations, locations and other members’ data. The archive does not preserve those access rights. This decision concerns group departure, not suspension or deletion of the server account.

Acceptance example: after leaving Cedar, a person can export their own private budget and selectively import eligible entries into their personal space in Lake. A reference to a Cedar household receipt grants no access to that receipt, and no entry appears in Lake’s shared ledger.

[Decision finder](#decisions)

<a id="d-02q"></a>
#### 02Q · Membership and account suspension

Group Admins can suspend a membership within their own group. Only Server Admins can suspend an account across the server. Permanent account deletion is a separate process. Suspension preserves data, settings, layouts and history without triggering the Personal Archive.

Immediately revoke applicable sessions and agent permissions, prevent new activity under the suspended identity within the affected scope, and pause applicable personal automations and notifications. Record the reason and responsible administrator. Allow optional expiry. Reinstatement restores normal access subject to fresh authentication.

Acceptance example: suspending a Cedar membership blocks access and agent actions in Cedar but leaves Lake unaffected. Suspending the server account blocks both. Neither action deletes records or transfers them to the archive.

**Owner decision, 20 December 2026 (GRP-02):** suspension is its own membership state, separate from removal and re-invitation. A suspended person stays a member with records, settings and place intact, and loses access in that group only until a Group Admin reinstates them with one action. A Group Admin cannot be suspended (remove the admin role first) and nobody can suspend themselves. Removal remains the way to end membership and send private records to the Personal Archive.

[Decision finder](#decisions)

<a id="d-02r"></a>
#### 02R · Authority to delete an account

Server Admins can delete accounts. A user can delete their own account only when the configurable **Allow account deletion** permission is enabled. The permission defaults to on for Adult, Grandparent and Friend, and off for Teenager, Older Child and Younger Child. These are editable preset defaults, not hard-coded restrictions.

Group Admin authority permits removal from that group, not deletion of another person’s server account. The last Server Admin must transfer administrative authority before deleting their own account. The deletion process and data disposition are separate decisions.

Acceptance example: a Group Admin can remove a member from Cedar but cannot delete the member’s account or their membership in Lake. Even with self-deletion enabled, the sole Server Admin cannot delete their own account before transferring authority.

[Decision finder](#decisions)

<a id="d-02s"></a>
#### 02S · Data after permanent account deletion

Offer a personal data export before deletion and explain what will remain. Immediately revoke the account’s API credentials and device sessions when deletion takes effect. Permanently remove private tasks, calendars, notes, health and financial records, the Personal Archive, account settings, Home layouts and personal location history from the live system.

Retain group-owned and shared tasks, checklists, calendar events, financial and maintenance records in their existing groups. Retain messages sent to others in recipients’ conversations. Attribute historical contributions to “Deleted user.” Preserve administrative audit records under the audit retention policy. Existing encrypted backups expire under their separate retention schedule.

Acceptance example: deleting an account removes its private budget and Personal Archive, but the household’s shared bill history remains intact, prior recipients retain sent messages, historical attribution reads “Deleted user,” and the old credentials no longer work.

<a id="export-my-data"></a>**Export My Data (added 13 December 2026: IDEA-325, [Q13](#ideas-review)).** Comprehensive personal data portability in v1.0. One on-demand export covers all eligible personal data or a selection by module, group, date range and whether attachments are included. A preview shows what is included and excluded and the estimated size. The export has an offline HTML index, machine-readable structured data and open formats where practical: Markdown for notes and documents, iCalendar (.ics), vCard (.vcf), Markdown, CSV or JSON for tasks, chores and routines, CSV or JSON for finances and Health, GPX or GeoJSON for location, original photos and files, and JSON for preferences and Home layouts. Exports can be password-protected, and encryption is required when sensitive data is included; each has a manifest and checksums. Data moves between independent FamLogic servers, with selective module or record import, duplicate detection and merge, skip or replace options. Group ownership is preserved and shared-record export policies are enforced. Other people’s private information, authentication credentials, encryption keys and integration secrets are excluded. Imported permissions confer no authority on the destination. A personal export is not an administrative backup ([05D](#d-05d)).

[Decision finder](#decisions)

<a id="d-02t"></a>
#### 02T · Account deletion grace period

Use a configurable recovery period, defaulting to 30 days. On confirmed deletion request, immediately disable ordinary account access and revoke active sessions and credentials. Preserve the data in a pending-deletion state, display the scheduled permanent deletion date and allow cancellation through authenticated recovery. Apply 02S when deletion becomes permanent.

An authorized human may explicitly choose immediate deletion with an additional confirmation. AI agents cannot bypass the recovery period. All authority and last-admin restrictions in 02R still apply.

Acceptance example: with the default period, an old device session stops working immediately, but an authenticated recovery request before the deadline can cancel deletion. An agent requesting immediate deletion cannot skip the waiting period.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Each person has a name, an emoji or photo icon, a colour and a role, and can have a username and password to sign in again after a reinstall. | **Keep** | Plus pronouns and preferred name from the profile ([06AP](#d-06ap)). |
| At first setup, whoever used the admin password adds themselves as a parent and admin; the admin password keeps working for recovery. | **Change** | No shared admin password. The first account is created with recovery codes; Server Admin needs reauthentication ([06B](#d-06b), [06BD](#d-06bd)). |
| Passwords are stored with PBKDF2-SHA256 (600,000 rounds). | **Change** | Argon2id ([§12.5](#data-design)). |
| Admin Mode is switched on per request by the app (a header or URL flag), with no password, expiry or record. | **Change** | Elevation with reauthentication, an expiry and an audit entry ([02A](#d-02a)). |
| Admins in Admin Mode reach children's own things (to-dos, budget, trackers, events); never another grown-up's. | **Change** | Group Admin Mode opens no one's private content; only Chat Supervision and Server Admin do ([02A](#d-02a), [02B](#d-02b)). |
| Removing a person deletes them at once. | **Change** | Suspension, a grace period and defined handling of their data ([02Q](#d-02q), [02S](#d-02s), [02T](#d-02t)). |
| "What can they do?": plain sentences listing what someone can see and do, from their role, switches and the family's privacy rules. | **Keep** | Generated from the capability table ([§12.4](#capabilities)). |
| App choices follow the account: theme, light or dark, the bottom bar, where Steward's button sits, Home's columns, and modules hidden for oneself. | **Keep** |  |
| The family's time zone (from the server's TZ, or the first grown-up's browser) and clock style (12, 24 or the phone's choice). | **Keep** | Per group, with a personal override. |
| A few colour palettes with light and dark versions (Muted Dracula by default), serif headings over sans text. | **Keep** | Starting look for [§7](#s7). |
| Younger children have no settings except colours; a parent gets in by holding the family name. | **Keep** | Governed by the role preset and the parent PIN. |
| A family parent PIN unlocks settings on a child's device or a display. | **Keep** | Per group, set by a Group Admin. |

#### Features

- [ ] Grouped member list with a short explanation once per preset. Compact panels for modules, personal spaces, shared actions, Home, speech, devices and admin eligibility.
- [ ] Show effective access and why a toggle is locked; do not hide another user's private data behind an admin preview.
- [ ] Member status, scope of suspension and a protected Personal Archive.
- [ ] Optional yearly privacy check-up for each person, covering location, profile, posts and other shared data ([06F](#d-06f)). (IDEA-320)
- [ ] Managed Account Handover: a guided move from a managed to an independent account, with advance notice, a review of every grant and new credentials and recovery ([handover](#account-handover)). (IDEA-322)
- [ ] Export My Data: on-demand personal export by module, group, date range and attachments, in open formats, with encrypted archives and selective import on another server ([export](#export-my-data)). (IDEA-325)
- [ ] Add a feature…

#### Functions

- [ ] Create a preset from intentionally selected settings, not another person's content, memberships or device secrets. Preview changes before applying.
- [ ] Link a future account to a profile only after confirming identity. Preserve old references without granting automatic access to all related records.
- [ ] Show the difference between suspending one membership, removing it and deleting the whole account before confirmation.
- [ ] Schedule a handover review for a date; nothing changes until the handover is completed. (IDEA-322)
- [ ] Preview an export, download an encrypted archive, and import selected modules elsewhere with duplicate handling. (IDEA-325)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Membership management is a separate admin action, never implied by viewing a directory. The simulator uses synthetic values; an admin can manage layout policy without fetching private rows. Do not derive access from a display name or apparent age. A handover never changes rights by age alone. A personal export never includes other people’s private information, credentials, encryption keys or integration secrets, and imported permissions confer no authority on the destination server (IDEA-322, IDEA-325).

#### Build contract

| | |
|---|---|
| Key | `core.accounts` |
| Records and storage | Account, credential, profile link, preset link and overrides, suspension, deletion grace state, Personal Archive (encrypted); handover (target, trigger, review items, state); personal export job (selection, manifest, checksums, encryption) |
| Actions | create account, edit own profile, set preset, override grants, suspend/reinstate membership, delete account (02R), restore within grace (02T); start or schedule a handover review, complete a handover, export my data, import an export |
| Clients | W A; L for own profile |
| Tiles | People (`people`) for directory |
| Jobs and notifications | Grace-period expiry → Personal Archive and purge (02S, 02T) |
| When switched off | Not switchable |
| Slice | [S03](#slices), [S05](#slices) |
| Checks | QA-FAMILY, GRP-02, ADM-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-FAMILY` · not run

- [ ] Copy an Adult preset from an admin, rename it Helper and apply it to a new member. No admin eligibility, personal notes, consent choices or sessions are copied.
- [ ] Remove a member from Cedar. Their private records remain encrypted and exportable, never reassigned to the household.
- [ ] A scheduled birthday triggers review, not a permission change. After independent recovery is established and handover completes, the former guardian cannot use supervision to read previously supervised messages. The account holder keeps their history, family calendar and chosen voluntary shares and controls their own privacy. (IDEA-322)
- [ ] After handover, preview an export of personal notes, Health and Home layouts. Unlock the encrypted archive offline, browse its HTML index and verify checksums. Selectively import onto another server, resolve a duplicate without creating extra copies, and verify that private household records, secrets and elevated privileges did not transfer. (IDEA-325)

<a id="area-devices"></a>
#### Setup, invitations and devices

`AREA-DEVICES` · M1 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Family, accounts and settings](#area-family)

Make first setup, joining, reconnecting and replacing a phone understandable from each applicable primary client, including a browser alone.

**Current evidence · `b14168c`:** S: `accounts.go`, `/api/join`, `/join/{code}`, `/api/invites`, `phoneadmin.go`, `health.go` (phone app version and battery), device removal routes; W: `join.js`, devices page; A: `SetupScreen.kt`, `MainActivity.kt` deep links. **Status:** observed. **Gap:** one device token per person (“signed in elsewhere”); verify multi-device sessions against 06B/06C.

**Related decisions:** [02Q](#d-02q) · [04B](#d-04b) · [06AX](#d-06ax) · [06BE](#d-06be)

<a id="d-06b"></a>
##### 06B · Account creation and device onboarding

Distinguish creating an account, joining a group and signing into an existing account. Require neither an email address nor a phone number. Make sign-in methods configurable per account: username and password, passkey, reusable member code, temporary QR or numeric pairing code, approval from an existing authorized device, and emergency recovery codes.

**Setup password** (decided by the owner, 20 December 2026). Until first-run setup finishes, anyone who can reach the server could claim ownership, so setup is protected by a setup password the person running the server sets in `FAMLOGIC_SETUP_PASSWORD` (compose file or environment; at least 12 characters). First-run setup asks for it once, in the setup request, and compares it in constant time. It is never printed or logged, never returned, and not used after setup. When it is unset the server still starts, but setup is turned off: `GET /v1/setup` reports `setupEnabled: false`, `POST /v1/setup` answers 403 with a plain instruction to set it, and the start-up message says so. Five wrong tries in a minute answer 429. A finished server answers 409 whatever is sent. No one-time code is printed in logs.

QR setup automatically configures the server address. Temporary pairing codes expire after 15 minutes or first use, whichever comes first. Authorized users can regenerate or revoke reusable member codes. Provide a dedicated **Set up a child’s device** wizard that does not require the child to know credentials or server addresses.

Restore saved settings, layouts and preferences automatically after sign-in. Offer to sign out the same account’s other devices when replacing a device, only after successful authentication.

Acceptance example: an authorized parent pairs a replacement tablet with the child’s existing account by QR code. The saved Home layout returns without creating a new account or membership. The QR code cannot be reused, and choosing to sign out the child’s other devices leaves unrelated family sessions intact.

**Group invites by QR (added 13 December 2026, IDEA-324).** A group invitation can be shown as a short-lived QR code on a TV or display. It is separate from device pairing, and each join still needs an admin’s approval.

[Decision finder](#decisions)

<a id="d-06c"></a>
##### 06C · Device management

Provide a dedicated **Devices** section with configurable controls for managed accounts and shared displays. Owners manage their own devices, authorized guardians manage designated children’s devices, and Group Admins manage shared displays belonging to their group. Group Admin status alone does not confer control over members’ personal devices.

For each registered device, show its custom name, model, operating system, installed FamLogic version, last activity, last synchronization, online/offline status, signed-in account, device type, Launcher mode and pending updates. Show battery level and charging status where supported and last-known location only where authorized.

Subject to authorization and operating-system support, allow ringing the device, displaying a custom message, requesting a location update or immediate synchronization, signing out, revoking device authorization, clearing only cached FamLogic data, pushing updated Launcher settings and Home layouts, and requesting an application update. Exclude factory resets, unrestricted filesystem access and general remote control of the device.

Acceptance example: an authorized guardian can ring a designated child’s supported tablet without a location grant. That action does not reveal its location. A Group Admin can update the group’s shared display layout but cannot use that role to sign out another adult’s personal phone. Clearing the FamLogic cache leaves unrelated device files untouched.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A phone joins with an invite link or QR code; displays join and a parent approves them. | **Change** | Separate account creation, group joining and sign-in, with pairing codes that expire after 15 minutes or first use, and a child-device wizard ([06B](#d-06b)). |
| A person may be signed in on a few devices; one more signs out the one used longest ago; a reset link signs them all out. There's no devices page. | **Change** | A Devices section with names, versions, last sync and revoke ([06C](#d-06c)). |
| Each phone reports its app version and anything that could stop it sharing (no "Allow all the time", battery restrictions), so problems show before they matter. | **Keep** | Shown in Devices. |
| If a phone that shares its location goes quiet for hours, the people it shares with get one "hasn't been in touch" alert. | **Keep** |  |
| When FamLogic Launcher on the same phone has joined as the same person, the phone app hands sharing and alerts over to it (only apps signed with the same key may ask). | **Keep** |  |
| A family admin's phone can open the people pages (invite, roles, sign-in link, remove) in Admin Mode. | **Change** | Group Admin Mode with reauthentication ([02A](#d-02a)). |

##### Features

- [ ] Distinct flows for a new server, joining an existing group, adding a device to an existing account and provisioning a shared screen.
- [ ] Registered devices show owner or display, actual mode, last contact and revocation status. Distinguish a reusable member code from a one-time invitation.
- [ ] Pairing, replacement sign-in and role-scoped device actions.
- [ ] Group invites by short-lived QR code on a TV, separate from device pairing; every join needs admin approval ([06B](#d-06b)). (IDEA-324)
- [ ] Add a feature…

##### Functions

- [ ] Explain where an authorized adult can copy a child's member code. Never show credentials to a directory viewer.
- [ ] On new sign-in, offer to sign out this account's other devices, preselected but reversible. Authenticate successfully before revoking anything.
- [ ] Offer authorized Ring device with explicit target, start, cancel, expiry and offline status. Do not claim a silent phone rang merely because a request queued.
- [ ] Offer a deliberate choice about the same account’s other sessions only after a replacement sign-in succeeds.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Keep session identity separate from installed product: a Launcher phone is not necessarily a TV. Preserve unrelated shared displays. Separate hardware permissions from server grants. Make administrative device actions visible in an audit trail without logging member codes.

##### Build contract

| | |
|---|---|
| Key | `core.devices` |
| Records and storage | Device, pairing code, session, product and edition identity, last contact |
| Actions | pair device, name device, sign out device, revoke all, set device mode |
| Clients | W A L D |
| Tiles | Devices (`devices`, admins) |
| Jobs and notifications | Silent-device alert; stale session expiry |
| When switched off | Not switchable |
| Slice | [S03](#slices), [S08](#slices) |
| Checks | QA-DEVICES, OFF-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-DEVICES` · not run

- [ ] Fail a replacement sign-in, then succeed with sign-out selected. Only the intended prior personal sessions end; another member and an independently paired display remain signed in.
- [ ] Attempt a replacement with an expired pairing code. No old session is destroyed and no device is silently enrolled.
- [ ] Scan a group invite QR on the living room TV: the join waits for admin approval, the code expires on time, and it cannot pair a device. (IDEA-324)

<a id="area-home"></a>
### Home dashboard

`AREA-HOME` · M2 · v1.0 · approved behavior below · [Back to index](#modules)

Give each person a useful first screen without making the dashboard another database.

**Current evidence · `b14168c`:** S: `webhome.go`, `app_prefs.go` (`HomePreset`, empty layout allowed), `kids.go` (`homeTiles`, `gridSize`); W: Arrange, Compact with Undo, page/scroll mode; A: `HomeScreen.kt`, `HomeGrid.kt`, `HomeShell.kt`, `TileSetup.kt`, `GlanceTiles.kt`, `Upright.kt`, `RotationController.kt`; tests `HomeGridTest`, `TileSetupTest`, `UprightTest`, `RotationLockTest`. **Status:** observed. **Gap:** registries differ by client (see [tile worksheet](#s7)); no cross-group tiles (03K).

**Related decisions:** [03J](#d-03j) · [06E](#d-06e) · [06AM](#d-06am) · [06AX](#d-06ax)

<a id="d-03k"></a>
#### 03K · Cross-group Home tiles

Supported tiles offer a **Data source** setting: active group, a specific authorized group, multiple selected groups or all eligible groups. Allow independent single-group tiles and combined views. Identify each item’s originating group and support group-specific colors or icons. Keep underlying records and permissions isolated; combining a view does not share or copy records between groups.

Require an explicit destination for creation from a combined view. Immediately remove information when access is lost. Apply separate display permissions to cross-group tiles on shared devices.

Acceptance example: a combined Home calendar shows authorized Cedar and Lake events with their source labels. Creating an event requires choosing its destination. Losing access to Lake removes its events without affecting Cedar. A kitchen display authorized only for Cedar cannot show Lake events.

**Built in S10 task 7 (Proposed engineering choices):** every tile instance can carry settings in the saved layout, limited to what the tile catalog declares (booleans, text, whole numbers and choices); the server refuses anything else. A tile marked `source` offers the Data source setting: This group only (the default), Chosen groups (up to 20) or All my groups, stored as the group ids only. The web Home reads each chosen group through its own API and permissions, shows the group's name beside every item when more than one group is combined, and drops a group that refuses at once; the board tile can also be limited to one board when it reads a single group. The Bulletin Board, Family Feed and My tasks tiles support it so far. Opening an item still goes to the active group; choosing the destination group for creating from a combined view, group colors and icons, and per-display source limits are later tasks. The clock's 24-hour setting and the note tile's text now work, and the note tile is offered.
**Built in S10 task 8 (Proposed engineering choices):** the `calendar` tile, Upcoming events, shows the next event on a 2x1, the next three on a 2x2 and the next five on a 4x2, each with Today, Tomorrow or the day and the time, skipping events that have finished. It supports the Data source setting and a Look ahead choice (a week, two weeks or a month). Starter templates that already name `calendar` now include it.
**Built in S10 task 9 (Proposed engineering choices):** three more Home tiles for modules already built, all with the Data source setting: My chores (open chores that are mine, with their stars), My stars (my balance and the latest change) and Meals today (today's planned meals by slot). The starter templates that name chores, rewards and meals now place them. Tiles for routines, maintenance, shopping, the map and the others the starters name follow as their web components are ready.

**Added in XC-SEARCH task 4 (Proposed engineering choices):** a Search tile (`search`, 2x1, 2x2, 4x2): a search box that opens Universal Search with the words typed, and with room the person's last three recent searches. It needs no permission and holds no data.

**Added in XC-SEARCH task 5 (Proposed engineering choices):** a task or calendar event result opens that record itself (`#/tasks?task=<id>`, `#/calendar?event=<id>`), inside the result's own group; the screen reads the id once and the address returns to the plain screen. Other modules open their own screen until they have an addressable record view.

**Added in XC-SEARCH task 6 (Proposed engineering choices):** recipe and contact results open that record (`#/groups/recipes?recipe=<id>`, `#/groups/contacts?contact=<id>`), read once. Profile cards, board notices and feed posts open their screen until they have a single-record view.

**Built in S10 task 10 (Proposed engineering choices):** the `routines` Home tile (My routines) lists the routines that include the viewer, in start order, across the chosen groups, each group read through its own permissions. It opens Tasks. Reference sheets and retired routines are left out.

**Built in S10 task 11 (Proposed engineering choices):** a shopping list is an ordinary checklist (S11), so there is no second list model. The `checklists` tile shows how many lines are open across the chosen groups and, when taller, each open checklist with its first lines. The `shopping` tile shows the open lines of one checklist in the active group: the one chosen in its settings, else the first whose title mentions shopping or groceries, else the first checklist. Both are read-only and open Tasks. A group-level "this is the shopping list" setting is left to the meals work.

**Built in S10 task 12 (Proposed engineering choices):** the `maintenance` tile, Maintenance due, reads the one group-wide due call across the chosen groups and lists the most urgent jobs (overdue first, then soon, then by date), each with its asset and when it is due or how much use is left. It opens Maintenance. The Meals today tile now opens the meal plan directly.

**Built in S10 task 13 (Proposed engineering choices):** the `family_members` tile shows the living people of the chosen groups (not pets or remembered cards) as badges, by name when taller, using each person's own icon or initial and colour ring. The `wake_up_clock` tile shows what the Wake Up Clock says now for the schedules the viewer can see, in words and a shape that does not rely on colour, and re-reads when the clock is due to change. Every tile takes only an `api`, its `sources` and its settings, and a `readOnly` prop that drops its tap link, so a shared screen can reuse the same tiles with its own rights.

**Built in S10 task 14 (Proposed engineering choices):** named Home pages. A layout can carry `pageNames`, a list of up to 20 names of up to 40 characters by page number; a blank or missing entry reads "Page N". A save that leaves `pageNames` out keeps the stored names, and an empty list clears them. The web Home shows a page selector when there is more than one page, names the page breaks, and offers a Page names section while arranging. Pages are still `row / pageRows`, so every existing layout is unchanged.

**Built in S10 task 16 (Proposed engineering choices):** time-of-day pages (IDEA-022). A layout can carry `pageRules`: a mode (off, suggest or automatic; off by default) and up to 20 rules tried in order, each naming a page and holding on days of the week, a time window on the person's own clock (an end before the start runs past midnight) and/or a Day Profile kind for the person's own day; a rule needs at least one condition. Automatic goes to the page, and Suggest offers it, only when Home opens or the person comes back to it; neither moves a tile or interrupts anything, and the person can always switch page by hand. A save that leaves `pageRules` out keeps the stored rules; mode off with no rules clears them. The web Home has Pages by time of day under Arrange. Not built: Timeline block, routine, device and location conditions, and Android.

**Built in S10 task 15 (Proposed engineering choices):** the **Add a tile** gallery replaces the two drop-downs: every tile that can be added is listed by name with each size drawn to scale on this device's grid, with the catalog's own words for what it shows at that size, and choosing a size adds it. The previews show the catalog's descriptions rather than live sample data. The **Today** starter is an optional template built from ordinary tiles (summary, calendar, my tasks, chores, routines, meals, board); it is never a forced landing screen and leaves out tiles for modules that are off.

**Built in S10 task 16 (Proposed engineering choices):** starters leave out tiles of a tool the group has switched off. A catalog tile can name its `tool` (today the Wake Up Clock tile names `wake`), and a starter asks the group's tool switch before placing it. Tiles of modules a person has no view access to are still placed and show their own refusal; filtering those too is left to a later task.

**Built in S10 task 17 (Proposed engineering choices):** web Home uses a tablet's and a desktop's width, as Android does. Once signed in the page is up to 56rem wide from 600 px and 72rem from 960 px; Home and the calendar use all of it (Home's grid has 2 columns on a phone, so a starter's tiles show one to a row, and 4 on a tablet and a desktop, so they show two across; a layout someone has saved keeps the grid it was saved with), and other screens such as lists and forms keep a readable 40rem. Setup, sign-in and the recovery kit stay narrow. This is one change to the shared page shell, not a Home-only exception.

**Built in S10 task 18 (Proposed engineering choices):** starter layouts leave out a tile when the person cannot view the capability area its module reads (routines read the tasks area; the group summary and the server tile have no area and stay), so the first Home has no tile that cannot load. The check runs on the server per person; the Add a tile gallery shows each size's description under the size instead of clipped inside it.

**Built in S10 task 19 (Proposed engineering choices):** action badges (IDEA-024). A badge marks only what is overdue or waiting on the person, shows a symbol and words so it never relies on colour, and is never raised by an ordinary list or an unread count. `GET /v1/groups/{groupId}/home/badges` says per group whether badges are allowed: false when the person's notification settings mute the group, including a temporary mute still running; Silent mode still allows them, and urgent notices are not badges. My chores (open and past due) and Maintenance due (overdue) are the first tiles to show one; the other tiles and calendar invitations waiting for a reply come next. The three IDEA-024 checks stay unchecked until a real client has run them.

**Built in S10 task 20 (Proposed engineering choices):** two web tiles. Countdown (calendar, IDEA-026) lists days to the next occurrence of each upcoming event within a year, soonest first, one row per event, with a Count in setting of Days or Sleeps (the child-friendly view); it only counts and never starts a timer. Next family meeting reads each chosen group's next meeting and shows when it is, and on a taller tile who chairs it and the first agenda items; it opens Tools. Both read each group through its own permissions. Custom dates, hand ordering, photos, progress bars and milestone alerts are not built.

**Built in S10 task 21 (Proposed engineering choices):** action badges also appear on My tasks (open tasks assigned to the person and past due) and on Upcoming events (required invitations the person has not answered, for events that have not started; optional invitations never badge). Both follow the same per-group badge read as My chores and Maintenance due, so a muted group raises none. No other tile raises an action badge.



[Decision finder](#decisions)

<a id="d-06d"></a>
#### 06D · Home dashboard starter layouts

When no saved layout exists, suggest a starter template based on the member’s role preset. Templates are starting points, not role restrictions. Let users choose any template, including Blank. Provide a live preview before applying or replacing a layout. Group Admins can create, save and distribute custom starter templates. Automatically exclude tiles for disabled or unauthorized modules.

| Built-in template | Suggested tiles |
|---|---|
| Family overview | Calendar, weather, tasks, map, meals, bulletin board |
| Productivity | Tasks, checklists, calendar, routines, reminders |
| Household management | Meals, shopping, budget, maintenance, calendar |
| Teenager | Calendar, assignments, chores, rewards, chat |
| Child | Chores, routines, rewards, family calendar |
| Easy Viewing | Large illustrated tiles, routines, Wake Up Clock, family members |
| Grandparent | Family calendar, photos, chat, weather |
| Minimal | Clock, weather, upcoming events |
| Blank | No tiles |

Support separate saved layouts by group, device type and Launcher mode. Preserve intentionally empty layouts. A template update must never overwrite a customized layout. Restore saved layouts after reinstall or replacement sign-in as in 06B.

Acceptance example: a member with the Grandparent preset chooses Productivity on a tablet and Blank on a phone. The preview omits disabled modules. After an administrator updates the template and the member reinstalls the app, the customized tablet layout and intentionally empty phone layout remain intact.

**Extended 13 December 2026 (IDEA-001, [Q02](#ideas-review), option B).** A **Today** starter template is included: an optional, customizable Home template or additional Home page, not a separate module or forced landing screen. It fills ordinary rearrangeable tiles from authorized source records and respects Easy Viewing, Launcher, managed layout locks and module availability. Saved and intentionally blank layouts are preserved ([REQ-09](#s3)).

**Extended 13 December 2026 (IDEA-021, IDEA-023, [§13](#ideas-review)).** Home supports named, independently arranged **pages**, reached by swiping or direct selection, preserving Free scrolling and existing tile positions. A person can **share** a page or a whole layout with selected people or groups, keep personal templates, duplicate across devices, and import or export a layout file, with a preview. An import adds pages without replacing existing layouts, adapts to compatible screens and optionally carries appearance settings. Sharing transfers structure, never underlying private data or permissions: private tile targets become configurable placeholders, and managed restrictions are preserved. No online gallery is required at launch.

<a id="easy-viewing"></a>**Easy Viewing starter layouts (added 13 December 2026, IDEA-323).** Editable, optional starter layouts: Photos & Family, Communication Only, Daily Essentials, and Care & Support. They offer adjustable text and icons, simpler navigation, optional descriptive labels, high contrast, read-aloud, optional confirmation prompts, less clutter, configurable persistent navigation, authorized remote layout help and a return to Standard without losing customization where permitted. They show authorized content only. They are not roles or age-based restrictions: choosing one changes no permissions and gives no one else control.

Acceptance example: an adult chooses Photos & Family, personalizes it, then returns to Standard. Their permissions, helpers and saved customizations are unchanged.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Each person arranges their own grid of tiles. A tile keeps its place ("2x2@1,3"), gaps included; moving one pushes only the tiles it would cover; a same-size tile swaps; **Compact** packs everything up. Narrower screens keep their own layouts. | **Keep** | Grab-and-drag with keyboard and screen-reader moves (project rule). |
| A tile is a shortcut when small and a live mini version from 2×2 (Chores ticked right on the tile, the next events, the lists). | **Keep** |  |
| Glance tiles: weather at home (Open-Meteo, position rounded to about 1 km, cached 30 minutes), a countdown to a date, "Start a routine" for chosen people. A tile's settings ride in its id, so they follow the layout to every device. | **Keep** |  |
| Turning a phone sideways leaves Home where it is on the glass; tile contents turn to read upright. | **Keep** | Project rule. |
| Text shrinks to fit whole words; a list that overflows by a little squeezes its spacing instead of scrolling. | **Keep** |  |
| Parents arrange children's Home in the web console as a list. | **Change** | The layout simulator ([06E](#d-06e)). |
| No starter layouts. | **New in v1.0** | Starter templates by role preset ([06D](#d-06d)). |
| Every tile shows the one family. | **Change** | A data source per tile across groups ([03K](#d-03k)). |

#### Features

- [ ] Saved layouts per membership, surface and viewing mode, including named presets, page boundaries, deliberate gaps and repeated configured tiles.
- [ ] Page-based scrolling starts as the default. Free scrolling is selectable without deleting positions. Easy Viewing gets the same customizable grid, not a mandatory map.
- [ ] Multi-source, clearly labeled tiles and optional starter layouts.
- [ ] **Today** as an optional starter template or additional page built from ordinary tiles, never a forced landing screen. (IDEA-001)
- [ ] A Universal Search tile and button ([XC-SEARCH](#xc-search)) and a Quick Add entry ([XC-QUICKADD](#xc-quickadd)).
- [ ] Tile gallery with a live preview of each supported size, using sample data where appropriate, the device's dimensions and Easy Viewing ([06E](#d-06e)). (IDEA-020)
- [ ] Named Home pages, reached by swiping or direct selection, each independently arranged; Free scrolling and tile positions are preserved. (IDEA-021)
- [ ] Time-of-day pages: choose which existing personal page shows by time, weekday, Day Profile, Timeline block, routine, device or authorized location condition, in Disabled, Suggest or Automatic mode. (IDEA-022)
- [ ] Layout sharing: send a page or whole layout to people or groups, personal templates, cross-device duplication and layout file import and export. (IDEA-023)
  - Built in S10 task 22 (Proposed engineering choices): layout files. While arranging, "Layout files" saves one page or all pages as a `.json` file and adds pages from a file after a preview. A file holds structure only: tile, size, place, page names and ordinary settings. A checklist, camera, board or board note, a note's own words, a launcher folder's apps and a tile's Data source are never written, and are dropped again on reading, so those tiles ask to be chosen again. Adding puts the new pages after the existing ones and changes nothing there; page rules are not carried. Tiles this version lacks, sizes not offered and tiles that do not fit this screen's columns are left out and named. Limits: 20 pages, 200 tiles, 1 MB.
  - Built in S10 task 23 (Proposed engineering choices): personal templates and layouts sent to another member. While arranging, "Layout files and sharing" keeps all pages as a named template (up to 20, yours alone), and a template or file is previewed and added the same way. A person can send their layout to another current member of the group with a name; the server checks the package against the tile catalog and strips private targets, a note's words, launcher apps and data sources before storing it. The recipient sees it under "Layouts sent to you" with its sender, previews it, then adds it after their own pages or says no thanks; the sender can take back one still waiting. An offer changes nothing for the recipient until they add it, and adding goes through the ordinary layout save, so a locked Home stays locked. A person can have 10 offers waiting, 2 from the same sender. Routes: `GET/POST /v1/groups/{groupId}/home/templates`, `GET/DELETE .../templates/{templateId}`, `GET/POST .../home/offers`, `GET .../offers/{offerId}`, `POST .../offers/{offerId}/answer` (accept, decline or withdraw). No notification is sent yet; sending to a group is not built. Sending to people and personal templates are in S10 task 23; sending to a group is not built.
- [ ] Tile badges that mark only what needs action, distinct from unread counts, shown with symbols and text, not colour alone. (IDEA-024)
- [ ] Easy Viewing starter layouts: Photos & Family, Communication Only, Daily Essentials, Care & Support, each editable ([Easy Viewing](#easy-viewing)). (IDEA-323)
- [ ] Add a feature…

#### Functions

- [ ] Add from a drawer organized by module. Open the module layer sideways to reveal a subtly contrasting horizontal tile layer beneath; tap again to close. Avoid a stack of open submenus.
- [ ] Edit a tile's target in place, resize, move, undo or explicitly Compact. Never auto-pack on load.
- [ ] Start with a small eligible layout only if there is no saved one. A saved zero-tile layout stays empty with permitted editing controls.
- [ ] Preview the selected template against current grants. Require a destination before writing from a combined view.
- [ ] Preview Today, then add it as a new page or apply it to an empty Home; its tiles rearrange like any other. (IDEA-001)
- [ ] Switch directly to a named page; switch between page and Free scrolling without moving any tile. (IDEA-021)
- [ ] In Automatic mode, select the configured page on launch or on return Home only; never rearrange tiles or interrupt an open activity. Disabled keeps the preferred or last page; Suggest offers the page without switching. (IDEA-022)
- [ ] Import a shared page as an additional page; private tile targets arrive as placeholders to configure. (IDEA-023)
- [ ] Badges follow the person's notification and mute settings; a muted group or an ordinary non-empty list raises no action badge. (IDEA-024)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Store instance ID apart from tile type and target ID. Resolve data under current permissions at render and tap. If access goes away, redact immediately without destroying a layout unnecessarily. Do not copy rendered content into layout presets. Time-of-day selection only chooses among the person's existing pages. A shared or imported layout carries structure only: no records, grants or managed locks change, and private targets become placeholders. An action badge means overdue or waiting on this person; an unread count is shown differently, and neither relies on hue ([03J](#d-03j)).

#### Build contract

| | |
|---|---|
| Key | `core.home` |
| Records and storage | Layout per membership × device class (version, tiles with instance ID, size, position, bound source), presets including empty; named pages; page-selection rules (time, weekday, Day Profile, Timeline block, routine, device, location); shared layout packages with placeholders |
| Actions | edit own layout, apply saved layout, compact with undo, set page/scroll, lock (manager); add or switch page, set page-selection mode, share or import a layout, export a layout file |
| Clients | W A L D |
| Tiles | Every tile in `contracts/tiles.yaml` |
| Jobs and notifications | — |
| When switched off | Not switchable; a disabled module's tiles show unavailable and keep their place |
| Slice | [S10](#slices) |
| Checks | QA-HOME, UI-02, UI-03 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-HOME` · not run

- [ ] Put two different checklist tiles on separate pages, remove one, sign in elsewhere and restore. Confirm the other target and deliberate gaps survive; then save a blank layout and repeat.
- [ ] Show two groups on one calendar tile; revoke one grant during refresh. No late response restores its entries.
- [ ] Preview Today, add it as a second page and rearrange an unlocked tile. After reopening, the original page and the edited Today page remain intact. An intentionally blank Home stays empty unless its owner chooses a layout. (IDEA-001)
- [ ] Preview multiple sizes in Easy Viewing and cancel without changing the layout. (IDEA-020)
- [ ] Switch directly to a named page, switch scrolling modes and confirm both layouts retain their positions. (IDEA-021)
- [ ] Switch to a school morning profile while editing a list. The list stays open. Returning Home selects the configured page in automatic mode without moving tiles. (IDEA-022)
- [ ] Import a shared page as an additional page. Private calendar and balance tiles become configurable placeholders. Confirm no records, grants or managed locks change. (IDEA-023)
- [ ] An overdue item and unread chat are distinguishable without color. A muted group and an ordinary populated shopping list do not generate action badges. (IDEA-024)
- [ ] An adult chooses Photos & Family, personalizes it, then returns to Standard. Verify their permissions, helpers and saved customizations remain unchanged. (IDEA-323)

<a id="area-sim"></a>
#### Home simulator and Account Experience Simulator

`AREA-SIM` · M2 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Home dashboard](#area-home)

Allow an authorized admin to design a managed Home without reading the user's private records.

**Current evidence · `b14168c`:** S: none found for admin-operated preview of another account's Home. Web and Android each save the signed-in person's own presets. **Status:** not found as a simulator. **Gap:** 06E simulator, managed layouts and sample-data preview are not built.

**Related decisions:** [03G](#d-03g) · [04A](#d-04a) · [06AX](#d-06ax) · [06AZ](#d-06az)

<a id="d-06e"></a>
##### 06E · Managed Home layouts and simulator

Only people authorized to manage the target layout or device may apply administrative controls. Support locking the entire layout or individual pages. Independently lock each tile’s position, dimensions and configuration (content and behavior), and prevent removal. Allow restrictions on available tiles and Launcher app shortcuts, permission to create personal pages, and appearance locks for themes, colors and backgrounds. Visually distinguish locked elements from editable ones.

The simulator must accurately preview the target screen dimensions, orientation and grid. Provide the same drag-and-drop editing capabilities as the device. Allow switching between Standard, Easy Viewing, Launcher and shared display layouts. Support saving unpublished drafts, previewing changes before publishing, undo, redo, restoring previous layouts, copying between compatible devices and saving reusable templates. Publishing administrative changes must preserve unrelated user customizations. Apply 02M to concurrent edits.

Acceptance example: a guardian pins the morning routine and Wake Up Clock on a child’s tablet and prevents removal while allowing personal pages. Saving the draft does not change the tablet. If the child adds a personal page before publication, publishing the locks keeps that page intact. The child sees which tiles are locked and can still customize the unlocked area.

**Extended 13 December 2026 (IDEA-020, [§13](#ideas-review)).** The tile gallery previews each supported size before placement, using the simulator's placement rules, representative sample data where appropriate, the device's dimensions and Easy Viewing settings. Cancelling a preview leaves the layout unchanged.

<a id="account-simulator"></a>**Account Experience Simulator (added 13 December 2026, IDEA-321).** The Home simulator expands into an Account Experience Simulator for authorized administrators. It previews permitted navigation, visible modules, menus, controls, settings, inherited permissions, individual overrides, explanations of restrictions, Home, Easy Viewing, Launcher, Screen Time and conditional access at a chosen time and Day Profile. It compares current and proposed settings side by side, previews before applying and warns of conflicting or ineffective rules. Private records are replaced with synthetic content: this is not impersonation or a live account session. It never exposes actual private conversations, Health, notes or finances, never acts as another user and never bypasses privacy or supervision. Exceptional Server Admin access stays separate, authenticated and audited.

Acceptance example: preview a school morning with an unfinished routine, compare a proposed app rule with the current settings, and explain a restriction without exposing private content or applying a change.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Not built. The roadmap planned "a small working picture of the tablet" in the console, with tiles you drag, resize and set up. | **New in v1.0** | Built as the Home simulator ([06E](#d-06e)). |

##### Features

- [ ] Select membership, device type, mode, grid width, orientation, page and permitted catalog. Show the actual editable bounds and page indicator.
- [ ] Reuse placement rules from the client. Offer safe samples for private-capable tiles and an explicit before/after view.
- [ ] Lock indicators, draft publication, undo, restoration and an unidentified-viewer preview.
- [ ] Account Experience Simulator: preview another account’s navigation, modules, controls, restrictions, Launcher and Screen Time at a chosen time and Day Profile, with synthetic content in place of private records ([simulator](#account-simulator)). (IDEA-321)
- [ ] Compare current and proposed settings side by side, with warnings for conflicting or ineffective rules. (IDEA-321)
- [ ] Add a feature…

##### Functions

- [ ] Place a tile in the last column, resize it against an edge, switch pages and save a versioned layout.
- [ ] If the device has changed the layout since preview, show the conflict instead of overwriting the change. Allow restoring the prior revision.
- [ ] Preview screen, speech, Steward and action permissions with safe examples; publish only the selected configuration changes.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Access is an explicit management grant, not a default preset. Store bindings as opaque authorized references where possible. Revalidate the recipient's capabilities before applying. Never borrow the admin's broader module list. The Account Experience Simulator uses synthetic content for private records, never acts as the account and never applies a change without a separate confirmation (IDEA-321).

##### Build contract

| | |
|---|---|
| Key | `core.home.simulator` |
| Records and storage | Draft layout for a target membership × device; sample content set |
| Actions | open simulator for a managed member, preview with sample data, save to target, restore previous |
| Clients | W; A tablet |
| Tiles | — |
| Jobs and notifications | — |
| When switched off | Follows Home |
| Slice | [S10](#slices) |
| Checks | QA-SIM, ADM-02 (sample data only) |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-SIM` · not run

- [ ] Select five columns, fill the fifth, save and reopen on the intended screen. A dropdown that says five while only four columns can be used is a failure.
- [ ] Change an unrelated personal tile after a guardian opens the editor. Publishing the draft preserves the new tile or exposes a real conflict.
- [ ] Preview a school morning with an unfinished routine, compare a proposed app rule with the current settings, and explain a restriction without exposing private content or applying a change. (IDEA-321)

<a id="area-map"></a>
### Map

`AREA-MAP` · M4 · v1.0 · approved behavior below · [Back to index](#modules)

Answer where participating people last shared from, how recent the information is and which updates they chose to share.

**Current evidence · `b14168c`:** S: `thereabouts`, `store.go` (locations), `places.go`, `trails.go` (opt-in hours), `trips.go`, `driving.go`, `geocode.go`; W: map page (Leaflet); A: `MapScreen.kt`, `OsmMap.kt`, `MapStyles.kt`, `LocationService.kt`, `WifiLocator.kt`, `PersonSheet.kt`. **Status:** observed. **Gap:** sharing is per circle, not per group membership with 06F consent levels; history limits need checking against 06G.

**Related decisions:** [03D](#d-03d) · [04D](#d-04d) · [06H](#d-06h) · [06S](#d-06s)

<a id="d-06f"></a>
#### 06F · Location sharing permissions

Individuals control their own sharing by default. Joining a group never enables sharing automatically. Allow explicitly authorized guardians to manage sharing for designated managed accounts through a configurable setting. Disclose guardian control to the affected user. Never track covertly.

Configure sharing independently per group: on/off, audience (Everyone, selected members or specific groups), precision (exact, approximate or city only), duration (indefinite, temporary or scheduled), history on/off and a temporary pause of configurable duration. Support temporary live sharing without enabling permanent tracking.

Show a visible indicator while sharing is active and let the person see exactly who can view their location. Show last update time and accuracy, distinguishing live, outdated, paused and unavailable locations. History retention is a separate decision.

Acceptance example: a person shares exact location with immediate family, approximate location with extended family and nothing with a neighborhood group. A temporary share expires without enabling permanent tracking or changing another group’s settings. A managed user can see when a guardian controls sharing.

<a id="journeys"></a>**Journeys and ETA sharing (added 13 December 2026: IDEA-040, IDEA-042, [Q05](#ideas-review) option C; IDEA-041).** Comprehensive journey integration is required for v1.0. One-tap departure (“I'm leaving now”) with selected recipients and destination, a manual or automatically calculated ETA, ongoing ETA updates, optional arrival alerts and significant-delay notifications. Trip shares expire on arrival, cancellation or timeout. Departure notice, ETA and temporary live location are independent permissions: ETA alone grants no position access and never turns on permanent tracking or location history. Include saved journeys, sharing with selected relevant calendar attendees, pickup proximity alerts, authorized incoming journeys on Home tiles and Family Display, Pebble saved-journey start and incoming ETA checks, optional Steward commands and opt-in departure automation on leaving a designated Place. Preserve existing audience and display permissions. For pickups, ETAs use road-based estimates where data is available, with optional self-hosted routing such as OSRM or GraphHopper, live recalculation, configurable proximity notices, a manual fallback and explicit stale or unavailable states. No routing server is mandatory, and an ETA recipient never receives the exact position.

Acceptance examples: start a saved trip from Pebble and share departure and ETA with a selected recipient, but not position. A significant delay updates the recipient without exposing coordinates. An unapproved display shows nothing. Arrival, cancellation or timeout stops updates without changing standing permissions or enabling history (IDEA-040, IDEA-042). During a pickup, update the recipient’s ETA without sending coordinates. If routing fails, label the estimate stale or unavailable and allow a manual estimate (IDEA-041).

**Battery-aware sharing (added 13 December 2026, IDEA-043).** Configure low and critical battery thresholds, personal conservation profiles, a minimum update frequency, charging behavior where available, active journey updates and explicit handling for safety sessions and emergencies. Indicate location freshness. Battery-saving explanations, optional low-battery alerts, battery percentage and charging status each need authorization; battery percentage is an independent permission.

Acceptance example: in low-power mode, show a timestamp to a location recipient without exposing unshared battery status. Check configured safety-session behavior independently from ordinary update throttling.

<a id="privacy-zones"></a>**Location Privacy Zones (added 13 December 2026: IDEA-049, revised from doesn't-fit, option C).** Named-place disclosure requires independent explicit authorization; approximate sharing never implies it. Rules per person and group choose exact, approximate, city-only, named place, custom status or hidden. Support independent private boundaries without a shared Place, schedules, temporary overrides, optional delayed arrival and departure disclosure, and separate current and historical controls. Overlaps default to the most restrictive applicable rule unless explicitly configured otherwise. Ordinary preferences resume on exit. Show active rules to the person sharing, offer recipient previews and integrate with the [Account Experience Simulator](#area-sim) using safe examples. Evaluate rules before distribution. Never disclose a hidden zone’s name or existence, or reconstruct unauthorized locations through history, routes, Timeline, notices, search or Steward. Disclosed guardian management and emergency sharing policies are preserved.

Acceptance example: simulate a private boundary overlapping a named workplace. An authorized label-only recipient sees At Work without coordinates outside the private boundary, no zone identity or location inside it, and the permitted status again after exit. An approximate-only recipient never receives the workplace label. History and derived views cannot reveal the hidden segment.

**Privacy check-up (added 13 December 2026, IDEA-320).** An optional yearly check-up prompts each person to review who sees their location, profile, posts and other shared data, using the [Account Experience Simulator](#account-simulator).

[Decision finder](#decisions)

<a id="d-06g"></a>
#### 06G · Location history and travel records

When history is enabled, encrypt it and apply configurable rolling retention. Default to 30 days for detailed GPS coordinates, 90 days for recorded trips and routes, 90 days for arrival and departure history, and one year for daily travel summaries. Keep manually saved trips until deleted. Offer indefinite retention as an explicit option, not the default for rolling history.

Current location access does not confer history access. Require a separate grant for historical movements and enforce the authorized precision throughout, including playback and exports.

Provide a dedicated **Location History** interface in Map with interactive route playback, calendar date selection, arrival and departure timestamps, time spent at each location, distance traveled and estimated travel duration. Filter by person, date, place or trip. Let authorized users save and name trips, export permitted history in GPX, KML and CSV, and delete individual trips or selected date ranges.

Acceptance example: someone with live-only access cannot replay or export yesterday’s route. A city-only history grant must not reveal exact stops in the interface or export files. Under default retention, an ordinary recorded trip expires after 90 days while a manually saved trip remains until deleted.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Phones share their position with Android's own location service, so it works without Google; the Google edition can use Google's fused provider. During an SOS the phone shares every 15 seconds. | **Keep** |  |
| Sharing is set per circle, with a pause. | **Change** | Per group: audience, precision, duration, history and pause ([06F](#d-06f)). |
| "How long ago" is worded the same everywhere and says "last seen" once a phone has been quiet, so an old spot isn't read as where someone is now. | **Keep** |  |
| Trails: an opt-in line of the last few hours; turning it off deletes it. Only people who can see the location see the trail. | **Change** | Location history with separate grants and retention defaults ([06G](#d-06g)). |
| Trips: a trail split at places someone stayed ("Home → School, 12 min, 4.2 km"), worked out when asked. | **Keep** | Retention per [06G](#d-06g). |
| Driving: a GPS speed above about 25 km/h, confirmed by a second fix 20 seconds later, kept through stops of up to 3 minutes. Android Auto makes it quicker to believe, never decides alone. Others can ask to be told when someone sets off. | **Keep** |  |
| Tapping someone opens directions, alert choices about them and their trips. | **Keep** |  |
| Map styles are free OpenStreetMap tiles needing no key, picked per phone, with a server default. Distances in miles or km by region. | **Keep** |  |
| A person's pin shows their photo, emoji or initial. | **Keep** |  |
| Address search through Nominatim (or a self-hosted one, or off), one request a second, cached. | **Keep** |  |

#### Features

- [ ] Show everyone, person detail, last update, accuracy, sharing status, named places, nearby search, trips and optional history.
- [ ] Differentiate stale, paused, permission denied and no fix. Avoid implying a person is currently at an old location.
- [ ] Per-group precision and duration, disclosed guardian controls and separately authorized history.
- [ ] Journeys: “I'm leaving now”, saved journeys, ETA sharing with chosen recipients or event attendees, pickup proximity alerts, arrival and delay notices, incoming journeys on authorized Home tiles and displays ([journeys](#journeys)). (IDEA-040, IDEA-042)
- [ ] Road-based arrival prediction where data is available, optional self-hosted routing, manual fallback and stale or unavailable labels. (IDEA-041)
- [ ] Battery-aware sharing with conservation profiles and freshness indicators; battery level shared only by separate permission. (IDEA-043)
- [ ] Location Privacy Zones: per person and group exact, approximate, city-only, named place, custom status or hidden, with private boundaries and separate current and history controls ([privacy zones](#privacy-zones)). (IDEA-049)
- [ ] Drive mode on the phone uses the drive state Map already detects ([XC-DRIVE](#xc-drive)). (IDEA-300)
- [ ] Optional yearly privacy check-up: review who sees your location, profile, posts and other shared data ([06F](#d-06f)). (IDEA-320)
- [ ] Add a feature…

#### Functions

- [ ] Initially fit all authorized markers with padding. Refit on explicit Show everyone, not on every refresh after a manual pan.
- [ ] Share a location with selected groups, review recipients, pause or stop. End related subscriptions and expire old snapshots.
- [ ] Handle no positions, a single marker, distant members and a failed map provider without hiding useful text status.
- [ ] Show who can see a position now, at which precision, and whether each viewer can see saved routes.
- [ ] Start a journey in one tap; choose recipients, destination and whether to add temporary live location, each separately. (IDEA-040, IDEA-042)
- [ ] Opt in to start a journey automatically on leaving a designated Place. (IDEA-040)
- [ ] Preview what each recipient sees under the active privacy-zone rules before saving them. (IDEA-049)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules.** A profile does not grant location. Check the effective sharing policy, disclosed management, OS permission and viewer grants separately. Enforce precision and history limits on alerts, maps, exports and derived place names. Departure notice, ETA and temporary live location are three separate grants; a journey ends on arrival, cancellation or timeout and never enables history. Privacy-zone rules are evaluated on the server before any position, label, notice, search result or Steward answer is produced; overlapping rules take the most restrictive unless configured otherwise. Battery percentage is its own permission.

#### Build contract

| | |
|---|---|
| Key | `thereabouts` |
| Records and storage | Live position (ephemeral, encrypted at rest), sharing settings per membership, location history (sensitive, opt-in), trips; journey (recipients, destination, ETA, expiry; separate grants for departure, ETA and live position); saved journey; privacy-zone rules and private boundaries (sensitive); battery-sharing settings |
| Actions | share position (audience, precision, duration), view map, view history (consented), pause sharing; start, update, cancel or arrive a journey; save a journey; set privacy-zone rules; set battery sharing |
| Clients | W A L; P (who's where) |
| Tiles | `map`, `whoshome`; `journeys` (incoming, authorized) |
| Jobs and notifications | History retention purge (06G); stale-position greying; Journey ETA recalculation, delay and arrival notices, journey expiry; low-battery notice (opt-in) |
| When switched off | Stops collection; keeps settings; history purged per retention |
| Slice | [S19](#slices) |
| Checks | QA-MAP |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-MAP` · not run

- [ ] Share in Cedar only. In Lake, direct view, Who’s home, map bounds, weather monitoring and Steward reveal neither a point nor an inferred place.
- [ ] Give Lake city-only access and Cedar precise access. Route replay, bounding boxes and exports cannot reveal precise locations to Lake.
- [ ] Start a saved trip from Pebble and share departure and ETA with a selected recipient, but not position. A significant delay updates the recipient without exposing coordinates. An unapproved display shows nothing. Arrival, cancellation or timeout stops updates without changing standing permissions or enabling history. (IDEA-040, IDEA-042)
- [ ] During a pickup, update the recipient’s ETA without sending coordinates. If routing fails, label the estimate stale or unavailable and allow a manual estimate. (IDEA-041)
- [ ] In low-power mode, show a timestamp to a location recipient without exposing unshared battery status. Check configured safety-session behavior independently from ordinary update throttling. (IDEA-043)
- [ ] Simulate a private boundary overlapping a named workplace. An authorized label-only recipient sees At Work without coordinates outside the boundary, nothing inside it, and the permitted status again after exit. An approximate-only recipient never receives the label. History and derived views cannot reveal the hidden segment. (IDEA-049)

<a id="area-fences"></a>
#### Places, fences and reminders

`AREA-FENCES` · M4 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Map](#area-map)

Connect a meaningful place to an action without turning every brief GPS fluctuation into a family announcement.

**Current evidence · `b14168c`:** S: `places.go`, `schedule.go` (announce windows), `nearby.go` (Suggest Fences), `fence_tasks.go`, `list_start.go`, `/api/reminders`, `/api/places`; A: `Fences.kt`, `FenceEditor.kt`, `Nearby.kt`. **Status:** observed.

**Related decisions:** [06F](#d-06f) · [06G](#d-06g) · [06BA](#d-06ba)

<a id="d-06h"></a>
##### 06H · Places, geofences and location-based reminders

Support personal and shared saved places with custom names, icons, colors, adjustable circular boundaries and custom polygons. Require separate permission to create alerts involving another person. Show each person which location automations involve them. Respect 06F sharing boundaries.

- **Triggers:** arrival, departure, approaching a place, staying for a specified duration, failing to arrive by a deadline, leaving an expected area, entering or exiting a custom boundary, and specified combinations of people present or absent.
- **Conditions:** time of day, day of week, specific people or groups, minimum time present or absent, one-time or recurring operation, cooldowns and active date ranges.
- **Actions:** integrate with other modules to display relevant content (e.g. a grocery list on arrival or evening tasks after work), issue personal reminders (e.g. lunch on weekday departure or a prescription near the pharmacy), and notify authorized recipients (e.g. guardians on school arrival or a household reminder when everyone leaves).

Keep immediate fence-crossing reminders separate from configurable delayed arrival and departure announcements. Suppress duplicate triggers from GPS drift. Include a simulator for testing without travel and let Steward create automations from natural language within existing permissions and approval rules.

Acceptance example: Steward sets a one-time reminder to buy screws on the next approach to the hardware store before 8 PM. A simulated approach after 8 PM does not consume the reminder. The next qualifying approach triggers it once despite GPS drift. A separate delayed arrival announcement does not delay the reminder.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Places belong to one circle and are circles on the map. | **Change** | Personal and shared places per group, with polygons ([06H](#d-06h)). |
| You arrive inside the radius but only leave once you're a margin further out, so standing at the edge doesn't flicker. | **Keep** |  |
| "Arrived at School" and "left Work" alerts, optionally only at set times (School, weekdays 07:00–17:00, in the setter's time zone). | **Keep** | More triggers and conditions ([06H](#d-06h)); alerts about another person need their own permission. |
| Place reminders: "when I get home, take the trash out" (on arriving 📍 or leaving 🚪). | **Keep** |  |
| A chore or to-do tied to a place reminds on arrival while it's still to do, at most once every half hour. | **Keep** |  |
| A place can "ask after you leave" (a shop or fuel station: "what did you buy?"). | **Keep** | Feeds Pantry and Fuel ([06AD](#d-06ad), [06AI](#d-06ai)). |
| Suggest places: pharmacies, parks or fuel stations near Home from OpenStreetMap's Overpass; only the search centre is sent; nothing is added until someone picks it. | **Keep** |  |

##### Features

- [ ] Named boundaries, arrival or departure, individual reminders, linked task conditions and separately configurable presence announcements.
- [ ] Manual creation when place discovery is unavailable; show suggestions on the map before saving.
- [ ] Named and polygonal places, authorized triggers, simulation and cooldowns.
- [ ] Add a feature…

##### Functions

- [ ] Choose a person who may be monitored, a place, direction and intended action. Explain which people get told.
- [ ] Trigger a due place reminder on the qualifying crossing; apply any dwell delay only to the separate presence announcement. Deduplicate jitter and repeated reports.
- [ ] Distinguish a provider returning an unusable page from a valid empty search. Keep the search area and allow retry.
- [ ] Preview affected people and destinations; distinguish a private reminder from broadcasting another person’s arrival.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Use separate IDs for a place, a personal reminder and a task link. Display what will break before archiving a place. Do not infer that permission to assign work authorizes tracking someone.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-044 Place hours: time-of-day and weekday conditions ([06H](#d-06h)) already support school-hour alerts; test a crossing outside the window.

##### Build contract

| | |
|---|---|
| Key | `thereabouts.places` |
| Records and storage | Place (shape, schedule), fence reminder, arrival/departure events (ephemeral) |
| Actions | create place, edit, attach reminder to task or checklist, set announce schedule |
| Clients | W A |
| Tiles | — |
| Jobs and notifications | Geofence evaluation on device; reminder delivery |
| When switched off | Reminders paused; places kept |
| Slice | [S19](#slices) |
| Checks | QA-FENCES |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-FENCES` · not run

- [ ] Cross and leave before the presence delay. The enabled immediate reminder fires once, the delayed announcement does not, and an unrelated recurring task stays intact.
- [ ] Remove location permission before a delayed event. No stale position or announcement reaches a former viewer.

<a id="area-safety"></a>
### Safety, check-ins and SOS

`AREA-SAFETY` · M4 · v1.0 · approved behavior below · [Back to index](#modules)

Make a deliberate request for help or a routine check-in easy to send and easy to understand.

**Current evidence · `b14168c`:** S: `safety.go` (ride, check-in windows), `sos.go`, `requests.go` (nudges, “I've seen it”), `/api/sos`, `/api/checkin`, `/api/checkplans`; A: `SosAlert.kt`, `CheckWindows.kt`, `SeenReceiver.kt`, `Nudges.kt`, `Widgets.kt`; Pebble. **Status:** observed on Android; the web console calls none of the SOS or check-plan routes.

**Related decisions:** [04D](#d-04d) · [06F](#d-06f) · [06AP](#d-06ap) · [06AT](#d-06at)

<a id="d-06i"></a>
#### 06I · Safety, check-ins and SOS

**SOS:** provide a prominent, accessible button, optional Home tile and Launcher shortcut. Support configurable activation to prevent accidental alerts and a short cancellation countdown before sending. Let users designate emergency contacts, including explicitly authorized cross-group contacts. Support temporary live location sharing with authorized emergency contacts, battery level and last-known location when available. Allow explicitly configured quiet-hours exceptions for emergency alerts.

**Delivery and response:** show confirmed delivery and explicit acknowledgment separately for each recipient. Warn clearly when connectivity prevents delivery. Never claim delivery without confirmation. Provide a clearly labeled test mode that sends no real emergency alerts. Offer a dedicated action to call emergency services directly, but never contact them automatically. FamLogic supplements emergency services; it does not guarantee delivery or replace them.

**Check-ins:** include “I’m safe” and “I’ve arrived” quick actions, scheduled recurring check-ins, temporary safety timers, expected arrival notifications, configurable grace periods and escalation to additional designated contacts if nobody responds.

**Emergency information:** offer an optional emergency contact card with user-selected medical conditions, allergies and medications. Support independent access permissions and configurable lock-screen availability where supported.

Acceptance example: in test mode, simulate a missed check-in and an expired grace period. Show the simulated escalation without sending real emergency alerts. A simulated delivery without a reply must not count as acknowledgment. If connectivity prevents sending a real alert, warn the sender and keep the manual call option available without initiating a call.

**Safe Journey (added 13 December 2026, IDEA-048).** An explicitly started Safe Journey with chosen trusted recipients, a destination or a duration-only session, temporary live sharing, ETA, watcher acknowledgment, configurable check-ins, extensions, manual safe arrival, optional arrival detection, missed-arrival warnings and escalation, accessible SOS, supported Pebble and Index 01 actions, and automatic expiry. A request to watch is distinct from a watcher's acknowledgment; unacknowledged, stale and offline states are shown clearly. Never contact emergency services automatically.

Acceptance example: start a duration-only session. Do not imply anyone is watching before acknowledgment. Simulate lost connectivity, expiry and missed check-in escalation with no real emergency contact. Verify temporary sharing ends.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| SOS alerts everyone, turns sharing back on, and pressing it again re-sends. The phone retries until the server has it. | **Change** | A cancel countdown, chosen recipients, emergency contacts and per-recipient delivery and acknowledgement ([06I](#d-06i)). |
| An SOS fills the screen, even over the lock screen, and rings until answered: call, directions, "On my way", or "I've seen it". The person sees who has seen it. | **Keep** |  |
| "I'm OK" check-ins with a note and the position. | **Keep** |  |
| Check-in windows: a parent picks a child, a place, days and a window; the child is nudged at the start; parents are told if by the end they haven't arrived or checked in. | **Keep** |  |
| Rides: answering "Pick me up" (or an SOS) with "On my way" shows the asker how far away you are, for up to 90 minutes or until within 150 m. | **Keep** |  |
| One-tap requests and nudges: pick me up, call me, where are you?, a heart, a thumbs up, "here I am". Grown-up nudges go only between adults, checked on the server. | **Keep** | Messaging permissions per [06J](#d-06j). |
| Alerts wait on the server for two days and are picked up when phones next connect (or at once over the open connection). | **Change** | An outbox with confirmed delivery ([§12.7](#delivery)). |

#### Features

- [ ] Separate SOS from ordinary check-ins, expected arrival windows, Pickup, Call me and lightweight nudges.
- [ ] Large deliberate activation, clear cancellation, recipients, send state and individual acknowledgments.
- [ ] Distinct alert delivery and acknowledgment states, safety timers and a no-alert rehearsal mode.
- [ ] Check-in schedules can follow Day Profiles; protected safety checks stay on through profile changes and Away mode ([XC-DAYPROFILES](#xc-dayprofiles)). (IDEA-006, IDEA-007)
- [ ] Safe Journey: a watched walk or trip with chosen recipients, check-ins, extensions, safe-arrival confirmation, escalation and automatic expiry; builds on [journeys](#journeys). (IDEA-048)
- [ ] Urgent exceptions to drive mode let safety alerts through as the person configures ([XC-DRIVE](#xc-drive)). (IDEA-300)
- [ ] Add a feature…

#### Functions

- [ ] Show who will be contacted before setup is considered complete. Provide a reachable alternative to a hold gesture.
- [ ] Label pending, sent, seen and resolved separately. Do not claim help is coming because someone opened a notification.
- [ ] Keep failed sends visible with a retry and an explanation that family messaging does not contact emergency services.
- [ ] Show exactly which contacts and temporary fields a check-in or SOS will use, then track each outcome independently.
- [ ] Show “Waiting for someone to watch” until a recipient acknowledges; then show who is watching. Ending the session stops the temporary sharing. (IDEA-048)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Use independent initiate, receive, acknowledge and manage grants. Do not silently attach coordinates or notify every group. Resolve quiet-hours exceptions explicitly. Use test endpoints only in rehearsals.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-046 SOS practice mode: the no-alert rehearsal is required ([06I](#d-06i)); test that practice never sends, queues or escalates an actual SOS. IDEA-047 Emergency card: configurable lock-screen cards are already planned where supported; test selected fields only, with no new guardian override.

#### Build contract

| | |
|---|---|
| Key | `safety` |
| Records and storage | Check-in, check-in plan, SOS episode, ride request, nudge (sensitive for location parts); Safe Journey session (recipients, acknowledgments, check-ins, expiry) |
| Actions | check in, start SOS, acknowledge SOS, plan check-in window, request ride, send nudge; start, extend or end a Safe Journey; acknowledge watching |
| Clients | A L P; W view and acknowledge |
| Tiles | `checkin`, `sos`, `nudges`, `ride` |
| Jobs and notifications | Missed check-in alert; SOS escalation (bypasses quiet hours) |
| When switched off | SOS stays available whenever Map is on (proposed; flagged in review) |
| Slice | [S20](#slices) |
| Checks | QA-SAFETY |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-SAFETY` · not run

- [ ] Simulate a network outage on a child tablet. No false sent indicator. A retry and a second acknowledgment from one recipient create one incident and one receipt for that person.
- [ ] In rehearsal, disconnect the phone after a watch request. Neither pending delivery nor stale location is presented as confirmed.
- [ ] Start a duration-only Safe Journey. Do not imply anyone is watching before acknowledgment. Simulate lost connectivity, expiry and missed check-in escalation with no real emergency contact. Verify temporary sharing ends. (IDEA-048)
- [ ] v1.0 manual SOS and safety sessions work on their own, and nothing in the app implies automatic crash or fall detection is active (IDEA-045 is after v1.0).

<a id="area-chat"></a>
### Chat

`AREA-CHAT` · M4 · v1.0 · approved behavior below · [Back to index](#modules)

Keep conversations useful for people who type, dictate, use picture cues or only read aloud.

**Current evidence · `b14168c`:** S: `chat.go` (SQLite `chat.db`), `chat_http.go`, `chat_burst.go`, `/api/chat*` (17 routes incl. moderate, react, delete); W: chat page, `chatsync.js`; A: `ChatScreen.kt`, `ChatMerge.kt`, `ChatExtras.kt`, `ChatNotifications.kt`, `Voice.kt`. **Status:** observed. **Gap:** `chat_http.go` lets parents see their children's chats at any time; 02B–02D require prospective, disclosed Chat Supervision.

**Related decisions:** [02A](#d-02a) · [03D](#d-03d) · [03J](#d-03j) · [06BA](#d-06ba)

<a id="d-02b"></a>
#### 02B · Private messaging and Chat Supervision

Private conversations are readable by their participants and by explicitly elevated Server Admins under 02A. The sole additional group-level exception is Chat Supervision: an authorized guardian acting as Group Admin may read conversations involving a designated managed account with supervision enabled in that group. Group Admin status alone grants no general access to private messages. This is a read permission, not a grant to impersonate a participant or access other private records.

Chat Supervision is an adjustable account variable per membership. Enable it by default for Younger Child, allow configuration for Older Child and leave it off by default for everyone else. Clearly identify supervised conversations to every participant. No covert monitoring.

Acceptance example: the designated guardian can read a supervised conversation in that group, but cannot use the grant to inspect an unrelated private thread. All participants see that the conversation is supervised. See 02C for the time boundary.

[Decision finder](#decisions)

<a id="d-02c"></a>
#### 02C · Chat Supervision is prospective only

Guardians may read only messages sent during a period of active supervision. Enabling supervision never exposes messages sent beforehand, including messages from an unsupervised interval before reactivation. Every activation and deactivation inserts a permanent notice visible to all participants in each affected conversation. Elevated Server Admin access under 02A is unchanged.

Acceptance example: a guardian enabling supervision after six months cannot read the preceding six months of unsupervised messages. The activation notice marks the boundary, and the guardian can read subsequent messages while authorized. See 02D for access after deactivation.

[Decision finder](#decisions)

<a id="d-02d"></a>
#### 02D · Guardian access after supervision ends

Disabling supervision stops access to subsequent messages. A guardian who was authorized during supervision may continue reading messages sent during that supervised period only while they retain the appropriate guardian and Group Admin authority for that account and group. Removing that authority ends access through supervision, including to previously supervised messages. This rule does not change message retention, participant access or elevated Server Admin access.

Acceptance example: messages sent before, during and after supervision are A, B and C. After supervision ends, the still-authorized guardian can read only B. Once their guardian authority is revoked, they can no longer read B through supervision.

<a id="account-handover"></a>**Managed Account Handover (added 13 December 2026: IDEA-322, [Q12](#ideas-review); supersedes the earlier recommendation to leave it for later).** A guided handover for coming of age, changing caregiving arrangements and adults moving to independent account management. It starts manually or from a configurable age or date that prompts a review only; rights never change by age alone. The guardian and account holder are told in advance; restrictions and proposed changes are explained; independent credentials and recovery are set up; and existing access, supervised conversations, location and history grants, Health and financial sharing, devices, integrations and guardian settings are reviewed. When the handover completes, guardian management and Chat Supervision end, guardian-specific access is revoked (including to historical supervised messages, as above), managed Launcher restrictions are removed or revised, and personal privacy and sharing controls pass to the account holder. Selected voluntary sharing can continue. Identity, records, history and family membership are preserved, and the person can later join or create another group under the ordinary rules. Exceptional Server Admin safeguards are unchanged.

Acceptance example: a scheduled birthday triggers a review, not a permission change. After independent recovery is set up and the handover completes, the former guardian cannot use supervision to read previously supervised messages. The account holder keeps their history, family calendar and chosen voluntary shares and controls their own privacy.

[Decision finder](#decisions)

<a id="d-06j"></a>
#### 06J · Messaging permissions

Distinguish group-wide channels, private direct messages and private multi-person conversations. Configure messaging per membership using editable role defaults and individual exceptions. Keep Chat Supervision independent (02B–02D).

- Configure sending and receiving direct messages separately: Everyone, Approved contacts or Nobody.
- Group conversation creation: Allowed, Restricted or Disabled. Inviting additional participants: Allowed, Approval required or Disabled.
- Control attachments by file type, enable or disable voice messages and configure who may initiate voice or video calls. Require explicit authorization for cross-group communication.

Support guardian-approved contact lists for managed children where enabled. Let children request contact approval and notify guardians of new requests. An adult joining the group does not by itself grant permission to message a managed child. Provide blocking and reporting for inappropriate communication.

Acceptance example: a new adult joins a group and cannot directly message a child restricted to approved contacts. The child can request approval and the guardian is notified. Approval permits communication within the applicable sending and receiving rules without changing Chat Supervision or granting cross-group access.

**Extended 13 December 2026 (IDEA-062, IDEA-065, [§13](#ideas-review)).** **Scheduled messages** are held on the server with specific times and presets, recipient-local time where available, optional recurrence, attachments, editing, cancellation, a scheduled list and optional pre-send reminders. At delivery the server rechecks sender rights, membership, supervision and communication restrictions, attachment authorization and the destination; after a material audience change the message is held for the sender's review rather than sent. **Pinned messages:** personal pins and permission-controlled conversation pins, multiple pins, optional expiry, a pinned browser, jump to message, optional shared-pin notification, and pinned polls, photos, documents and linked records. Pinning never extends retention, grants history, exposes deleted or unauthorized content, grants access to a linked record or gives ordinary Group Admins private-chat moderation rights. The Board remains the place for persistent household notices.

[Decision finder](#decisions)

<a id="d-06k"></a>
#### 06K · Chat history for new participants

For invitations to private multi-person conversations, default to no previous history. Offer the previous 24 hours, 7 days, 30 days, history from a selected date or the entire conversation. Sharing any previous history requires approval from every affected existing participant. Until all approve, the new participant cannot access earlier messages.

Post permanent system messages announcing joins and departures and identifying the historical access actually granted. Inviting a third person to a one-on-one chat creates a separate multi-person conversation; the original remains private. Group-wide channels follow 03D. Historical access never grants guardians retroactive supervision of previously unsupervised messages (02B–02D).

Acceptance example: an invitation requests the previous seven days of a private conversation. While one approval is outstanding, the new participant sees only messages sent since joining. After unanimous approval, they see the approved seven-day window but nothing earlier. A permanent notice records the grant.

[Decision finder](#decisions)

<a id="d-06l"></a>
#### 06L · Editing and deleting messages

Make editing and deletion permissions and time windows configurable. Default to allowing senders to edit their own messages within 30 minutes and delete them for everyone within 24 hours. Users may remove messages from their own view at any time and unsend pending messages any time before delivery. Only authorized moderators may remove someone else’s message for others. Ordinary Group Admin privileges do not confer private conversation moderation authority.

Distinguish **Delete for me**, **Delete for everyone** and **Clear conversation history**. Confirm bulk deletion. Mark edits with **Edited** and leave a visible placeholder after deletion for everyone. Authorized conversation participants can view previous versions within the applicable retention period (02N), subject to their message history access (06K).

Preserve reported messages for authorized moderation review. Neither editing nor deleting may circumvent Chat Supervision (02B–02D).

Acceptance example: under the defaults, a sender edits a message after 10 minutes. Authorized participants can see the Edited label and original version. If the message is reported and then deleted for everyone within the allowed window, the conversation shows a placeholder and the reported content remains available for authorized review. Deleting only from one person’s view does not change anyone else’s copy.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A family chat with everyone, named group chats and one-to-one chats; messages in a SQLite database, photos and voice clips in a media folder. | **Change** | Group channels, direct messages and private multi-person conversations with per-membership rules ([06J](#d-06j)). |
| Parents can read, but not post in, any conversation one of their children is in, including everything sent before. | **Change** | Chat Supervision only, prospective only, announced to everyone in the chat ([02B](#d-02b)–[02D](#d-02d)). |
| A child's new group waits for a parent's OK; parents can pause, block or delete any chat with a child, and delete messages. | **Change** | Approval rules per [06J](#d-06j); moderation per [06L](#d-06l). |
| Bursts: when one chat sends someone many messages quickly, the first few alert, then it goes quiet; one summary follows unless they've read them. SOS and other alerts are never held. | **Keep** |  |
| One notification per conversation, stacked, with Reply; nothing for the chat that's open. | **Keep** |  |
| Nudges work as reactions to a message. | **Keep** |  |
| Hold to talk to send words, and hearing messages read aloud. | **Keep** | [06BB](#d-06bb). |
| Joining with earlier history, editing windows and "delete for everyone" aren't defined. | **New in v1.0** | [06K](#d-06k), [06L](#d-06l). |

#### Features

- [ ] Group-wide, selected-member and direct conversations; text, photos, reaction or nudge shortcuts, read receipts, per-thread notification and speech choices.
- [ ] A separate Steward entry can be hidden without disabling assistance elsewhere.
- [ ] Separate channel, direct and multi-person histories with visible supervision boundaries.
- [ ] Turn a message, or a selected part of it, into a shopping item, task, chore, event, reminder, checklist item, Board post, note or Steward request, with an editable preview. (IDEA-060)
- [ ] Polls in chat through [shared polls](#xc-polls). (IDEA-061)
- [ ] Scheduled messages with presets, recipient-local time, optional recurrence, a scheduled list and cancellation ([06J](#d-06j)). (IDEA-062)
- [ ] Voice message transcripts: on-demand local-first transcription, optional automatic transcription for permitted conversations, labelled as generated, with timestamp navigation, permitted search and separately marked corrections ([06BB](#d-06bb)). (IDEA-064)
- [ ] Personal and conversation pins with a pinned browser and optional expiry ([06J](#d-06j)). (IDEA-065)
- [ ] Add sent photos to a FamLogic album ([Picture frame and media](#area-media)). (IDEA-066)
- [ ] Chat Supervision ends at a completed Managed Account Handover, including access to past supervised messages ([handover](#account-handover)). (IDEA-322)
- [ ] Add a feature…

#### Functions

- [ ] Open at the newest messages; preserve a deliberate scroll upward and show a jump-to-latest affordance.
- [ ] Merge local sends, realtime echoes and retries by stable message ID. Group burst notifications without dropping messages.
- [ ] Offer speak, dictate, stop and review. Make any immediate-send mode obvious and controlled. Preserve a draft through rotation or network loss.
- [ ] Preview who must approve a private history grant, enforce its window and leave supervision notices visible.
- [ ] Long-press a message, choose destination module, group and audience, and optionally extract dates, quantities and assignments with the [Quick Add](#xc-quickadd) rules or Steward; only the selected text goes into the new item unless more is chosen. Optional confirmation reply. (IDEA-060)
- [ ] Hold a scheduled message for the sender's review if the conversation's audience changed materially before it was due. (IDEA-062)
- [ ] Convert a transcribed voice message into a task. If transcription fails, the audio still plays. (IDEA-064)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules.** Check thread membership and history windows for messages, attachments, thumbnails and receipts. Remove image location metadata before sharing. Supervision and exceptional Server Admin reads are neither participation nor impersonation. Uncertain legacy coverage belongs in protected migration review, not a retroactive grant. A converted item carries only the selected content, never the sender, attachments or surrounding conversation unless chosen, and its back-link opens only for people who may already read the message. Transcripts inherit the message's access, supervision, history, retention and deletion; deleting for everyone removes the transcript. Pins and scheduled messages are rechecked against current membership and history windows ([06K](#d-06k)).

#### Build contract

| | |
|---|---|
| Key | `chat` |
| Records and storage | Conversation, participant, message, attachment (encrypted), read state, reaction, supervision interval; scheduled message (server-held); pin (personal or conversation, optional expiry); transcript (generated, linked to its message); poll ([XC-POLLS](#xc-polls)) |
| Actions | start conversation, send, edit, delete (06L), react, add participant with history choice (06K), supervise (guardian, prospective); convert message to item, schedule or cancel a message, pin or unpin, transcribe, create poll |
| Clients | W A L; P quick replies; I with 06BC scope |
| Tiles | `chat`, `convo.<id>` |
| Jobs and notifications | Delivery outbox; retention per settings; Scheduled sends with recheck at delivery; pin expiry; transcription jobs |
| When switched off | Hides chat; keeps conversations |
| Slice | [S18](#slices) |
| Checks | QA-CHAT, CHAT-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-CHAT` · not run

- [ ] Send a photo and two messages offline, reconnect, then reopen on web. Each appears once, reading position survives a refresh, and a removed participant cannot fetch a thumbnail.
- [ ] Toggle supervision on and off. A guardian never sees an earlier unsupervised interval; a new participant cannot bypass unanimous consent.
- [ ] Convert part of a private message into a shared shopping item. Other list members see only the selected text and cannot open the original message through the back-link. (IDEA-060)
- [ ] Schedule a message, then add a participant to the conversation. The message is held for review rather than delivered to the new audience. A cancelled message never sends. (IDEA-062)
- [ ] Transcribe a voice message locally and convert it into a task. Deleting the message for everyone removes transcript search results; a late participant without history access sees neither. (IDEA-064)
- [ ] Pin a linked record in conversation. A newly added participant without history access cannot see an older pinned message, and a participant without record access cannot open it. (IDEA-065)

<a id="area-feed"></a>
### Family Feed

`AREA-FEED` · M4 · v1.0 · approved behavior below · [Back to index](#modules)

Show a readable history of eligible activity without using the feed as an alternate path to private data.

**Current evidence · `b14168c`:** S: `timeline.go` (60-day feed, `DATA_DIR/timeline`), `events.go` (short-lived alerts, `/api/events/wait`), `/api/feed`; A: `Feed.kt`, glance tile `feed`. **Status:** observed. **Gap:** fixed 60-day retention vs configurable 06N.

**Related decisions:** [03C](#d-03c) · [03D](#d-03d) · [06O](#d-06o)

<a id="d-06m"></a>
#### 06M · Family Feed

Offer three chronological views: **Combined** for member posts and automated updates, **Posts** for deliberately shared content, and **Activity** for updates generated by other modules. No engagement-based ranking or advertising. Keep the Feed for ongoing activity and conversation, distinct from the Bulletin Board for information that needs to stay visible.

- **Enabled by default:** family posts and photos, new announcements, upcoming calendar events, completed chores, earned achievements and meal plan updates.
- **Optional:** completed routines, new shopping list items, arrival and departure events, and maintenance completions.
- **Disabled by default:** financial transactions and health information.
- **Never included:** private messages.

Support configurable activity categories, visibility and personal feed preferences; comments and emoji reactions; photo and video attachments; pinned, scheduled and expiring posts; polls; search and filtering by person, date and activity type; and direct links to the originating module or record. Offer optional daily and weekly Steward summaries. Respect source permissions throughout, including summaries, and automatically remove inaccessible content when permissions change.

Acceptance example: a shared meal plan update appears in Activity and Combined, while a family photo post appears in Posts and Combined. Revoking access to the meal plan removes its update from that person’s feed and search results and excludes it from their next Steward summary. Private messages never appear.

[Decision finder](#decisions)

<a id="d-06n"></a>
#### 06N · Family Feed history and retention

Configure Feed retention by content type in group settings. Defaults:

- Keep user-created posts indefinitely. Keep attached photos and videos, comments and reactions until the associated post is deleted. Keep posts pinned until unpinned or deleted. Expiring posts remain until their specified expiration.
- Retain automated module activity for 90 days, with shorter windows of 30 days for routine and chore completions and 7 days for location-related activity. Retain Steward-generated summaries for 90 days.

Provide infinite scrolling with automatic pagination and a date picker for jumping to historical posts. Offer **Memories** to highlight content from prior years. Users can disable Memories or exclude specific posts, people or dates. Apply current access rules to all historical views.

Feed retention is independent of source-module retention. Expiring or removing a Feed entry must not delete the original record. Deleting a source record must not leave its private information accessible through the Feed or Memories.

Acceptance example: a maintenance update expires from the Feed after 90 days while the original service record remains. If the source record is deleted earlier, its private details disappear from the Feed. A family photo excluded from Memories remains available to authorized users in its original post.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| The feed keeps notable alerts ("Sam got to School", "Mia unloaded the dishwasher", "Dad finished a trip") for 60 days, one file a day. | **Change** | Retention by type ([06N](#d-06n)); Combined, Posts and Activity views ([06M](#d-06m)). |
| Who sees an item follows the same rules as the alert: an arrival only reaches people the person shares location with. | **Keep** |  |
| Trades, meeting outcomes and a child's routine ending (for grown-ups) appear in it. | **Keep** | Deduction reasons never do ([06Z](#d-06z)). |
| The Feed tile opens the feed beside Home. | **Keep** |  |
| Member posts, photos, comments and Memories. | **New in v1.0** | [06M](#d-06m), [06N](#d-06n). |

#### Features

- [ ] Date-grouped entries for permitted arrivals, completed chores, trips, announcements and other chosen activity.
- [ ] Separate short-lived delivery events from longer-lived history. A feed filter is not a privacy boundary.
- [ ] Chronological social and activity views with independent source visibility and retention.
- [ ] Kudos posts: anyone permitted to post can thank someone, optionally privately. Authorized adults may attach stars; stars proposed by a child or Steward wait for adult approval before crediting ([06Y](#d-06y)). No leaderboards or kudos counts by default. (IDEA-067)
- [ ] Add a feature…

#### Functions

- [ ] Open a source item with the same authorization as its home module. Let people select categories and dates.
- [ ] Redact obsolete entries and derived totals after access changes. Avoid a visible gap label that discloses the kind of hidden record.
  - Built in S21 task 18 (Proposed engineering choices): the Feed and the Board keep no copy of what a person was allowed to read. Posts, comments, comment and reaction counts, Activity, Memories and notices are worked out from the person's access each time they ask, so losing the Feed or Calendar area, being suspended or being removed leaves nothing behind: no entry, title, count or cursor, and no marker that something is missing. Tests (`redaction_test.go`) take access away after a person has seen things and check every surface. On the web, a Feed or Board screen that is refused on its next load clears what it was showing at once. Notifications already sent carry only a category and a record reference, so opening one after access is lost shows nothing.
- [ ] Open posts from their source, filter by category, and suppress expired or no-longer-authorized projections.
- [ ] A correction to kudos stars is a linked reversal in the rewards ledger, never an edit of history. (IDEA-067)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** The prototype's timeline.go describes the family feed, not the Timelines clock.

**Built in S21 task 1 (Proposed engineering choices):** a member post is a shared record in the `feed` family for the whole group, so reading, posting and removing follow the group's permissions with a new `feed` area (view, interact, create_shared, edit_own, delete_own, delete_shared, restore, manage_area). The role presets copy the Bulletin Board's: adults post and remove their own posts; teenagers and grandparents read and interact, and teenagers can edit and remove their own; older children read and interact; younger children read; friends have no access. (Teenagers and older children cannot post until Taylor decides; see the Decisions note.) A post holds up to 4,000 characters, can be pinned, and can carry an expiry that must be in the future; an expired post leaves the list but stays stored until retention removes it. The list is pinned first, then newest first, and pages back by time. The author can always remove their post, and removing someone else's needs delete_shared. Not built yet: photos, polls, scheduled posts, comments and reactions, the Activity view from the journal, retention settings, Memories, and posts for fewer people than the whole group. Keep a source reference, event time and scoped projection; do not permanently duplicate private descriptions in a shared event body.

**Added in S21 (Memories, Proposed engineering choices):** `GET /v1/groups/{groupId}/feed/memories?date=&zone=` returns up to 10 posts from earlier years that fall on the person's own today (counted in their time zone), newest year first, read under today's access rules (an expired or removed post is never shown). `GET` and `PUT .../feed/memories/settings` hold the person's own choices: Memories on or off (on by default), posts hidden, people hidden (by membership id) and days of the year hidden (month-day). Hiding changes only that person's own Memories and never touches a post. The web Feed shows an "On this day" card in the Combined and Posts views when no filter is on, with Hide this memory, Hide memories from <name>, Hide this day every year, Turn Memories off and Show what I hid again. Not built: a date picker to jump to old posts, photos and videos in Memories.

**Added in S21 task 2 (Proposed engineering choices):** the Family Feed has a `feed` tile (2x2 and 4x2, minimum 2x2) in the shared tile catalog and a screen on the web at `#/feed`, opened from that tile; the bottom bar stays at its four places. The screen groups posts under Pinned, Today, Yesterday and dated headings, takes new posts with an optional Pin, pages back with Older posts, and shows Remove on each post (the server decides who may). Android shows the tile as empty until its feed screens are built.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-068 “On this day”: Memories already cover prior-year posts ([06N](#d-06n)); confirm opt-in, exclusions and current permissions before resurfacing photos.

#### Build contract

| | |
|---|---|
| Key | `feed` |
| Records and storage | Feed entry (derived from journal events, with source reference), retention policy |
| Actions | view, hide own entry, configure retention (admin) |
| Clients | W A D |
| Tiles | `feed` |
| Jobs and notifications | Retention purge (06N) |
| When switched off | Stops new entries; history kept until retention |
| Slice | [S21](#slices) |
| Checks | QA-FEED |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

**Built in S21 task 17 (Proposed engineering choices):** kudos are rows of their own in a `kudos` table rather than Feed records, because their stars, approval and correction need a state of their own. Giving one needs the Feed's post right (so by default adults only, matching the Feed defaults), a note up to 500 characters, another person in the group and a change id (the same change gives once). A public kudos also becomes a Feed post reading "Thank you, <name>: <note>"; a private one makes no post and is read only by its giver and receiver. Stars (0 to 20) are credited through the rewards ledger's own manual adjustment when the giver may adjust stars; otherwise the kudos is `proposed` and an adult who may adjust stars gives (`credited`) or declines (`declined`) it from a waiting list, and later correction is a linked reversal (`reversed`). Nothing counts or ranks kudos. Web only; Steward-proposed stars wait for the Steward slice.

#### Acceptance · `QA-FEED` · not run

- [ ] After a source is made private, reopen an older feed page and query its badge. Neither text, name nor count survives for former viewers.
- [ ] An expired activity disappears from a weekly summary without deleting its source or revealing a private message.
- [ ] A child gives kudos with proposed stars; nothing is credited until an authorized adult approves. A later correction appears as a linked reversal. No ranking appears. (IDEA-067)

<a id="area-board"></a>
### Bulletin Board

`AREA-BOARD` · M4 · v1.0 · approved behavior below · [Back to index](#modules)

Post an announcement to the intended community, with no ambiguity about what the screen is showing.

**Current evidence · `b14168c`:** S: `board.go` (posts stay until removed by poster or an admin in Admin Mode; restore route), configured tile `board.<id>`; W: board calls; A: `Board.kt`. **Status:** observed. **Gap:** verify per-tile source and notification settings and child posting defaults (REQ-06).

**Related decisions:** [03H](#d-03h) · [03I](#d-03i) · [03K](#d-03k) · [06AX](#d-06ax)

<a id="d-06o"></a>
#### 06O · Interactive Bulletin Board

Keep persistent notices separate from the chronological Family Feed. Support multiple named boards per group, including personal, shared and group-wide boards. Default to the user’s application theme. Offer custom backgrounds, theme-compatible colors, grid and freeform layouts, drag-and-drop positioning and resizable posts.

**Content:** text and Markdown notes, photos and images, documents and attachments, links, announcements, polls and voting, countdown timers, calendar events, shared checklists, meal plans, emergency information, handwritten or drawn notes and voice notes.

**Publishing:** provide individual posting and moderation permissions, configurable priorities, scheduling, automatic expiration, optional publication notifications, archived announcements, post history, search and filtering. Optional **Required reading** lets an authorized publisher request explicit acknowledgments and see who has acknowledged. Simply displaying an announcement does not count as acknowledgment or proof of reading.

**Integration:** provide independent Home tiles for different boards (03K), rotating slideshows on shared displays, direct links and live updates for authorized source records, Steward-assisted creation and editing, and Easy Viewing for nonreaders. Respect the permissions of each viewer and display.

Acceptance example: an authorized family board tile reflects a changed meal plan without republishing. A required announcement rotates onto the kitchen display without marking anyone as having acknowledged it. When one member explicitly acknowledges, the publisher sees only that member credited.

**Feed filter (S21 task 13, Proposed engineering choices).** The Feed screen has a filter for what is already shown: chips for Events, Notices and Tasks (Activity and Combined views) and a From date (all views). It hides rows on the screen only; nothing is removed or changed and "Show everything" clears it. **Built in S21 task 16 (Proposed engineering choices):** a "From person" choice (Everyone, or one member) keeps only that person's posts and activity, and choosing a From date loads older pages, up to 30, until that date is on screen or nothing older is left, with "Loading older entries" shown meanwhile. Both are on the screen only and change nothing on the server. Search is in Universal Search.

**Activity windows by kind (S21 task 19, Proposed engineering choices).** A Group Admin can give events, notices and completed tasks each their own window (7, 30, 90, 180 or 365 days) beside the group's one window; a kind with none follows the group's. Like the group window it only decides what the Activity list shows: no record, post, comment or reaction is deleted, and posts are kept as before. Stored as an optional `kind_days` on the group's Feed settings; `GET` and `PUT /v1/groups/{groupId}/feed/settings` carry an optional `kindDays` (left unsent on a PUT, the kinds stay as they are). Not built: shorter defaults for chore completions (30 days) and location activity (7 days) and Steward summaries (90 days), because Activity does not yet include those kinds; they take their own windows when they arrive.

**Activity window per group (S21 task 11, Proposed engineering choices).** A Group Admin (the right to manage the Feed area, which presets never grant) may choose how far back the Feed's Activity list reaches: 7, 30, 90 (the default and what every group has today), 180 or 365 days. Nothing is deleted by this: the Activity list is worked out from the change journal when asked, so a shorter window only stops older entries showing and a longer one shows them again, and the records it shows are never touched; the screen says so. Posts are not affected (they are kept until removed, per 06N) and no setting here deletes a person's post. Separate windows by content type (30 days for chores and routines, 7 for location) wait for those to join the Activity list.

**Notices linked to events (S21 task 12, Proposed engineering choices; spec line IDEA-069 above).** A notice can name a calendar event the author can see and expire at that event's start or end, moved by up to 30 days either way; it then takes no expiry of its own. The expiry is worked out when the board is read, from the event as it is now, so rescheduling moves it with no extra step. For a repeating event it follows the first occurrence that had not ended when the notice was posted. When the event is removed, or no occurrence is left, the notice stops showing but stays stored, so it is archived and never deleted. The board learns only the event's times, never its details, and the link is not shown to people who cannot see the event (the notice itself shows to whoever may see the board). Not built: archiving into a visible archive list.

**Expired notices (S21 task 15, Proposed engineering choices).** Expiring a notice never deletes it. `GET .../boards/{boardId}/notices/archive` lists a board's expired notices for people who may read the board, newest first and at most 100, and the web Bulletin Board shows them read-only under an Expired notices button. A notice whose linked event was removed is not listed. Android is not built yet.

**Acknowledgement deadlines, reminders and escalation (S21 task 10, Proposed engineering choices).** A required notice may carry a deadline (`ackDeadline`, in the future, only with required reading). An hourly sweep reminds each person who may read the notice and may acknowledge it, and has not, once in the last 24 hours before the deadline and once after it passes; a person who cannot acknowledge (for example a younger child by default) is never asked, and a notice that has expired, or is more than seven days overdue, is left alone. When the deadline has passed and anyone is still waiting, the author is told once; the notice says the notice title and that not everyone has acknowledged, and never who (the author can already open the notice and see). Each person gets each kind of nudge once, kept in a small table. Escalation to a named guardian or coordinator, per-notice choice of what counts as a response, and read-aloud are not built.

**Extended 13 December 2026 (IDEA-069).** A notice can be linked to a calendar event and expire at its start, its end or a set offset after. Rescheduling moves the expiry. On cancellation the publisher chooses to expire it, keep it or mark it Cancelled. Expired notices are archived, never deleted. A viewer without access to the event sees only the expiry date, not event details.

<a id="announcements"></a>**Announcement & Acknowledgment (added 13 December 2026: IDEA-070, revised from doesn't-fit, option C).** Optional and comprehensive; ordinary Board posts stay informal by default. Distinguish published, confirmed device delivery, deliberate opening by an identified recipient, explicit acknowledgment and expiration. Tracking opens is configurable and disclosed. Authorized publishers can request no, optional or required acknowledgment, choose recipients and deadlines, and designate which responses count (Understood, question, need help, cannot do this, remind me later or custom). Support optional reminders and escalation to an authorized guardian or coordinator, read-aloud and picture assistance, optional Pebble controls, integration with household announcements ([Family display](#area-display), IDEA-243), authorized individual history, revision-specific acknowledgments with renewed confirmation for material changes, and visibly pending offline responses. Only authorized viewers may inspect individual status. Require identification on shared devices. Display, rotation, speech or opening alone never counts as acknowledgment. No gaze, microphone or attention monitoring. Acknowledgment is not proof of comprehension. This extends **Required reading** above.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Announcements that grew out of the fridge sticky note. A grown-up posts to the family or one group; it shows on Home and in Bulletin Board, family-wide ones on the TV, and notifies unless the poster says not to. | **Keep** |  |
| Children, the TV and people without the app only read it. | **Change** | Posting and moderation permissions per [06O](#d-06o). |
| A post stays until its poster or an admin takes it down, then is kept 30 days to put back. | **Change** | The recycle bin ([02N](#d-02n)). |
| One board of text posts. | **Change** | Several boards, layouts and rich content ([06O](#d-06o)). |
| Steward reads back a post before sending it. | **Keep** | [02K](#d-02k). |
| Older apps' `/api/fridge` sticky-note endpoint. | **Drop** | No old clients to serve. |

#### Features

- [ ] Independent group-bound board tiles, optional notification, expiry or archive, author and publication time. Use active theme colors rather than a fixed yellow note.
- [ ] Preserve earlier sticky-note content and subsequent board history.
- [ ] Named boards with scheduling, acknowledgments and permission-aware pinned tiles.
- [ ] **Note tile:** a personal or shared free-text sticky note shown as a live Home tile, backed by one Board note and inheriting its permissions and editing. (IDEA-025)
- [ ] Notices linked to a calendar event expire with it (start, end or an offset), follow reschedules, and are archived rather than deleted. (IDEA-069)
- [ ] Announcement & Acknowledgment: none, optional or required acknowledgment, chosen recipients and deadlines, counting responses, reminders and escalation, revision-specific acknowledgments ([announcements](#announcements)). (IDEA-070)
- [ ] Polls on boards through [shared polls](#xc-polls). (IDEA-061)
- [ ] Add a feature…

#### Functions

- [ ] Open the target board, show the selected group by name and compose without a redundant whole-family question. Keep Send a notification optional.
- [ ] Show authorized boards from different groups side by side with clear origin labels. Recheck access at render and tap. Ask for one destination when posting from a combined view.
- [ ] Offer personal, shared and group-wide boards; distinguish a display rendering from a person acknowledging a post.
- [ ] Edit the note from the tile or the Board; both show the same note, never a second copy. (IDEA-025)
- [ ] When a linked event is cancelled, ask the publisher to expire the notice, keep it or mark it Cancelled. (IDEA-069)
- [ ] Respond to an announcement with a chosen response; a response configured not to count leaves the acknowledgment open. Offline responses show as pending until synced. (IDEA-070)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Built in S21 task 3 (Proposed engineering choices):** a board and a notice are shared records in the `board` family. A board is private to its maker unless an audience is chosen (everyone, selected members or a set of members), and a notice always takes its board's audience, so it is readable by exactly the people who can read the board and nobody else. Making a shared board or posting needs create_shared; a private board needs create_personal, which is new on the board area and granted to adults only, because the rule below keeps child presets at reading. A notice has an optional title (up to 120 characters), text (up to 4,000), a priority of urgent, normal or low, a pin, and an optional expiry in the future; the list is pinned first, then by priority, then newest first, and an expired notice leaves the list but stays stored. The author can always remove a notice, and removing anyone else's needs delete_shared; removing a board takes its notices out of view. Not built yet: board settings and layouts, rich content, polls, scheduling, linked calendar events, required reading and acknowledgments, Home tiles per board, slideshows, and per-board sharing levels.

**Added in S21 task 4 (Proposed engineering choices):** the web has a Bulletin Board screen at `#/board`, opened from a `board` tile on Home (2x2 and 4x2, minimum 2x2); the bottom bar keeps its four places. The screen has a board picker that names each board's audience, a form to post a notice (title, text, priority, pin, take-down date), Remove on notices and boards (the server decides who may), and a form to make a board that is private or shared with the group. The tile shows the most important notice or two across the first five boards the person can read. Choosing which board a tile shows, per the one-tile-per-board rule in 03K, waits for tile settings.

**Added in S21 task 5 (Proposed engineering choice):** the Feed and Board lists tell each viewer what they may do: whether they can post, which posts, notices or boards they can remove, and whether they can make a shared or a private board. The web screens show the post form, a Remove button or the new-board form only when it will work; the server still checks every request. A person who can only read sees no form and no buttons.

**Added in S21 task 6 (Proposed engineering choices):** the Feed screen offers the three views the decision names. Combined mixes posts and activity (pinned posts first, then newest first), Posts shows posts only, and Activity shows what other parts of FamLogic did, with an Open link to the screen it came from. Nothing is stored for Activity: each entry is built when someone looks, from the change journal and the source record, and only for records the viewer may read now, so revoking access removes the entry at once (the acceptance example in the decision). Only the newest change to a record is shown, once. For now Activity covers new calendar events, new Bulletin Board notices and tasks marked done; the other categories in the decision (completed chores and routines, achievements, meal plan updates, shopping items, arrivals, maintenance) follow as their modules gain the records to read, and choosing categories per person, search and filtering, and Steward summaries are later tasks. Private messages are never read.

**Added in S21 task 7 (Proposed engineering choices):** each post can have comments (up to 1,000 characters) and emoji reactions. Both are records of the feed family shared with everyone in the group, so they are readable by exactly the people who can read the posts. Commenting and reacting need the feed's interact permission; people can always take back their own reaction or remove their own comment, and removing someone else's comment needs delete_shared. A person leaves each reaction at most once; the reactions offered are like, love, funny, wow, sad and thanks, kept by name on the server and shown as emoji on the web. Activity entries age out of the Feed after 90 days (the retention window in the Feed history decision); the original calendar event, notice or task is never touched, and posts, pinned posts and expiring posts follow their own rules. Deleting a post leaves its comments unreachable but they are not yet purged, and per-group retention settings, search, the date picker and Memories are later tasks.

**Added in S21 task 8 (Proposed engineering choices):** Required reading. A publisher can mark a notice Ask people to acknowledge it. Readers who may interact see an I have read this button; pressing it records their acknowledgement on purpose, and displaying the notice records nothing. An acknowledgement is a record of the board family readable only by the person who gave it and the notice's author, so the author sees exactly who has acknowledged (credited by name, with no one else) and each reader sees only their own. Acknowledging twice changes nothing, and it needs the board's interact permission, so younger children can read a required notice but not acknowledge it. Showing required notices on a shared display, reminders to people who have not acknowledged, and per-board Home tiles are later tasks.

**Added in S21 task 9 (Proposed engineering choices):** Polls on Feed posts. Each post has a Polls link that opens the shared poll component for that post. Making a poll needs the same permission as posting in the Feed, voting needs the same permission as reacting, and the poll's audience is its post's. Polls on calendar events wait for a way to keep a poll's audience in step when an event's calendar is shared differently.

**Added in S21 task 14 (Proposed engineering choices):** the Note tile can show one Board note (tile setting `notice`, a board id and notice id). It reads the note with the viewer's own access when Home loads or refreshes and never keeps a copy, so an edit on the Bulletin Board shows on the tile and losing access shows "This note is private". The tile's settings list the board notes the person can read; writing a new note is done on the Bulletin Board. A tile for one board is the Bulletin Board tile's Board setting.

**Rules.** Child presets start with eligible reading, not posting or editing. Apply explicit overrides. Each board retains its own group, notification choice and access policy even when neighboring tiles show another group. Only authorized viewers see individual acknowledgment status. Opening, display, rotation or speech never counts as acknowledgment; on shared devices the responder must be identified ([04B](#d-04b)). A material edit asks for fresh acknowledgment and keeps the earlier history.

#### Build contract

| | |
|---|---|
| Key | `board` |
| Records and storage | Board, post (text, image, expiry), per-tile source and notification setting; event link and expiry rule; acknowledgment request (recipients, deadline, counting responses, revision); per-recipient delivery, open and acknowledgment state |
| Actions | post, edit own, remove (own or manager), pin, set expiry, restore; link notice to event, request acknowledgment, respond, view individual status (authorized) |
| Clients | W A L D |
| Tiles | `board.<id>`; `note.<id>` (one Board note) |
| Jobs and notifications | Expiry; notification on new post; event-linked expiry; acknowledgment reminders and escalation |
| When switched off | Posts hidden, kept |
| Slice | [S21](#slices) |
| Checks | QA-BOARD |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-BOARD` · not run

- [ ] Two groups have identically named boards. Switch via the tile, post once with notifications off, then return. No content crosses boards and no alert is queued.
- [ ] Permit posting for one child by override. Another child inherits view-only access and a slideshow awards neither an acknowledgment.
- [ ] Edit the Board note and see the change reflected on the tile without a second copy. Revoking access hides the note. (IDEA-025)
- [ ] Reschedule a linked event and verify the notice expiry follows. Cancel it and see the publisher prompt. A viewer without event access sees no event title or details. (IDEA-069)
- [ ] Rotate a notice on the kitchen screen without crediting anyone. An identified recipient opens it and selects a response configured not to count. A subsequent explicit qualifying response offline stays pending until sync and credits only that person and revision. A material edit requests fresh acknowledgment without erasing the original history. (IDEA-070)

<a id="area-cal"></a>
### Calendar

`AREA-CAL` · M3 · v1.0 · approved behavior below · [Back to index](#modules)

Coordinate a group schedule while letting someone keep a genuinely private calendar.

**Current evidence · `b14168c`:** S: `calendar.go` (vault `Calendar/` notes), `calendar_personal.go`, `calendar_layers.go`, `calendar_feeds.go` (.ics links), `caldav.go` (two-way CalDAV); W: `renderCalendar`; A: `Agenda.kt`, `CalendarViews.kt`, `CalRoutinesTest`. **Status:** observed. **Gap:** 06R external invitations not found.

**Related decisions:** [03C](#d-03c) · [03E](#d-03e) · [03K](#d-03k) · [06S](#d-06s)

<a id="d-06p"></a>
#### 06P · Calendar structure and organization

Support multiple personal, shared and group-wide calendars per group. Allow as many user-created calendars as account limits permit. Each has a name, color, icon and description, with independently configurable view, edit and management permissions. Personal calendars are private by default. Support read-only calendars generated by other modules.

Display authorized calendars from one or more groups in a unified view with independently toggleable layers. Save each user’s layer visibility preferences across devices. Clearly identify the source calendar and group on each event. Require explicit destination calendar selection when creating an event from a combined view.

The calendar determines where an event belongs; sharing determines who can see it. Share individual events without duplicating them or granting access to the entire calendar. Apply the audience and membership rules in 03C–03D.

Acceptance example: Taylor shares one appointment from a private calendar with another member. The recipient sees updates to the same event, not a copy, and cannot browse other private appointments. Hiding a calendar layer on one device persists on another without changing anyone’s access.

[Decision finder](#decisions)

<a id="d-06q"></a>
#### 06Q · Calendar event creation and invitations

Keep four controls distinct: **Share with** sets visibility, **Invite** identifies intended attendees, **Assign** gives responsibility for specific duties, and **Notify** selects recipients of reminders and updates. Visibility alone does not imply participation. Accepting an invitation shows the original event in the participant’s calendar view without creating a duplicate (06P).

Offer optional RSVP management with Attending, Not attending, Maybe and Awaiting response. Mark participation as required or optional independently of the response. Support optional RSVP deadlines, automatic reminders for unanswered invitations, guest counts and additional attendees, event-specific tasks and checklists, attendance tracking and individual notification preferences. Allow invitations to people without FamLogic accounts where permitted.

Support proposed alternative dates and times, scheduling conflict detection and availability comparisons that do not reveal private event details.

Acceptance example: a birthday party is visible to the household, but only invitees appear on the RSVP list. One optional guest accepts and sees the same event in their calendar. A cake pickup task is assigned separately. When the organizer proposes a new time, a private appointment appears only as a scheduling conflict, not by title or details.

**Extended 13 December 2026 (IDEA-080, IDEA-081, IDEA-085, [§13](#ideas-review)).** **Leave-by reminders** use supported travel estimates or manual durations, configurable preparation and arrival buffers, optional location awareness and [journey](#journeys) integration; continuous tracking is not required. **Who's driving:** drop-off and pickup drivers are assigned on events through the existing Assign control; unassigned rides feed conflict hints; the driver receives leave-by reminders and can start ETA sharing in one tap; ride offers can be accepted or declined and handovers are recorded. Seeing the driver grants passengers no access to the driver’s location. **Conflict hints** are configurable and advisory: overlapping transport duties, too little travel time, chores assigned during absences, routine overlaps and pickup or work conflicts. They never block or reassign automatically, use only authorized availability without exposing private details, and work without AI; Steward may suggest alternatives.

[Decision finder](#decisions)

<a id="d-06r"></a>
#### 06R · External calendar invitations

Support standard calendar invitations by email and private, shareable event pages usable without a FamLogic account. Allow organizers to customize the cover image, description and theme. External access to a hosted page requires a properly configured server reachable by the guests. Downloadable `.ics` invitations must remain available without external server access.

Guests can view authorized details, updates and cancellations; accept, decline or tentatively accept; specify extra guests where allowed; submit requested information such as dietary restrictions; download an `.ics` file or add the event to an external calendar; receive optional reminders; access directions; and participate in enabled event polls.

Require explicit selection of externally visible details. Hide the guest list by default. Never expose internal account information, other events or unrelated modules. Issue unique, revocable links with configurable expiration, optional password protection and optional email verification. Automatically invalidate live invitations when access is revoked.

Acceptance example: a relative without an account can RSVP, submit a dietary restriction and add the party to their calendar without seeing the guest list or other household events. Revoking their invitation prevents further page access or RSVP changes. A local-only installation can still export an invitation file.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Each event is a Markdown note in `Calendar/` (start, end, people, place, repeat rule). | **Change** | A database record, mirrored to Markdown only when it's `shared-ordinary` ([§12.5](#data-design)). |
| Two-way CalDAV per person: the family calendar and one's own, at `/dav/<person>/…`, found through `/.well-known/caldav` (DAVx5, iPhone, Thunderbird). Extra details a calendar app adds are kept and sent back. | **Keep** | With app passwords instead of the main password. |
| Outside calendars by `.ics` or `webcal://` link, fetched every few hours, keeping the last good copy. | **Keep** |  |
| Layers (family, one's own, outside calendars, the day's routines), each ticked on or off and remembered per account. Hiding never changes who may see an event. | **Keep** | [06P](#d-06p). |
| Who sees an event: nobody tagged means everyone's and on the TV; tagged means its maker and the people tagged. Anyone else isn't told it exists: not listed, not found by id, not on the TV, not in Steward's answers, not over CalDAV. No "busy" markers. | **Keep** | Generalised to calendars with their own permissions ([06P](#d-06p)). |
| Admins in Admin Mode see children's events. | **Change** | [02A](#d-02a). |
| Three-day, work-week, week and month views; each event coloured by its outside calendar or person. | **Keep** |  |
| Invitations, replies and guest pages. | **New in v1.0** | [06Q](#d-06q), [06R](#d-06r). |

#### Features

- [ ] Day, week, month and agenda views; personal, optional work, family and external layers. Remember chosen layers by membership across devices.
- [ ] All-day and timed events, repeats and exceptions, reminders, a single-day Routines overlay and explicit read-only feeds.
- [ ] Layered calendars, selective invitations and controlled guest access.
- [ ] School and other calendars drive Universal Day Profiles, including per-child school calendars and custody schedules ([XC-DAYPROFILES](#xc-dayprofiles)). (IDEA-007, IDEA-008)
- [ ] Multi-event **countdown tile** for linked calendar events, custom dates, recurring birthdays and anniversaries, with icons, photos, colours, sizes, date or manual order, optional progress bars, day/hour/minute display and optional milestone alerts, on Home, Family Display and Easy Viewing, including a child-friendly sleeps view. (IDEA-026)
- [ ] Leave-by reminders from a travel estimate or manual duration, with preparation and arrival buffers ([06Q](#d-06q)). (IDEA-080)
- [ ] Drop-off and pickup drivers on events, ride offers, recorded handovers and one-tap ETA sharing for the driver ([06Q](#d-06q)). (IDEA-081)
- [ ] A birthday and anniversary layer, toggled on its own, from permitted profile and contact birthdays, weddings, adoptions, pet birthdays and adoption dates, and custom significant dates, deduplicated, with advance reminders. (IDEA-084)
- [ ] Advisory conflict hints for rides, travel time, absences, routines and pickup or work clashes, without AI ([06Q](#d-06q)). (IDEA-085)
- [ ] When an event of a chosen category or series is created, offer the linked packing template for review ([Checklists](#area-check)). (IDEA-083)
- [ ] Temporary dietary restrictions from event RSVPs feed meal planning ([dietary](#dietary)). (IDEA-125)
- [ ] Add a feature…

#### Functions

- [ ] Offer Just me where permitted, dynamic Everyone, static Select all and individual people. A deliberately selected family calendar defaults to group-wide unless Share with narrows access. Tags alone never grant or restrict access.
- [ ] Keep one shared event. Display it as an authorized layer rather than cloning it into private calendars.
- [ ] Edit one occurrence, future occurrences or the series with an impact preview. Preserve external UID and source ownership.
- [ ] Preview visibility, invitations, responsibilities and notifications separately; support a local calendar file when guest pages are unreachable.
- [ ] Reorder a countdown tile's events by date or by hand; a countdown never creates a running timer ([Timers & Stopwatches](#area-timers)). (IDEA-026)
- [ ] Assign a driver; swap the drive to someone else, who accepts or declines; the handover is recorded. (IDEA-081)
- [ ] Show a conflict as busy time only when the other event is private. (IDEA-085)
- [ ] Show ages or anniversary years only when permitted. (IDEA-084)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Calendar selection is meaningful. Distinguish opening a generic Add action from deliberately adding to Family. Removing the last recipient requires explicit confirmation of the wider scope. Respect time zone, date-only boundaries, recurrence exceptions and stale feed state. A driver assignment is a responsibility (03E), not a location grant. Conflict hints read only availability the viewer may see. The birthday layer is derived from Profiles, Contacts and Pets under their own field permissions and never exposes an age or birth year on birthday-only access.

**Built in S17 task 1 (Proposed engineering choices):** calendars and events are records of family `calendar` (payload kind `calendar` or `event`). A calendar's colour is a name from a fixed palette (red, orange, yellow, green, teal, blue, indigo, purple, pink, brown, gray), never a colour value, so every client draws it from its own theme. An event needs a calendar chosen on purpose, a start, a named time zone and optionally an end and a repeat; an all-day event's end is the day after its last day, as in iCalendar. Editing one occurrence stores an override keyed by the occurrence's wall-clock start (title, notes, place, a moved time, or cancelled); editing this and following splits the series, giving the new part its own UID and what is left of any COUNT; editing the whole series drops single-occurrence edits that no longer match a date, and says which first. **Added in task 2:** layer visibility per membership (migration 0027) and the API. **Added in task 4 (Proposed engineering choices, settled from [03C](#d-03c), [03F](#d-03f) and [03G](#d-03g)):** each calendar has its own sharing, kept per record (migration 0030) and usable by any module with shareable containers. A rule is one of the four cumulative levels (View, Contribute, Edit, Manage), Custom actions that must include View, or No access, for everyone or for one person; a person's own rule replaces the one for everyone, and the group's own permissions still apply on top, so sharing can narrow what a role may do in the Calendar area but never widen it. The calendar's owner always has every action. Mapping: View sees events; Contribute adds events; Edit changes and removes any event (cancelling one date counts as removing); Manage renames, changes sharing and deletes the calendar. A person may always change their own events (the group's own-item permission decides that). Sharing a calendar without naming a level gives Contribute (Proposed default). A calendar nobody else can view is private and sealed; sharing it moves it, with its history and kept conflicts, to the shared form, and unsharing moves it back. An event with no audience of its own follows its calendar: it is visible to the calendar's audience and to the calendar's owner, and moves with sharing changes and with the event when it is moved to another calendar; an event shared on its own keeps its own audience. Moving an event into a calendar needs Contribute there. **Added in task 5 (from [06Q](#d-06q); Taylor approved who sees the guest list and the 20-guest limit on 22 December 2026, and Taylor approved answering for one date of a repeating event on 22 December 2026):** invitations and RSVP for people in the group (migration 0033). An organiser (the event's owner, or anyone with Edit on its calendar) replaces the invitation list and marks each person required or optional; a person answers Attending, Not attending, Maybe or Awaiting for themselves only, with up to 20 extra guests, for the whole event or for one date of a repeating event (a date without its own answer follows the whole). Inviting someone lets them open that event, even from a private calendar, but not its calendar and not to change anything; taking the invitation away takes that access back, unless the event was shared on its own to them. Seeing an event never shows who was invited: the RSVP list is visible to the organiser, people who may edit the event and the invitees. Invite, share, assign and notify stay separate controls. **Added in task 6 (Taylor approved up to five reminders, who receives them and the up-to-five-minutes-late arrival on 22 December 2026):** event reminders. An event carries up to five reminders, each a number of minutes before it starts (from the start itself back to a week), set when adding or changing the whole series. A sweep on the job engine runs every five minutes, so a reminder arrives within five minutes after its time; an at-start reminder is not sent once a further sweep has passed, and none is sent for a date that has already started. Each reminder goes once per person per date (migration 0035 keeps the mark, so restarts and repeat sweeps send nothing twice); a failed send is tried again at the next sweep. Recipients are the organiser and the invitees who have not said they are not attending that date; a cancelled date gets none and a moved date uses its new time. Reminders go through the notification outbox, so each person's mode, mute, quiet hours and preview level apply. The sweep is paused with the other outbound work after a restore. **Added in task 7 (Proposed engineering choices, from the prototype table above and [06R](#d-06r)):** files and feeds for other calendar apps. A single event or a whole calendar downloads as an iCalendar (`.ics`) file, so an invitation or calendar can be shared with no outside server: repeats are written as RRULE with a UTC UNTIL, exceptions and cancelled dates as EXDATE, edited or moved dates as extra components with a RECURRENCE-ID, reminders as alarms, times with their zone by name (no VTIMEZONE block yet, which Apple, Google and Thunderbird accept but some older apps may not). Guest lists, who an event is shared with and anything the reader could not see are never written. A person can make private feed links (migration 0039, up to ten): a secret address that a calendar app subscribes to, read-only, shown once and kept only as a hash. A feed reads as its member each time it is fetched, so what they can no longer see leaves it, and it stops when they are removed or suspended, when they stop it, or if the secret is wrong; all failures look the same. A feed can cover everything the person can read or one calendar. **Added in task 8 (Proposed engineering choices):** outside calendars. A person with permission to create their own items follows an `https://` or `webcal://` link; the server reads it once to check it, then makes a private, read-only calendar they own (source `ics`, migration 0041) and keeps it current about every three hours from a job, checking up to 25 a sweep, keeping the last good copy and showing the last error and when it last worked. A wrong, empty or unreachable reply never removes events. Events are matched by their UID: new ones are added, changed ones updated, ones the file drops are removed; a changed date whose series is not in the file, an unknown time zone name, a broken rule or more than 5,000 events are skipped and counted, never guessed. A zone the file states for itself wins; otherwise the zone the person types when following (migration 0042); otherwise UTC, until a person's home location exists to take its place (Taylor, 21 December 2026: time zones default to the home location). A single date of a repeating event that the file moves, edits or cancels is kept on the event, and put back if the file drops the change. Up to 20 outside calendars each; a file may be up to 5 MB. The address is often a secret, so only people who manage the calendar see it; others see the host. An outside calendar can be shown to other people to view only, never to edit. It stops being checked when its follower is removed or suspended, or the calendar is deleted. The fetch is made safe by a separate reader that refuses any address that resolves to a private, loopback, link-local or shared-range place, checks the resolved address at connect time and again on every redirect, allows only the standard web ports, sends no cookies or sign-in, reads at most the size limit, and times out. **Added in task 10 (Proposed engineering choices, from the prototype table above):** two-way CalDAV for phone and desktop calendar apps (DAVx5, iPhone, Thunderbird). `/.well-known/caldav` moves to `/dav/`; a person's calendars are at `/dav/<username>/calendars/<calendar>/<uid>.ics`, across every group they are an active member of (named "Calendar (Group)" when there is more than one group). Sign-in is HTTP Basic with the username and an **app password**, never the main password: a long random secret per app (migration 0043, up to 20 each), shown once, kept as a hash, valid for calendars only (it opens nothing else, not even the rest of the API), stoppable on its own, and checked against the account every request. What a person sees and may do over CalDAV is decided by the same calendar rules as in the app (the same code paths, so a view-only share is read-only there, a private calendar of someone else does not exist, and an outside calendar is read-only); the door holds no permission rules of its own. Each event is a file named by its UID with an entity tag that changes with every revision, so a stale write is refused (412) and a calendar's change tag lets an app skip calendars that have not changed. A calendar app's copy wins for what it knows (title, notes, place, times, repeat, exceptions, changed single dates, reminders); details FamLogic has no field for (categories, a link, a colour, an app's own `X-` properties and a short list of standard ones) are kept and sent back. Guests, organiser and attendee lines are never written or kept. Not built: time-range filtering in queries (all events are returned, never more than the person may see), sync tokens, calendars made or removed from an app (done in FamLogic), VTODO tasks, free-busy, and scheduling. People turn this on under Calendar apps in the web app. Over plain http the password crosses the network readable; use https beyond the home network. **Added in task 11 (Proposed engineering choices, from [06R](#d-06r)):** guest event pages for people with no account. Someone who may change an event makes one private link per guest (migration 0051; up to 100 per event), which works for 1 to 365 days and can be stopped at once. The page shows the title and time always, the place and the notes only if the organiser ticked them, an optional question (such as dietary needs), and lets the guest answer yes, maybe or no, bring up to 10 more people if allowed, and add the event to their own calendar (an .ics with only what they may see). It never shows who else is coming, the group, other events, reminders or anyone's account; the guest's own label is only for the organiser. Links are `/#/guest/<secret>`, so the secret is not sent in a page request. The secret is long and random, shown once and kept only as a hash. The page reads the event as the person who made the link at every request, so it stops when the link expires or is stopped, when the event is deleted, or when that person can no longer see the event or leaves; every failure looks the same (404), and answers are never cached or passed on in a referrer. A repeating event shows its next date and the answer covers the series. Organisers see each guest's answer, extras and reply in the event editor. **Not yet built:** invitations sent by email, a password or email check on a link, a cover image and theme, guest polls and reminders, directions, and a guest list shown to guests (hidden, as the spec asks); a local-only server can still export an .ics. Also not yet built: proposed alternative times, conflict and availability hints, people without accounts ([06R](#d-06r)), reminders, feeds and CalDAV, the Android screens, and hiding edit controls per event owner in the web screens (the server already refuses).

**Added in task 13 (Proposed engineering choices):** a derived layer, id `layer:birthdays`, shows birthdays and other yearly dates. Calendar defines `DateSource` (`SignificantDates(ctx, groupID, viewerMembershipID)`), and the profiles side implements it, returning only dates that viewer may read; nothing is copied into events, so a date disappears for a viewer the moment the source stops returning it. Each date shows as an all-day, yearly showing marked `derived`: no event id, so it cannot be opened, edited, invited to, exported or shared from the calendar. The year is passed only when the viewer may know it; nothing shows before it. A person who is both a card and a contact appears once, by the source's key. 29 February shows on 28 February in years without a 29th. The layer switches on and off like any calendar through the same hidden-layers list. With no source the layer is empty. Not built: anniversaries and adoption dates (no fields yet), advance reminders, the countdown tile.

**Added in task 16 (Proposed engineering choices):** drivers and rides. An event has a drop-off and a pickup, each for every date or for one date. The organiser or an invitee may offer to drive an open ride. Asking someone else to drive needs the right to edit the event, and the person asked must be the organiser or invited (a drive is a duty of someone in the event). Whoever is asked answers for themselves, and nothing is reassigned until they accept; a person who is driving can hand over to someone, who accepts or declines, and the current driver stays until then; a driver can step down. Every offer, request, answer and handover is recorded and shown with the event. Anyone who can read the event sees who is driving, and never where they are. Leave-by reminders and ETA sharing for the driver come with the journeys work, and conflict hints from unassigned rides after that.

**Added in task 17 (Proposed engineering choices):** the single-day Routines overlay: the Day view has a Show routines switch (kept on the device) that lists the routines due that day, with their time and who they are for. It reads `GET /v1/groups/{groupId}/routines/schedule`, which only expands each routine's schedule for people who may view routines and never starts a run; week, month and agenda views do not show it. Asking someone to drive, or handing a drive over, now sends the person asked a notice under their own notification settings; a failure to send does not undo the request.

**Added in task 18 (Proposed engineering choices):** advisory conflict hints (`GET /v1/groups/{groupId}/calendar/hints`, at most 62 days). They read only events the person may read: a ride leg with no driver once the other leg is arranged, a request nobody has answered, a driver whose duties overlap each other or who is in another event at that time, and a routine due while its person is at an event. A drop-off or pickup counts as a 30 minute duty around the event's start or end until journeys give travel times. Hints never block, reassign or change anything, and never name an event the person cannot read; the week, day and agenda views show them under the day with a switch kept on the device. Chores during absences, travel time and busy-only hints for events the person cannot read are not built.

**Added in task 19 (Proposed engineering choices):** optional RSVP deadlines (`GET` and `PUT /v1/groups/{groupId}/events/{eventId}/rsvp-by`). Whoever may edit an event can set one, in the future and before the event starts; anyone who can read the event sees it, and an invitation lists it. Each invitee who has not answered is reminded once when the deadline is within a day, under their own notification settings (the reminder sweep sends it; a stored mark makes repeats harmless). An answer after the deadline is still taken. People without accounts are covered by guest links (what is stored about them is the organiser's label, their answer, extra guests and the answer to the organiser's question, visible to the organiser only); they are not reminded. Proposed alternative times and the availability comparison are not built.

**Added in task 20 (Proposed engineering choices):** an optional category label on events (up to 40 characters, one line, empty by default), set in the event form and through the API, kept by "this and following" and left alone by calendar-app updates. It exists so other modules can match on it, first an offer of a packing checklist ([06V](#d-06v)).

**Added in task 21 (Proposed engineering choices):** leave-by reminders (`GET`, `PUT` and `DELETE /v1/groups/{groupId}/events/{eventId}/leave-by`), shown in the event form as When to leave. The minutes to get there are typed by hand or copied from one of the setter's own saved trips ([journeys](#journeys)); there is no automatic travel time and no location is used. Getting ready defaults to 10 minutes and time to spare to 5. The reminder goes out when it is time to start getting ready, once per person per date, to the person who said they will drive that leg; the way there goes to the organiser when nobody is driving, and the pickup is only reminded when someone is collecting. A reminder is still sent late until the event starts. Anyone who can read the event sees the setting; only someone who may edit it changes it.

**Added in task 22 (Proposed engineering choices):** proposed other times (`/v1/groups/{groupId}/events/{eventId}/proposals`, `/v1/groups/{groupId}/proposals/{proposalId}`, `.../vote`, `.../apply`), shown in the event form as Other times. Someone who may edit the event proposes a new date and time for one date of it (up to 5 open at once). Invitees answer yes or no and are told whether the new time overlaps something on their own calendar; that is saved as a bare yes or no, never what the other thing is, so a private appointment shows only as a clash. The organiser and anyone who may edit see who answered and who has a clash, and apply one: that date moves as a normal edit and the other proposals for it close. After a new event is saved, the event form offers any checklist templates linked to its series, calendar or category ([checklist templates](#tasks)); nothing is added without a yes.

**Added in task 23 (Proposed engineering choices):** when another time is proposed, each invitee who has not said they are not coming gets one notice with the event title and the proposed time.  Proposals name one date.

**Added in task 24 (Proposed engineering choices):** a proposal on a repeating event can ask to change the time of day of every date (`allDates`). Only the time changes; the proposal keeps the named date's day, so repeat rules never conflict. Applying it moves the series start to the new time keeping its day and length.

**Added in task 14 (Proposed engineering choices):** a group made through the app starts with one calendar named Family, shared with everyone in the group at the default Contribute level, so the calendar is usable at once; the spec names a family calendar but does not say how it first appears. Groups that already exist are left alone. A rule for everyone now keeps a record shared with everyone even when its owner is the only member, so people who join later can read it; before, sharing with everyone in a one-member group quietly made the record private.

**Added in task 15 (Proposed engineering choices):** Polls on events. The event editor shows the event's polls and lets people with the Calendar area's create-shared permission make one (an area-level check, as for polls on other hosts); voting follows the same rules as everywhere. Whenever an event's audience changes (its calendar is shared differently, it moves, or an invitee is added) the calendar calls the polls re-align on it, so the polls always have the event's current audience.

The web calendar shows Birthdays as its own switch in the layer list (pink, hidden with the same list as calendars); a birthday opens nothing, since it is not an event.

#### Build contract

| | |
|---|---|
| Key | `calendar` |
| Records and storage | Calendar (layer), event with UID, RRULE, exceptions, time zone; invitation; external subscription; CalDAV mapping; ride assignments (drop-off, pickup, handovers); leave-by settings; derived birthday and anniversary layer; event-category link to packing templates |
| Actions | create personal/shared event, invite, respond, edit series or occurrence, subscribe to .ics, sync via CalDAV |
| Clients | W A L D; I |
| Tiles | `calendar`, `today`, `countdown`; multi-event `countdown` (IDEA-026) |
| Jobs and notifications | Feed refresh; reminders; invitation emails if configured (06R); leave-by reminders; conflict hints |
| When switched off | Stops reminders and feeds; events kept |
| Slice | [S17](#slices) |
| Checks | QA-CAL |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-CAL` · not run

To try what is built so far, follow [`Try-Calendar.md`](Try-Calendar.md). No check below is marked passed until it has a dated result tied to a commit and a client.

- [ ] Create a family event for two participants. Only those participants and authorized managers can access it as allowed; no personal copy exists. Revoke one participant and confirm the layer, reminder and export agree.
- [ ] Revoke a guest link and confirm the page stops working without implying that an already downloaded calendar file was erased.
- [ ] Show a recurring birthday and a one-off holiday on one tile; change order and show a sleeps visualization on an authorized display without creating active timers. (IDEA-026)
- [ ] With location disabled, use a manual travel duration and an arrival buffer to issue a leave-by reminder before the appointment. (IDEA-080)
- [ ] Assign Dad as pickup driver; he gets the leave-by reminder. A swap to Mum is accepted and recorded. Passengers see the driver name but no location unless separately shared. (IDEA-081)
- [ ] A person listed in Profiles and Contacts appears once in the birthday layer. Birthday-only access does not expose age or birth year. (IDEA-084)
- [ ] Flag competing rides without AI or automatic reassignment. Reveal only authorized busy time for a private appointment, not its title. (IDEA-085)

<a id="area-travel"></a>
### Trip Planner

`AREA-TRAVEL` · M6 · v1.0 · approved behavior below · [Back to index](#modules)

Plan a trip before departure without conflating an itinerary with a person's recorded movements.

**Current evidence · `b14168c`:** Not found. `trips.go` splits location trails into recorded journeys; no itinerary model, route or screen exists. **Status:** not built.

**Related decisions:** [04D](#d-04d) · [06G](#d-06g) · [06R](#d-06r) · [06AU](#d-06au)

<a id="d-06s"></a>
#### 06S · Trip Planner

For v1.0, provide a dedicated **Trip Overview** spanning planning, preparation, travel and post-trip review. Integrate with Calendar and other modules by linking to authorized source records rather than duplicating them. Trip participation does not override source permissions.

- **Planning:** destinations and multiple stops, departure and return dates, participants and external guests, daily itineraries with scheduled and unscheduled activities, destination research, saved points of interest, accommodation and transportation reservations, confirmation numbers, booking references, travel document attachments, collaborative planning and destination voting.
- **Preparation:** shared and individual packing lists, pre-departure tasks and checklists, pet and household care arrangements, vehicle preparation and maintenance reminders, travel document expiration reminders, countdown timers and Home tiles.
- **Travel:** interactive route maps, saved destinations, travel time and distance estimates, local weather forecasts, time zone adjustments, offline access to itineraries, reservations and essential documents under 04D, and optional participant location sharing under 06F.
- **Finances:** trip budgets, estimated versus actual expenses, shared expense tracking and splitting, currency conversion, and links to Budget and Fuel & Mileage.
- **Afterward:** photo albums, shared memories, authorized actual route history (06G), final expense summaries, trip archives and reusable trip templates.

Acceptance example: a family plans a multi-stop trip, checks a reservation offline and updates a shared packing list. A fuel expense linked to the trip appears once in the final total. A guest can see the shared itinerary without gaining access to private documents or route history.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Not built. The roadmap planned vacations, road trips and day trips as an ordered agenda with optional times, hotel and rest-stop search along a route (through the family's SearXNG), saved to Calendar, with packing lists. (Map's "trips" are recorded journeys, a different thing.) | **New in v1.0** | [06S](#d-06s). |

#### Features

- [ ] Ordered day trips, road trips or vacations with optional times, stops, lodging, rest breaks, notes, packing lists and chosen travelers.
- [ ] Keep planned stops distinct from recorded routes and optional live location.
- [ ] A Trip Overview connecting itinerary, lodging, preparation, authorized costs and archived memories.
- [ ] Trip day pages as an editable display and Home template: today's itinerary, next stop and ETA, destination weather and today's checklist items ([06AX](#d-06ax)). (IDEA-087)
- [ ] Journey ETAs and destination weather summaries for trips ([journeys](#journeys), [06AO](#d-06ao)). (IDEA-041, IDEA-051)
- [ ] Trip summaries from shared expense arrangements ([shared expenses](#shared-expenses)). (IDEA-182)
- [ ] Add a feature…

#### Functions

- [ ] Reorder stops, move part of an itinerary to another day and preview changes to linked calendar entries.
- [ ] Turn a packing template into a trip-specific checklist. Offer manual stops when search is offline.
- [ ] Link an existing booking to its stop and authorized expense; surface selected essentials offline without copying permissions.
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules.** Require a deliberate action to publish anything to a wider group. Link authorized events once by trip and stop IDs. Specify an offline essentials cache under 04D; compare route providers separately.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-086 Trip budget and shared expenses: trip budgets, split expenses and Budget links are explicit in [06S](#d-06s); verify one purchase appears once across both views. IDEA-088 Travel documents: private travel attachments already fit Trip Overview; test offline access and that joining a trip does not grant document access.

#### Build contract

| | |
|---|---|
| Key | `trips` |
| Records and storage | Trip, itinerary item (transport, lodging, activity), linked checklist and events, documents (encrypted) |
| Actions | create trip, add items, share, link packing checklist, add to calendar |
| Clients | W A |
| Tiles | Trip countdown (`countdown` bound to a trip) |
| Jobs and notifications | Pre-trip reminders |
| When switched off | Trips kept, links reduced |
| Slice | [S32](#slices) |
| Checks | QA-TRAVEL |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

**Built in S32 task 1 (23 December 2026).** Trips with ordered stops on the server, API and web: a trip is readable only by its maker and the travelers they name until it is shared with the group on purpose; stops (getting there, place to stay, activity, meal, note) have an optional day and times, are reordered by dragging or Alt and the arrow keys, and follow the trip's audience; people outside the group are names only. Not built yet: bookings and documents, calendar links, packing checklists, the countdown tile and reminders, voting, archive and templates, Android, and anything that calls an outside service.

**Built in S32 task 2 (23 December 2026).** Bookings with confirmation numbers: sealed, each with an audience of its own (the trip's maker, the person who added it and the readers the maker picks from the people on the trip), never following the trip when it is shared or when travelers change, and left out of the itinerary, notices, shared screens and Search. Not built yet: linking a booking to an expense, essentials kept for offline use, travel document files.

**Built in S32 task 3 (23 December 2026).** Packing lists made from a checklist template for the people on the trip (or privately), kept in Tasks and linked from the trip; and a trip with dates put on a calendar as one all-day entry carrying only its name and dates, readable by the trip's own readers and kept in step with it. Not built yet: per-stop calendar entries with a preview, the countdown tile and reminders.

**Built in S32 task 4 (23 December 2026).** A vote on where to go: the trip hosts shared polls, which follow the trip's audience (everyone, or the owner and travelers) and are re-aligned whenever travelers or sharing change, so a person taken off the trip loses its votes. A closed poll does not change the trip by itself. Not built yet: the countdown tile and reminders, document expiry reminders, archive and templates.

**Built in S32 task 5 (23 December 2026).** Pre-trip reminders: a daily sweep tells the trip's maker and named travelers a week before and the day before the first day, once each, with the trip's name and the number of days only. Archived trips and trips without a start date are skipped. Not built yet: archive and templates.

**Built in S32 task 6 (23 December 2026).** Travel document reminders (**Proposed**, the coordinator's pick, not the owner's): any booking may carry one optional "document runs out" day, with no new booking kind. When the trip is within sixty days, the people who may read that booking are told once if the document runs out within 180 days of the trip's last day, or before it. The notice names the trip only and says "a travel document expires soon, check if it needs renewing", or "a travel document will have expired by the end of the trip": never the booking, its number or the date. The 180 days is a rule of thumb, not every country's rule. A changed day is told again; people who cannot read the booking are told nothing. Existing bookings have no day and so send nothing. The web booking form has the day and the booking shows it.

**Built in S32 task 7 (23 December 2026).** The trip countdown (**Proposed**, an engineering choice): the existing Countdown tile has a new setting, Count down to, with Calendar events (the default, so nothing changes) or Calendar events and trips. With trips switched on, each group's trips the person may read, with dates and not archived or finished, appear as one row counting to the first day, in days or sleeps. A trip already on the calendar with its name on its first day is not counted twice. A group that refuses the Trips area still shows its events. It reads each trip through the person's own permissions, so a trip kept private to its maker and travelers shows only to them. Not built: a tile bound to one chosen trip.

**Built in S32 task 8 (23 December 2026).** Trip archive on the web: a trip's maker (and anyone who may edit it) can archive it from the trip, which keeps the trip with its stops, bookings, packing lists and votes but takes it off the list into an "Archived trips" fold, out of the Countdown tile and out of reminders; "Bring this trip back" undoes it. Archiving does not change who can see the trip and does not remove its calendar entry. Not built: reusable trip templates, a tile bound to one chosen trip.

**Built in S32 task 9 (23 December 2026).** Reusable trips (**Proposed**, an engineering choice: a trip is its own template, with no separate template record): "Plan a trip like this" on any trip the person can read, archived or not, makes a new trip with the same place, notes and itinerary, each stop's day moved by the distance between the old and new first day (a stop that would fall outside the new dates, or any stop when no dates are given, comes across unscheduled with its times cleared). It never brings bookings or confirmation numbers, the travelers or guests, votes, packing lists or the calendar entry, and the new trip is readable only by its maker and the travelers named for it. Repeating the same request makes no second trip or stop. Not built: a tile bound to one chosen trip, Android.

#### Acceptance · `QA-TRAVEL` · not run

- [ ] A traveler changes a hotel in a restricted itinerary. The public calendar and location feed acquire no address or inferred trip details.
- [ ] A traveler can see the shared itinerary without gaining access to the organizer’s receipt, historical route or private document.
- [ ] On a holiday-rental TV, show today’s itinerary and next stop from the trip day template while hiding confirmation numbers and documents. Edit the template without affecting the source trip. (IDEA-087)

<a id="area-tasks"></a>
### Tasks

`AREA-TASKS` · M2 · v1.0 · approved behavior below · [Back to index](#modules)

Use shared editing components for four recognizable ways of tracking work, not a single generic list with hidden special cases.

**Current evidence · `b14168c`:** S: `tasks` + `taskParts`, `tasks_live.go` (`/api/tasks/changes`), `task_conditions.go`; A: `Tasks.kt` (four tabs), `TasksTabsTest`, `TasksLiveTest`. **Status:** observed. **Gap:** single tasks, checklists, chores and routines are separate stores; 06T conversion between them not found.

**Related decisions:** [03E](#d-03e) · [06U](#d-06u) · [06V](#d-06v) · [06W](#d-06w) · [06X](#d-06x)

<a id="d-06t"></a>
#### 06T · Unified task structure and conversion

Use one underlying record structure with four distinct interfaces and dedicated tabs: Tasks (single, non-recurring), Checklists (multiple items, non-recurring), Chores (single, recurring) and Routines (multiple steps, recurring). Allow conversion between all four types without recreating the record.

Offer **Convert to…** in the item menu. When an edit changes recurrence or structure, automatically determine the resulting type, explain why and preview the changes before applying them. Require explicit confirmation before removing incompatible information. Make conversions reversible through version history (02M–02N).

Preserve ownership, assignments, sharing permissions, attachments, comments, compatible settings, historical completions and previously awarded points. Keep existing references from Calendar, Home tiles, Steward and other modules working.

Acceptance example: adding a weekly schedule to a Task makes it a Chore. Adding steps makes it a Routine; removing recurrence makes it a Checklist. The same Home tile and calendar links still work. Restoring a prior version does not erase completion history or award points twice.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Lists and to-dos are Markdown notes (`Lists/`, `To-dos/`); an item is a task line with `@who`, `#tag` and `📅 date`, under optional sections. Items are matched by their text. | **Change** | One task record type with stable ids and conversion ([06T](#d-06t)); Markdown is a mirror. |
| Live updates: every change moves a counter; clients fetch again and get only what they may see. Nothing about the change itself is sent. | **Keep** | The change feed ([§12.6](#sync)). |
| Starts and ends: an item can start on a day or time (🛫) or on arriving somewhere (🛬), and end at a time (⌛) or on leaving (🏁). Ending isn't doing; nothing is sent when something starts or ends. | **Keep** |  |
| Someone's own To-Do list can be shared per person as View or Edit; Edit never lets them delete the owner's items or share it on; a role can still limit it. | **Keep** | General sharing rules ([03F](#d-03f)). |
| Deleting is for whoever added it, or an admin in Admin Mode; items with no known maker only for admins. | **Change** | Creator rules stay; the recycle bin and [02A](#d-02a) apply. |
| The family can rename parts ("Lists" was once "Odds & Ends"). | **Keep** |  |

#### Features

- [ ] Four top tabs in this order: Tasks, Checklists, Chores, Routines. Start on Tasks. Use a checkmark, checkbox list, one circular arrow and two chasing arrows respectively.
- [ ] Shared card anatomy for status, title, people, time or place, optional points, context menu and primary action.
- [ ] One underlying task model with separate entry points for Tasks, Checklists, Chores and Routines.
- [ ] Add a feature…

#### Functions

- [ ] Start with title-only quick add. Offer structure and recurrence without requiring extra answers. Show only applicable scheduling and completion controls. Preview the resulting category before converting.
- [ ] Allow time or place conditions, links and independent audience, assignee and edit controls. Respond live to changes on other devices.
- [ ] Keep a large scrollable editor, visible final action and a static hint if the tab strip extends beyond the screen.
- [ ] Preview structural and recurrence changes, preserve identity and explain incompatible options before conversion.
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Separate definition, recipient, run and completion. A user can see something without editing it. Distinguish assigned completion from generic viewing. A type change must explain effects on active work, rewards, tiles and history instead of recreating the item silently.

#### Build contract

| | |
|---|---|
| Key | `tasks` |
| Records and storage | Shared task model: definition, occurrence, completion; kind = single · checklist · chore · routine (06T) |
| Actions | view by tab, convert between kinds (06T), bulk complete (own) |
| Clients | W A L D; I |
| Tiles | `tasks.mine`, `tasks.todos`, `tasks.chores`, `tasks.routines` |
| Jobs and notifications | Occurrence generation (S13) |
| When switched off | Disables all four parts together; records kept |
| Slice | [S11](#slices) |
| Checks | QA-TASKS, FLOW-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-TASKS` · not run

- [ ] Create each combination of single/list and once/repeating. Verify its tab, editor, default icon, Home shortcut, server classification and Steward terminology agree.
- [ ] Convert an awarded chore and reverse it from history. Keep one original award and retain authorized links.

<a id="area-single"></a>
#### Single Tasks

`AREA-SINGLE` · M2 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Tasks](#area-tasks)

Capture one thing to do without making the person design a schedule first.

**Current evidence · `b14168c`:** S: `todos`, `lists.go` (vault notes), `sharing.go` (own list View/Edit), `todo_own_test.go`, `deletes.go`; W: `renderLists`; A: `OddsEnds.kt`, `OwnListFirstTest`, `ListItemRowTest`. **Status:** observed.

**Related decisions:** [03E](#d-03e) · [06T](#d-06t) · [06Y](#d-06y)

<a id="d-06u"></a>
##### 06U · Individual task functionality

Require only a title for quick creation from any supported screen. Reveal advanced options on demand. Default to private when personal spaces are enabled, with no recurrence, due date or assignment required. A task remains active until completed, archived or deleted.

Optional details include a description with Markdown notes, priority (Low, Normal, High, Urgent), start date, due date and time, estimated duration, multiple configurable reminders, an associated place or location reminder, one or more assignees, categories and labels, attachments (photos, documents and other files), comments, prerequisite tasks, completion evidence (notes, photos or verification), rewards (stars or points) and a scheduled Calendar time block.

Support drag-and-drop prioritization, bulk editing and reassignment, snoozing and rescheduling, saved filters and custom views, templates, intentional duplication, completion history, reopening, optional completion approval and Steward-assisted creation and management. Separate permission to create tasks from permission to receive and complete assignments.

Acceptance example: entering “Buy batteries” and pressing Enter creates a task with no additional form or deadline. An authorized adult can assign it to a child who cannot create tasks. The child can complete the assigned task without gaining task creation rights.

**Extended 13 December 2026 (IDEA-108).** Prerequisites are expanded across Tasks and, where appropriate, Chores, Checklists and Routines: multiple prerequisites and cross-person sequences, automatic availability when prerequisites are met, optional ready notifications, optional ready-only filtering, discoverable blocked work with reasons, expandable dependency sequences, circular dependency prevention and authorized bypass that never falsely completes a prerequisite. Visibility permissions are respected: a blocked reason never reveals a prerequisite the viewer may not see.

Acceptance example: one person completes the last prerequisite and the next assignee sees the ready task. A circular dependency is blocked. An authorized override does not mark any outstanding prerequisite complete.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A to-do sits in someone's own To-Do list or a family one, with a due day, a person, tags and an optional place reminder. | **Keep** |  |
| Someone's own list is private; an admin in Admin Mode reaches a child's. | **Change** | [02A](#d-02a). |
| Jobs from a family meeting land on a "From family meetings" list. | **Keep** |  |

##### Features

- [ ] One-off task, optional due time, link, place or time reminder, assignee, notes and explicit completion.
- [ ] No recurrence or due date by default. Default to private where enabled if no audience, assignment or destination was chosen. Otherwise preview the authorized shared destination. A tag alone never changes this.
- [ ] Title-only creation with optional scheduling, dependencies, evidence and approval.
- [ ] Quick Add from anywhere ([XC-QUICKADD](#xc-quickadd)), snooze shortcuts ([XC-SNOOZE](#xc-snooze)) and Undo ([XC-UNDO](#xc-undo)). (IDEA-002, IDEA-005, IDEA-004)
- [ ] Task dependencies across people and, where appropriate, chores, checklists and routines, with ready notifications, a ready-only filter and blocked reasons ([06U](#d-06u)). (IDEA-108)
- [ ] Add a feature…

##### Functions

- [ ] Type a title and save. Keep it until checked off rather than expiring it overnight.
- [ ] Assign a task to a child without granting edit rights to the entire list. Offer undo and a history of who completed it.
- [ ] If recurrence is chosen, explain that the result is a Chore.
- [ ] Offer additional fields only on demand. Distinguish assignment from granting general creation rights.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Distinguish a reminder becoming due from the item becoming unavailable. Route an unspecified Steward task to the requester's authorized default destination. Unknown names, failed assignment and failed sharing are not fallback paths.

##### Build contract

| | |
|---|---|
| Key | `tasks.single` |
| Records and storage | Single task: title, notes, assignees, due (optional), repeat (optional), audience |
| Actions | create personal/shared, assign, complete, reopen, edit, delete, restore |
| Clients | W A L; I |
| Tiles | `tasks.mine` |
| Jobs and notifications | Due reminders |
| When switched off | Follows Tasks |
| Slice | [S11](#slices) |
| Checks | QA-SINGLE, FLOW-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-SINGLE` · not run

- [ ] Add a private task with no deadline. Advance the date, sign out, sign in on web, then complete it. It survives until completion and never appears on a family display.
- [ ] Assign work to someone with completion but no creation grant; completing must not let them create a second task.
- [ ] One person completes the last prerequisite and the next assignee sees the ready task. Block a circular dependency. An authorized override does not mark any outstanding prerequisite complete. (IDEA-108)

<a id="area-check"></a>
#### Checklists

`AREA-CHECK` · M2 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Tasks](#area-tasks)

Support a shopping list, packing list or reference sheet with one authoritative definition.

**Current evidence · `b14168c`:** S: `lists.go`, `list_each.go` (one list per several people), `list_details.go`, `list_start.go`, configured tile `checklist.<id>`; A: `OddsEnds.kt`. **Status:** observed; shares the `todos` registry row. **Gap:** 06V reuse as a template not confirmed.

**Related decisions:** [03F](#d-03f) · [06T](#d-06t) · [06AD](#d-06ad)

<a id="d-06v"></a>
##### 06V · Checklist completion and reuse

Choose a completion mode per checklist. **Shared progress** is the default: one check counts for everyone. **Individual progress** tracks each participant separately; suggest it when appropriate, such as for a packing list. **Assigned items** designates responsible people per item. Allow shared and individually assigned items to coexist on one checklist.

Synchronize changes in real time among authorized participants. Show who checked each item and when. Offer a progress bar and percentage, a consolidated progress view for authorized parents or coordinators, optional completion approval and rewards. Completed items can stay in place, move to the bottom or be hidden.

Support expandable categories and sections, drag-and-drop ordering, optional quantities, units, descriptions and attachments, **Uncheck all** for reuse, reusable templates and Markdown import and export.

Acceptance example: checking milk on a shared grocery list updates everyone’s view. On an individual packing list, one child checking socks leaves the other child’s socks unchecked. An authorized parent can see both children’s progress separately. A party checklist can mix shared preparations with a cake pickup assigned to one person.

**Extended 13 December 2026 (IDEA-109).** Recurring checklists start a fresh occurrence on a daily, weekly, monthly or custom schedule or by Day Profile, with a configurable reset time, optional early manual reset and optional carryover. Completion history, assignments, categories, attached instructions and the shared or individual progress mode are preserved. Duplicate rewards are prevented and a late offline update applies only to its own occurrence. A recurring checklist stays distinct from a recurring chore, and a reusable checklist can be attached to a chore.

Acceptance example: start a new weekly checklist attached to a chore. Prior history and instructions are preserved. A late offline check from last week changes only that occurrence and cannot award twice.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Shared lists (shopping, packing) with sections, ticked from the list or its tile. | **Keep** |  |
| A list each person does: one packing list for Sam and Mia; each ticks their own, and an item is done for the family when everyone has. Points go to each person once. Off by default. | **Keep** | [06V](#d-06v). |
| A list can start on arriving somewhere (once; the day is kept) and end at a time or on leaving, taking its undone items with it. | **Keep** |  |
| A recipe's ingredients go onto the shopping list in one tap. | **Keep** | Combined quantities ([06AD](#d-06ad)). |
| Saving a list to use again. | **New in v1.0** | [06V](#d-06v). |

##### Features

- [ ] Named lists, sections, ordered items, optional links, checkboxes or reference bullets; repeatable Home tiles, each targeting a chosen list.
- [ ] Distinguish a shared collective checklist from linked individual progress. Label the mode; never infer it from the number of people.
- [ ] Shared, individual and assigned-item modes with progress attribution and reusable templates.
- [ ] Packing templates linked to event categories or recurring events; a matching new event offers the checklist for review and each acceptance makes a fresh copy for the right person. Works with Day Profiles and custody schedules; no AI. (IDEA-083)
- [ ] Recurring checklists that reset on a schedule or Day Profile into a fresh occurrence, keeping history, assignments and instructions; attachable to a chore ([06V](#d-06v)). (IDEA-109)
- [ ] Add a feature…

##### Functions

- [ ] Use Add to a checklist to select an authorized existing list. Ask before creating a missing named list.
- [ ] Insert an item while other people are working. Propagate the definition to active views but preserve each person's ticks in individual mode.
- [ ] Reorder without changing IDs. Make a repeating checklist a Routine after confirmation.
- [ ] Offer individual mode for packing, shared mode by default, and identify who checked each line and when.
- [ ] Accepting an offered packing list creates a new assigned checklist; the template is unchanged. Nothing is attached without review. (IDEA-083)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Keep reference bullets non-checkable. View does not imply tick. Default to shared progress; offer individual and assigned-item modes.

##### Build contract

| | |
|---|---|
| Key | `tasks.checklist` |
| Records and storage | Checklist with items, per-person progress (each-person lists), template flag |
| Actions | create, add/check/edit items per 03F level, reuse as template, start on arrival |
| Clients | W A L D; I |
| Tiles | `checklist.<id>`, `quickadd` |
| Jobs and notifications | Start-on-arrival trigger |
| When switched off | Follows Tasks |
| Slice | [S11](#slices) |
| Checks | QA-CHECK, AUD-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

**Built in S11 task 7 (Proposed engineering choices).** Checklist templates are kept for the whole group: a name and 1 to 200 items, with links that say when each is offered. A link is an event series (the event's UID, `event_series`), a calendar (`event_calendar`) or an event category label (`event_category`). Anyone who may see tasks sees the templates; making one needs the right to create shared tasks, and changing or retiring one needs the right to edit shared tasks. Offers are asked for with what the event is (its series, calendar and category) and return the linked templates once each; nothing is attached until a person accepts. Accepting makes a new unticked checklist with the template's items, for the person accepting or for a named member (the ordinary assign right applies), and the template is unchanged; later edits to a template never reach a copy already made. API: `GET/POST /v1/groups/{groupId}/checklist-templates`, `PUT/DELETE .../{templateId}`, `POST /v1/groups/{groupId}/checklist-template-offers`, `POST .../{templateId}/accept`. Web (task 8): under Tasks, Checklists, a Templates section lists them with Start a copy (for me or for a member), Change (name, items, categories to offer it for) and Remove template. Not built: the offer on the new-event form (the calendar thread adds an optional event category and shows the offer), per-person ticks (individual mode), start on arrival, recurring reset.

##### Acceptance · `QA-CHECK` · not run

- [ ] Two siblings use individual progress. One completes a step; a parent adds another. Both see the new step, but only one has the original tick. A read-only observer cannot tick it.
- [ ] Check one personal packing item. A different participant remains unchecked, while a shared grocery line updates for both.
- [ ] Create a swimming event; the swim-kit template is offered, and accepting creates a new assigned checklist without changing the template. (IDEA-083)
- [ ] Start a new weekly checklist attached to a chore. Preserve prior history and instructions. A late offline check from last week changes only that occurrence and cannot award twice. (IDEA-109)

<a id="area-chores"></a>
#### Chores

`AREA-CHORES` · M3 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Tasks](#area-tasks)

Use a recurring single action for work that comes around again, with or without points.

**Current evidence · `b14168c`:** S: `chores.go`, `chores_http.go` (`choreAuth`), `chore_ends.go`, `upkeep_log.go`, `chores_test.go`; A: `Chores.kt`. **Status:** observed. Younger children see only chores assigned by name (`assignedOnly`).

**Related decisions:** [03E](#d-03e) · [06T](#d-06t) · [06Y](#d-06y) · [06AA](#d-06aa)

<a id="d-06w"></a>
##### 06W · Chore assignment and rotation

Support seven modes per chore:

- **Fixed:** the same person is responsible each occurrence.
- **Rotating:** cycle through selected members.
- **Individual:** each assigned person completes their own occurrence.
- **Shared:** one eligible member’s completion counts once for everyone.
- **Collaborative:** multiple people participate in a single completion.
- **Open:** eligible members voluntarily claim an available chore. Default to Open when no one is assigned, not Individual.
- **Random:** choose an eligible person at random for each occurrence.

Support daily, weekly, monthly and custom recurrence, custom rotation order, advancement by scheduled occurrence or successful completion, weighted rotations, temporary exclusions for illness, vacations or other absences, configurable automatic skipping of unavailable members, one-time assignment overrides without permanently changing the rotation, upcoming assignment previews and optional automatic workload balancing.

Provide configurable deadlines, reminders and missed-chore handling, optional photographic evidence and parental approval, completion notes and history, and individual or shared rewards. Credit the actual performers and prevent duplicate completions and reward payouts. Integrate with Calendar, Rewards, Chore Trades and Steward.

Acceptance example: an unassigned car wash is available for an eligible member to claim. A retry of the same completion credits the performer only once. A one-time substitute for a rotating chore receives the credit without permanently changing the rotation order.

**Extended 13 December 2026 (IDEA-101, IDEA-102, IDEA-111, [§13](#ideas-review)).** **Fairness view:** a weekly view for authorized adults of how household work is shared, using a configurable effort measure (count, estimated minutes, weights or stars). Adult chores count. Excused days (vacation, illness, custody) are not counted against anyone. No leaderboard; private to authorized adults by default. **Chore marketplace:** Open chores may carry optional bonus stars that can increase until claimed. Claims are first come, first served, decided atomically on the server: simultaneous claims yield one winner and no double payout. Optional fallback to rotation and claim release. Bonus payouts are approved by an adult through the normal rewards ledger. **Seasonal chores:** annually repeating active date ranges set by the user (hemisphere-neutral), optionally following Day Profiles. Out-of-season chores are hidden from active views but keep their history.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Each chore is a Markdown note (who, how often, next due, stars) with its history as lines ("done by Sam"). | **Change** | A database record with a completion log; Markdown mirror. |
| A chore is for the people named on it. | **Change** | Seven assignment modes, Open by default when no one is named ([06W](#d-06w)). |
| A repeating chore stays due until done, or ends at a cutoff ("ends 20:00") or when someone leaves a place; that day is kept as missed and it moves on. Doing it later turns missed into done. | **Keep** |  |
| A chore can start at a time or when someone arrives somewhere. | **Keep** |  |
| Stars go to whoever did it. Children see theirs first, big, with a tick; parents see everyone's. | **Keep** | [06Y](#d-06y). |
| A reminder at the chore's time of day, and on arriving at its place. | **Keep** |  |
| Home care, vehicles and other assets make their upkeep chores once per job, marked with where they came from. | **Keep** | [06AF](#d-06af). |

##### Features

- [ ] Cadence, actionable window, rotation or named assignment, optional claim, reminders, completion history, end conditions and links to assets.
- [ ] Separate skip, missed, completed, undo and retired states. Avoid deleting a schedule to pause it.
- [ ] Recurring work with rotation preview, exclusions, substitutes and actual-performer credit.
- [ ] Chores follow Day Profiles and Away mode: excused days aren't missed, essentials are kept or reassigned ([XC-DAYPROFILES](#xc-dayprofiles)). (IDEA-006, IDEA-007)
- [ ] Weekly fairness view for authorized adults with a configurable effort measure; adult chores count, excused days don't; no leaderboard ([06W](#d-06w)). (IDEA-101)
- [ ] Chore marketplace: Open chores with optional bonus stars that can grow until claimed, optional fallback to rotation and claim release ([06W](#d-06w)). (IDEA-102)
- [ ] Seasonal chores with yearly active date ranges, optionally following Day Profiles ([06W](#d-06w)). (IDEA-111)
- [ ] The rotation engine also rotates meal cooks for a linked meal plan ([Meals](#area-meals)). (IDEA-129)
- [ ] Bill responsibilities appear as linked chores; ticking one never marks the bill paid ([06AV](#d-06av)). (IDEA-180)
- [ ] Add a feature…

##### Functions

- [ ] Preview upcoming dates in group local time. Let an eligible assignee finish the current occurrence, not future ones.
- [ ] Display the responsible person and whether a parent recorded completion on their behalf. Confirm reassignment and retirement.
- [ ] Recalculate upcoming obligations without rewriting historical credit.
- [ ] Apply a one-off substitute to the intended occurrence and preview the next rotation before accepting.
- [ ] Two members claim the same open chore at once: one wins, the other is told it's taken, and one bonus is paid after adult approval. (IDEA-102)
- [ ] Out-of-season chores leave active views and return when their range starts; their history stays readable. (IDEA-111)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Use a stable occurrence identity and a separate award record. A repeated tap, an offline replay or a second screen must not award twice. Changing an asset rule updates only work created by that rule. A marketplace claim is a single server-side compare-and-set; retries and offline claims cannot produce two winners or two payouts. Seasonal ranges are evaluated in the group's time zone and tested across the year boundary, including devices that were offline. The fairness view is visible only to authorized adults unless shared.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-100 Photo proof: photo evidence and parental approval are explicit in [06W](#d-06w); exercise optional proof without posting it to the Feed. IDEA-110 Grown-up chores: use the same eligible-member assignment and completion rules for adults; include an adult in the rotation test.

##### Build contract

| | |
|---|---|
| Key | `tasks.chores` |
| Records and storage | Chore definition, rotation, occurrence, completion with evidence, reward value; bonus offer and claim (marketplace); seasonal active range; effort measure |
| Actions | create, assign/rotate, complete with note or photo, approve (if required), skip, end occurrence |
| Clients | W A L D; P; I |
| Tiles | `chores` |
| Jobs and notifications | Occurrences, rotation, cutoffs |
| When switched off | Follows Tasks |
| Slice | [S14](#slices) |
| Checks | QA-CHORES, TIME-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-CHORES` · not run

- [ ] Complete the same occurrence from two devices, replay the request and undo once. There is one completion and at most one matching credit and reversal; the next occurrence still exists.
- [ ] Two people claim the same open occurrence concurrently. Resolve the conflict without a duplicate completion or payout.
- [ ] Advance a seasonal chore across the year boundary with one device offline; it activates once, in season, and its history survives. (IDEA-111)

<a id="area-routines"></a>
#### Routines

`AREA-ROUTINES` · M3 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Tasks](#area-tasks)

Turn a repeatable sequence into a fresh run without losing its instructions or history.

**Current evidence · `b14168c`:** S: `routine_plans.go`, `routine_bank.go`, `routine_conditions.go`, `routine_icons.go`; W: `renderRoutines`; A: `RoutinesMeals.kt`, `Pictures.kt`; TV. **Status:** observed.

**Related decisions:** [06T](#d-06t) · [06AM](#d-06am) · [06AZ](#d-06az) · [06BB](#d-06bb)

<a id="d-06x"></a>
##### 06X · Routines

At the end of a scheduled run, mark unfinished steps incomplete without a penalty. Offer optional carryover. Choosing another routine from a tile runs it once; changing the default takes a separate action.

Acceptance example: An unfinished bedtime step is marked incomplete without a penalty. Running a different routine once from the tile leaves the original shortcut unchanged.

<a id="guided-routines"></a>**Guided routine mode (added 13 December 2026: IDEA-106, [Q06](#ideas-review) option C).** A fully integrated guided mode for children and adults, explicitly optional and configurable; ordinary untimed checklists stay usable without it ([REQ-09](#s3)). Steps can be untimed, suggested-duration or minimum-duration. Offer configurable picture countdowns (bars, rings or visual clocks), independent visual, audible and tactile cues, spoken instructions, gentle expiry alerts, pause and resume, extra-time and assistance requests. Offer distraction-free full screen, the next step presented after confirmed completion, overall progress and an estimated finish, and optional redistribution of remaining suggested time. Integrate with Daily Timeline, authorized single- or multi-person Family Display, a configurable Launcher foreground, Pebble step, time and completion controls, and an authorized parental view of the current step and help requests. Timing uses [Timers & Stopwatches](#area-timers). Expiry never marks a step done or advances it as completed. No automatic overtime penalty; the routine-end rules above still apply.

**Done for today (added 13 December 2026, IDEA-107).** An optional celebration when a person finishes a routine or their chores, configurable per person, device and routine. It respects reduced motion and quiet hours, can be dismissed instantly, never blocks the screen, and can optionally show on Family Display and Pebble.

Acceptance example (IDEA-106): run an untimed checklist without prompts. In a guided run let a two-minute timer expire: the step stays incomplete with no penalty, and the person may request more time. Confirming completion presents the next step. Ending a run with unfinished steps does not grant completion.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A routine (Morning, After school, Bedtime) has people, a start and optional end time, and days. Its steps are ticked for this time round and clear when it comes round again. It stays on until its end, or the next one starts. | **Keep** |  |
| Separate schedule notes (`Schedules/`, type rhythm) that set routine times. | **Drop** | Each routine carries its own schedule. |
| Routines can be switched off and kept, started by hand for someone (app, console, a tile or Steward), and several can be on at once. | **Keep** | Starting from a tile runs it once ([06X](#d-06x)). |
| Start on arriving, end on leaving, or end when every step is done; whichever end comes first wins. Unfinished steps stay not done and show a small "missed last time" sign next time. A child's routine ending goes to the feed for grown-ups. | **Keep** | No penalty ([06X](#d-06x)). |
| Each step gets a picture from its words ("Brush teeth" → toothbrush), or the emoji it starts with, so young children can follow without reading. | **Keep** |  |

##### Features

- [ ] Reusable bank, days and people, ordered steps, optional illustrations, individual progress, all-day or bounded custom times and optional links to Timelines.
- [ ] Distinguish a reference routine from a checklist. Previous missed steps may be marked discreetly on the next run.
- [ ] One-time alternate launches, linked time blocks, step read-aloud and optional carryover.
- [ ] Routines follow Day Profiles, Away mode and custody schedules ([XC-DAYPROFILES](#xc-dayprofiles)). (IDEA-006, IDEA-007, IDEA-008)
- [ ] Optional streaks and gentle goals shown on Progress Tracker, with no penalty for a broken streak ([06AL](#d-06al)). (IDEA-103)
- [ ] Optional guided mode with untimed, suggested or minimum step durations, picture countdowns, cues, spoken steps, pause, extra-time and help requests ([guided routines](#guided-routines)). (IDEA-106)
- [ ] Optional “Done for today” celebration, per person, device and routine, respecting reduced motion and quiet hours. (IDEA-107)
- [ ] Add a feature…

##### Functions

- [ ] Tap to start the configured routine. Long press or use the accessible menu to run a different one once. Change the default only through a separate edit.
- [ ] For a scheduled run, close at the first applicable end: scheduled end, eligible completion or configured fence departure. Reference bullets never trigger all-checked.
- [ ] Reset at the group's configured day boundary for all-day runs. Keep previous outcomes and summarize incomplete work privately.
- [ ] Explain unfinished steps without automatic penalty; expose the linked occurrence required for conditional access.
- [ ] In guided mode, confirm a step to see the next one; a step whose time runs out stays open and offers more time or help. (IDEA-106)
- [ ] A guardian sees the current step and help requests for a routine they are authorized to follow. (IDEA-106)
- [ ] Dismiss the celebration with one tap; it never covers an unfinished task. (IDEA-107)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** A time trigger and its linked timeline block must converge on one run. Resolve skipped and repeated wall times once. Distinguish template edits from per-run state; do not reset ongoing participants when a step is added. Guided mode and celebrations are optional per person and device. A timer expiry is never a completion and never a penalty. Picture countdowns pair with non-colour cues ([XC-ACCESS](#xc-access)).

##### Build contract

| | |
|---|---|
| Key | `tasks.routines` |
| Records and storage | Routine definition, steps with pictures, conditions, run, step completion; guided-mode settings per routine, person and device (step durations, cues); help and extra-time requests; celebration preference |
| Actions | create, start (scheduled, manual, alternate one-time), complete step, pause, bank/retire |
| Clients | W A L D; P |
| Tiles | `routines`, `startroutine.<id>` |
| Jobs and notifications | Scheduled starts and ends, conditions |
| When switched off | Follows Tasks |
| Slice | [S15](#slices) |
| Checks | QA-ROUTINES, TV-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-ROUTINES` · not run

- [ ] An active run ends early on leaving a place. Later scheduled end does not close it again or double-pay. Tomorrow's run starts clear and prior progress remains readable.
- [ ] Use a different routine once, then return to the original tile. Its target and already-completed steps remain unchanged.
- [ ] Run an untimed checklist without prompts. In a guided run let a two-minute timer expire: the step stays incomplete with no penalty, and the person may request more time. Confirming completion presents the next step. Ending a run with unfinished steps does not grant completion. (IDEA-106)

<a id="area-rewards"></a>
#### Rewards and stars

`AREA-REWARDS` · M3 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Tasks](#area-tasks)

Make point changes understandable to the person who earned or spent them.

**Current evidence · `b14168c`:** S: `rewards.go`, `/api/rewards` (8 routes), `/api/members/{id}/stars`, `list_points_test.go`; W and A call rewards. **Status:** observed.

**Related decisions:** [04D](#d-04d) · [06Z](#d-06z) · [06AA](#d-06aa) · [06AZ](#d-06az)

<a id="d-06y"></a>
##### 06Y · Rewards and stars

Keep a transaction history. Credit verified completions once, require approval for managed children’s redemptions by default, and correct mistakes with a linked reversal. Stars do not expire by default.

Acceptance example: Two sync attempts for the same verified chore yield one credit. A correction appears as a linked reversal rather than erasing the original entry. A managed child’s redemption awaits approval by default.

**Extended 13 December 2026 (IDEA-104).** A person can choose a catalog reward as a savings goal and see progress toward it. Optional earmarking within the same ledger is a label, not a second balance; spending earmarked stars before the goal is reached can require parent approval.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Parents list rewards priced in stars; a child asks; a parent approves (stars come off) or declines. | **Keep** | [06Y](#d-06y). |
| A balance per child, changed in place. | **Change** | A transaction history with linked reversals ([06Y](#d-06y)). |
| A child's points at the top of Chores: total, this week, and the next reward. | **Keep** |  |
| Stars handed out in a family meeting, which a parent can take back. | **Keep** | As a linked reversal. |

##### Features

- [ ] Optional reward catalog, point balance, reasoned history, claim or redemption, approval and reversal.
- [ ] Treat optional Steward cosmetics as a possible reward category, not a prerequisite for using assistance.
- [ ] Verified awards, linked reversals and optional screen-time redemptions.
- [ ] Stars attached to kudos posts, credited only by an authorized adult ([Family Feed](#area-feed)). (IDEA-067)
- [ ] Savings goals for stars toward a chosen catalog reward, with optional earmarking ([06Y](#d-06y)). (IDEA-104)
- [ ] Optional parent-approved conversion of stars to allowance money, recorded in both ledgers ([Budget](#area-budget)). (IDEA-105)
- [ ] Add a feature…

##### Functions

- [ ] Show cost and resulting balance before redemption. Let authorized adults approve, decline or correct with a reason.
- [ ] Record adjustments separately. Never silently edit prior history or use a display as an earning person.
- [ ] Show the applicable allowance and approvals before redemption. Require connectivity to spend.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Use integer units and an immutable transaction linked to actor, beneficiary, event and reversal. Restrict totals and explanations. Steward must obtain parent confirmation for points changes. No public leaderboard by default.

##### Build contract

| | |
|---|---|
| Key | `tasks.rewards` |
| Records and storage | Reward catalog, star ledger (append-only), reward request |
| Actions | earn (from completion), request reward, approve/decline, adjust balance (manager, audited) |
| Clients | W A L D |
| Tiles | Stars on `chores` |
| Jobs and notifications | — |
| When switched off | Ledger kept; earning stops |
| Slice | [S14](#slices) |
| Checks | QA-REWARDS, DATA-02 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-REWARDS` · not run

- [ ] Two devices attempt the final affordable reward together. Only one succeeds; a correction restores the exact original balance with a visible reason.
- [ ] Replay an approved request. Exactly one debit and one time extension result; an unauthorized app stays blocked.

<a id="area-habits"></a>
#### Habits and deductions

`AREA-HABITS` · M3 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Tasks](#area-tasks)

Keep habit coaching and any explicit deductions separate from earned chore credit.

**Current evidence · `b14168c`:** S: `habits.go` (deductions), `/api/habits`; W and A call it. **Status:** observed.

**Related decisions:** [02F](#d-02f) · [06X](#d-06x) · [06Y](#d-06y)

<a id="d-06z"></a>
##### 06Z · Habits and deductions

Make habits optional and deductions off by default. If enabled, require a reason visible to the affected member and authorized reviewers, never the public feed. Do not allow negative balances.

Acceptance example: If deductions are enabled, a deduction cannot take the balance below zero. The member and authorized reviewers can see the reason, but it never appears in the public feed.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Deductions: parents list habits with points ("Left toys out: 5"); tapping one for a child takes the points off, never below zero, with a note to the child saying why. | **Change** | Off by default; the reason is seen by the child and reviewers only ([06Z](#d-06z)). |
| Tracking habits to build. | **New in v1.0** | [06Z](#d-06z). |

##### Features

- [ ] Opt-in list of named habits, values, recipient, explanation and private history.
- [ ] Show what is being changed and distinguish a manual deduction from a missed routine.
- [ ] Optional deductions, private reasons and a nonnegative floor.
- [ ] Add a feature…

##### Functions

- [ ] An authorized adult selects the relevant person and habit, reviews the reason and confirms.
- [ ] Let the recipient see the actual change. Correct a mistake through a linked reversal, not by modifying the original.
- [ ] Display the actual deduction and recovery entry to authorized reviewers only.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Enforce a zero floor and store the actual deduction. No automatic punishment for missed, late or offline events; no disclosure to unrelated viewers.

##### Build contract

| | |
|---|---|
| Key | `tasks.habits` |
| Records and storage | Habit, deduction entry (ledger) |
| Actions | define habit, record deduction, reverse (manager) |
| Clients | W A |
| Tiles | — |
| Jobs and notifications | — |
| When switched off | Kept, inactive |
| Slice | [S14](#slices) |
| Checks | QA-HABITS |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-HABITS` · not run

- [ ] Apply a deduction larger than the available points. Do not create a negative balance; reversal restores only the amount taken.
- [ ] An incomplete routine with deductions disabled produces no debit, reason disclosure or public feed event.

<a id="area-trade"></a>
#### Chore trades

`AREA-TRADE` · M3 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Tasks](#area-tasks)

Let eligible people voluntarily exchange one assignment without transferring an entire recurring schedule.

**Current evidence · `b14168c`:** S: `barter.go`, `/api/barters`; A: `Barter.kt`; W calls it. **Status:** observed.

**Related decisions:** [06W](#d-06w) · [06Y](#d-06y)

<a id="d-06aa"></a>
##### 06AA · Chore trades

Require both parties to accept a trade, plus guardian approval by default for managed children. Until approval, the original assignment stands. Afterward, missed work stays with the new assignee and earns no automatic credit.

Acceptance example: Two managed children accept a swap. The original assignment stands until guardian approval. Once approved, a missed occurrence stays with the new assignee and awards no credit.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A child offers a chore to a sibling for points. Once accepted it's theirs (for its next time); when done the points move. It shows in the feed and a parent can undo any trade. | **Change** | Guardian approval before it takes effect; missed work stays with the new assignee ([06AA](#d-06aa)). |

##### Features

- [ ] Offer, amount, intended recipient, accept, decline, withdraw, expire, complete and authorized reversal.
- [ ] Show who remains responsible while the offer is pending.
- [ ] Two-party agreement and managed-child approval before reassignment.
- [ ] Add a feature…

##### Functions

- [ ] Reference a concrete occurrence and show both people the terms. Validate both memberships and available points at acceptance.
- [ ] Move the agreed amount only on verified completion; handle a changed assignment or expired offer visibly.
- [ ] Display pending versus effective responsibility and revalidate the occurrence when approval arrives.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Both parties accept; require guardian approval by default for managed children before changing responsibility. Keep points and assignment consistent. The next occurrence returns to its original rule. Never expose unrelated balances in Feed.

##### Build contract

| | |
|---|---|
| Key | `tasks.trades` |
| Records and storage | Trade offer, acceptance, transfer of one occurrence |
| Actions | offer, accept, decline, cancel, approve (if required) |
| Clients | A W |
| Tiles | — |
| Jobs and notifications | Offer expiry |
| When switched off | Open offers cancelled |
| Slice | [S14](#slices) |
| Checks | QA-TRADE |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-TRADE` · not run

- [ ] A withdrawn offer cannot be accepted from an old screen. An accepted trade affects one run only and repeated completion settles it once.
- [ ] If a guardian declines after both children accept, the original assignment and balances stand.

<a id="area-meals"></a>
### Meals

`AREA-MEALS` · M4 · v1.0 · approved behavior below · [Back to index](#modules)

Plan what to eat, use saved recipes and coordinate shopping without entering the same ingredient in multiple places.

**Current evidence · `b14168c`:** S: `meals`, `meals_more.go`, `meals_stock.go` (stock and the end-of-day wrap-up), `/api/meals`, `/api/wrapup`; W: `renderMeals`; A: `RoutinesMeals.kt`. **Status:** observed.

**Related decisions:** [06AC](#d-06ac) · [06AD](#d-06ad) · [06AS](#d-06as)

<a id="d-06ab"></a>
#### 06AB · Meals

Offer weekly planning, leftovers, serving counts, shared display views and a shopping-list preview. Do not require a nutrition log.

Acceptance example: A household plans weekly servings and leftovers, previews the shopping list and displays the menu in the kitchen without creating a nutrition log.

<a id="dietary"></a>**Dietary integration (added 13 December 2026: IDEA-125, [Q07](#ideas-review) option C, superseding the initial later recommendation).** Match explicitly shared per-person tags against recipes and ingredients, filter for diners and flag potential conflicts in meal plans. Tags cover allergies, intolerances, religious and ethical restrictions, dislikes and custom categories, each as required exclusion, strong preference or ordinary preference. Support potential substitutions for review, meal variations, Shopping List product conflict flags, Pantry filters, temporary guest restrictions from event RSVPs and optional Steward help. Dietary matching works without AI. An optional Health link requires explicit authorization for selected information only. Using a restriction is separate from access to the underlying medical details. No automatic disclosure on displays. Unknown ingredients are unverified, never presumed safe. FamLogic never guarantees an allergen-free meal. AI-generated substitutions need human review.

**Also added 13 December 2026:** non-AI **meal rotation suggestions** from meal history that avoid recent repeats, with optional preference tuning (IDEA-124); an optional daily **Who's home for dinner?** poll through [shared polls](#xc-polls) with a response deadline that updates the meal's serving count (IDEA-128); and a **cook** assigned to meal slots, optionally rotating through the chore rotation engine linked to the meal plan, without a second rotation editor (IDEA-129).

Acceptance example (IDEA-125): an authorized planner sees a required peanut exclusion and a potential recipe conflict without seeing the underlying diagnosis. An unknown sauce remains unverified. Without Steward the planner can still check meals and filter recipes. An unapproved display reveals no private restriction.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| The week's meals as one note per week, a heading per day and lines like "Dinner: Lasagne", with a choice of which meal slots show. | **Keep** |  |
| The menu on the family display. | **Keep** |  |
| Servings, leftovers and a shopping preview. | **New in v1.0** | [06AB](#d-06ab). |

#### Features

- [ ] Week view, configurable meal slots, recipes, servings, leftovers, shopping handoff and an optional display tile.
- [ ] Keep a shared dinner plan distinct from a private food or nutrition log.
- [ ] Weekly planning, leftovers and optional individual nutrition logs.
- [ ] Per-person dietary tags matched against recipes, meal plans, shopping and pantry, with required, strong and ordinary levels ([dietary](#dietary)). (IDEA-125)
- [ ] Meal rotation suggestions from history, avoiding recent repeats, without AI. (IDEA-124)
- [ ] Optional daily “Who's home for dinner?” poll that sets the serving count. (IDEA-128)
- [ ] Cook assignment on meal slots, optionally rotating with the chore rotation engine. (IDEA-129)
- [ ] Add a feature…

#### Functions

- [ ] Choose a recipe or enter a simple description, change servings, move a meal and preview missing ingredients.
- [ ] Send selected ingredients once to a chosen checklist. Do not change stock until the user records an actual purchase or consumption.
- [ ] Carry an authorized leftover forward without asserting that anyone ate the original dinner.
- [ ] Flag a meal that conflicts with a diner's required exclusion and offer reviewed substitutions or a variation. (IDEA-125)
- [ ] When the dinner poll closes, update the meal's serving count from the answers. (IDEA-128)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Keep a stable link between meal slot, recipe revision and generated checklist rows. Do not assume everyone ate a planned meal or broadcast dietary restrictions through a tile. A planner may use a restriction without seeing the medical detail behind it. Unknown ingredients are labelled unverified. Restrictions never appear on a shared display unless that display is authorized for them. **Built so far (dietary tags, S22 task 9: server and API).** A dietary tag is its own sealed record in its own permission area `dietary`: a person (profile id), a kind (allergy, intolerance, religious, ethical, dislike, custom), a label, a level (required, strong, ordinary), an optional end date for a temporary tag such as a guest's, and a source (self, planner, RSVP). Viewing tags is separate from the Health section of a profile, so a planner uses a restriction without seeing the medical detail; the tag carries no diagnosis. Someone who may edit shared tags can tag anyone; anyone else may tag only their own card, which is how a person shares their own restriction. Expired temporary tags drop out of lists and checks. `POST /v1/groups/{groupId}/dietary-check` matches the diners' tags against ingredient names and returns conflicts (required first), the ingredients it could not place (reported as unchecked, never presumed safe) and a standing note that matching is by name only and never guarantees a meal is free of an allergen. It needs the dietary view right, so for someone without it a meal shows as not checked, never as clear. Preset values for the `dietary` area are Proposed: adults see and manage every tag; teenagers, older children and grandparents see tags and tag their own card; younger children and friends have none. The group lists behind the matching (peanut, tree nut, dairy, egg, gluten, soy, fish, shellfish, sesame, pork, beef, meat, alcohol) are a small starting list. On the web, a Food section on a person's profile card lists their tags and adds or removes one (kind, what, how firm, an optional end date); it stays out of the way for anyone who may not view tags. Not built yet: filters in the meal plan, shopping and pantry (the meals work uses the check), temporary tags from event RSVPs, the optional Health link, substitutions and Steward help. **Guests' food notes (S22 task 3).** Someone who may change an event and edit shared dietary tags can turn a guest's answer into a temporary note for that guest (kind, what to avoid, how strict); it is stored as a sealed dietary tag with source `rsvp`, the event and the guest's name, and ends on the event's last day (never earlier or later, whatever the planner sends). A meal check names the event as a diner (`event:<id>`) to include those notes; a conflict then names the guest. Free text is never parsed into a tag automatically, so an unread answer cannot silently pass as safe or appear as a restriction. Notes for guests with accounts use their own profile tags.

#### Build contract

| | |
|---|---|
| Key | `meals` |
| Records and storage | Week plan with slots, meal entries linked to recipes, wrap-up setting; dietary tags per person (sensitive when linked to Health); meal cook assignment; dinner poll |
| Actions | plan week, assign cook, add to shopping, view |
| Clients | W A L D; I |
| Tiles | `meals` |
| Jobs and notifications | End-of-day wrap-up |
| When switched off | Plans kept |
| Slice | [S22](#slices) |
| Checks | QA-MEALS |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

**Built in S22 task 15 (Proposed engineering choices):** a meal's dialog offers its leftovers as a separate later meal (default the next day, Lunch when the group has that meal) using the existing leftover link, so they add nothing to the shopping preview and claim nothing about who ate the first dinner. When the recipe has a newer version the same dialog can list what changed (servings, ingredients added, removed or re-measured, reworded steps) before the person chooses the existing update. Web only; substitutions for a dietary conflict wait for a reviewed substitution list the spec does not yet define.

#### Acceptance · `QA-MEALS` · not run

- [ ] Move a dinner from Tuesday to Thursday and reopen its shopping preview. No duplicate ingredients are added; the old display date refreshes.
- [ ] Plan a shared dinner. No individual health entry appears without an authorized logging action.
- [ ] An authorized planner sees a required peanut exclusion and a potential recipe conflict without seeing the underlying diagnosis. An unknown sauce remains unverified. Without Steward the planner can still check meals and filter recipes. An unapproved display reveals no private restriction. (IDEA-125)

**Dinner poll sets servings (S22 task 12, Proposed engineering choices; IDEA-128).** When a "Who's home for dinner?" poll on a planned meal has closed, the person who may edit the meal plan can send the result to "This meal's servings": the number of people who chose the option they pick becomes the meal's servings (at least one), and nothing else about the meal changes. It is a deliberate step, once per poll, and is refused when the answers are hidden. It is not automatic, because it changes planned data. Not built: an automatic daily poll.

<a id="area-recipes"></a>
#### Recipes

`AREA-RECIPES` · M4 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Meals](#area-meals)

Keep a recipe usable as a kitchen reference, a printable page and an ingredient source.

**Current evidence · `b14168c`:** S: `/api/recipes` (incl. `/{id}/shop`), `meals_more.go` (recipe book changes), wiki `Vault-Guide.md`; W: recipe pages; A: `RoutinesMeals.kt`. **Status:** observed.

**Related decisions:** [06AB](#d-06ab) · [06AD](#d-06ad) · [06BB](#d-06bb)

<a id="d-06ac"></a>
##### 06AC · Recipes

Save the chosen recipe version with each planned meal. Offer an explicit update when the original changes so ingredients do not silently change after shopping.

Acceptance example: Editing a recipe after shopping leaves the planned ingredients unchanged until the planner explicitly updates that meal.

**Extended 13 December 2026 (IDEA-120, IDEA-121, IDEA-122, [§13](#ideas-review)).** **Import from a web page** using schema.org Recipe data, with a preview and source attribution; page content is treated strictly as data, never as instructions. **Cooking Mode** is distraction-free, with adjustable large text and touch targets, optional screen-awake, step-by-step instructions with step-specific quantities, ingredient and preparation checklists, concurrent cooking timers through [Timers & Stopwatches](#area-timers), hands-free navigation and timer commands, optional read-aloud, preserved progress and authorized cross-device continuation. It works offline for locally available recipes without Steward or AI; Steward help is optional. **Scaling and conversion** by servings or a custom factor, metric and US customary units, fractions and kitchen-friendly formatting, Fahrenheit and Celsius, personal unit preferences and a confirmed shopping-list recalculation. The source and non-numeric amounts are preserved; uncertain or incompatible conversions are flagged; ingredient-specific mass and volume conversions are used only with reliable information. Cooking time and temperature are not scaled automatically.

Acceptance examples: with Steward off, open a locally available recipe offline, advance by touch, and start two timers. Resume after interruption without losing the step or checkmarks; once synced, continue from another authorized device (IDEA-121). Scale a recipe and verify that numeric ingredient amounts adjust but seasoning to taste, cooking time, temperature and the saved original do not. An unsupported cups-to-grams conversion is flagged; the shopping list changes only after confirmation (IDEA-122).

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Recipes as notes with an Ingredients section; tags; rules for who may change one; removing one. | **Keep** |  |
| Ingredients to the shopping list in one tap; recipe cards print on a clean paper page. | **Keep** |  |

##### Features

- [ ] Yield, ingredient groups, quantities and units, instructions, source, notes and optional nutrition data.
- [ ] Large step view with a deliberate way to keep a screen awake and return to the current step.
- [ ] Pinned versions in meal plans and authorized spoken preparation steps.
- [ ] Import a recipe from a web page's schema.org Recipe data, with preview and source attribution ([06AC](#d-06ac)). (IDEA-120)
- [ ] Cooking Mode: large text, screen awake, one step at a time with its quantities, checklists, several timers, hands-free next and read-aloud, resumable on another device ([06AC](#d-06ac)). (IDEA-121)
- [ ] Scaling by servings or factor and unit conversion with flagged uncertain conversions ([06AC](#d-06ac)). (IDEA-122)
- [ ] Add a feature…

##### Functions

- [ ] Scale servings while preserving author text and nonnumeric instructions.
- [ ] Select ingredients to add, link to meal slots and print an authorized version without navigation or private annotations.
- [ ] Compare a newer recipe to the planned version and offer a deliberate update.
- [ ] Share a recipe page from another app or paste its address; review the imported fields before saving ([XC-ANDROID](#xc-android)). (IDEA-120, IDEA-011)
- [ ] Confirm before a scaled recipe changes the shopping list. (IDEA-122)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Keep authored quantities canonical. Flag ambiguous units. Pin the scheduled recipe revision. Show meaningful changes and require an explicit update before recalculating the plan. Imported page text is data: an instruction inside a recipe page is stored as recipe text and never acted on ([§9.4](#s9)). Scaling never rewrites the saved original.

##### Build contract

| | |
|---|---|
| Key | `meals.recipes` |
| Records and storage | Recipe (Markdown eligible): ingredients with quantities, steps, photos |
| Actions | create, edit, import from link, add ingredients to shopping |
| Clients | W A; I |
| Tiles | — |
| Jobs and notifications | — |
| When switched off | Follows Meals |
| Slice | [S22](#slices) |
| Checks | QA-RECIPES |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-RECIPES` · not run

- [ ] Double servings on a recipe with a numeric amount and a seasoning marked to taste. Only the numeric amount scales; the original recipe remains unchanged.
- [ ] Edit an ingredient after shopping. The planned version and purchased quantities stay unchanged until explicitly revised.
- [ ] Import a page whose description contains an instruction to change a member's permissions; the text is saved as recipe content and nothing else changes. (IDEA-120)
- [ ] With Steward off, open a locally available recipe offline, advance by touch, and start two timers. Resume after interruption without losing the step or checkmarks. Once synced, continue from another authorized device. (IDEA-121)
- [ ] Scale a recipe and verify that numeric ingredient amounts adjust but seasoning to taste, cooking time, temperature and the saved original do not. An unsupported cups-to-grams conversion is flagged; the shopping list changes only after confirmation. (IDEA-122)

<a id="area-pantry"></a>
#### Pantry and shopping

`AREA-PANTRY` · M4 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Meals](#area-meals)

Answer what is on hand and what to buy next while keeping shopping and spending separate.

**Current evidence · `b14168c`:** S: `meals_stock.go`, `/api/pantry` (incl. lookup), `/api/fridge`, `meals_stock_test.go`; W: pantry calls; A: `MealsStock.kt`. **Status:** observed.

**Related decisions:** [06V](#d-06v) · [06AC](#d-06ac) · [06AU](#d-06au)

<a id="d-06ad"></a>
##### 06AD · Pantry and shopping

Suggest shortages and combine compatible quantities. Checking off an item does not automatically change stock or spending. Confirm purchases before applying inventory or expense updates.

Acceptance example: Two recipes call for milk in compatible units. The list combines the quantities and flags a shortage. Checking off milk alone changes neither stock nor expenses.

**Extended 13 December 2026 (IDEA-123, IDEA-126, IDEA-127, [§13](#ideas-review)).** **What can I make?** matches recipes to recorded pantry stock, using compatible quantities and dietary rules, and flags missing ingredients; it works without AI. **Store aisle order:** a manually set aisle or category order per store (as in Pebble Shopping Mode, [06AT](#d-06at)); learning the order automatically is after v1.0. **Use-by tracking** covers multiple batches, optional expiration, use-by and best-before dates, purchase and opening dates, with configurable reminders, a Use Soon filter and Home tile, optional Family Display, ingredient-based recipe filters, Meal Planner prioritization and optional Steward suggestions; deliberate consumed, discarded, donated and frozen actions; optional food-waste history and estimated cost of waste where cost data exists. Date labels are distinguished. FamLogic never certifies food safety or removes stock because a date passed.

Acceptance example (IDEA-127): store two batches with distinct dates, see only the relevant batch in Use Soon, and confirm that passing the date does not decrement stock. Mark a batch discarded and estimate waste only from available cost data.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| What's in, by place (Fridge, Freezer, Cupboard…), with when it was added and its cost over time; barcode lookup from Open Food Facts (free and open), showing the Nutri-Score. | **Keep** |  |
| A question after leaving a shop, and an end-of-day wrap-up for grown-ups. | **Keep** | Nothing changes stock or spending until confirmed ([06AD](#d-06ad)). |

##### Features

- [ ] Stock items, quantities, categories, storage location, optional expiry and purchase history.
- [ ] Compact Add to pantry dropdown with highlighted selections and a separate confirmation action.
- [ ] Shortage suggestions and a purchase review distinct from checking items off.
- [ ] “What can I make?” from recorded stock with compatible quantities and dietary rules, flagging missing ingredients, without AI ([06AD](#d-06ad)). (IDEA-123)
- [ ] Store lists with a manually set aisle or category order ([06AD](#d-06ad)). (IDEA-126)
- [ ] Batches with use-by, best-before, purchase and opening dates; Use Soon filter and tile; consumed, discarded, donated and frozen actions; optional waste history ([06AD](#d-06ad)). (IDEA-127)
- [ ] Product conflict flags from dietary tags on shopping items and pantry filters ([Meals](#area-meals)). (IDEA-125)
- [ ] Shopping lists can be used from the Pebble watch in Shopping Mode ([Shopping Mode](#pebble-shopping)). (IDEA-281)
- [ ] Add a feature…

##### Functions

- [ ] Check a shopping line, select what actually came home, adjust amount and confirm.
- [ ] Reconcile compatible units; leave a review row if a bag cannot be reliably converted to a weight. Make optional receipt or Budget linkage explicit.
- [ ] Combine compatible quantities, flag uncertain units and require confirmation before recording receipt or stock changes.
- [ ] Passing a date only reminds; stock changes only when someone marks the batch used, discarded, donated or frozen. (IDEA-127)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** A pantry adjustment is its own event. Do not infer a purchase amount, publish a private receipt or silently spend a budget when a list item is checked.

##### Build contract

| | |
|---|---|
| Key | `meals.pantry` |
| Records and storage | Stock item by category, dated adjustments, shopping list link; stock batches with dates and dispositions; store aisle order |
| Actions | adjust stock, scan or look up, move to shopping |
| Clients | W A L; I |
| Tiles | `quickadd` (shopping); `pantry.usesoon` |
| Jobs and notifications | Low-stock suggestions |
| When switched off | Follows Meals |
| Slice | [S22](#slices) |
| Checks | QA-PANTRY |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-PANTRY` · not run

- [ ] Retry a purchase after connection loss. One pantry increment appears; private pricing never reaches the shared stock list.
- [ ] Retry a confirmed purchase from an offline client. No second stock increment or charge is created.
- [ ] Store two batches with distinct dates, see only the relevant batch in Use Soon, and confirm that passing the date does not decrement stock. Mark a batch discarded and estimate waste only from available cost data. (IDEA-127)

<a id="area-profiles"></a>
### Profiles

`AREA-PROFILES` · M4 · v1.0 · approved behavior below · [Back to index](#modules)

Keep information about people, pets and contacts available to the right caregiver without granting unrestricted account access.

**Current evidence · `b14168c`:** S: `profiles.go`, `profile_cards.go`, `avatars.go`, `profile.go`; W: `renderProfiles`; A: `Profiles.kt`, `PhotoCrop.kt`. **Status:** observed. **Gap:** avatars are not in the backup archive; caregiver page (06AP) needs checking.

**Related decisions:** [02F](#d-02f) · [06AQ](#d-06aq) · [06AR](#d-06ar) · [06AS](#d-06as)

<a id="d-06ap"></a>
#### 06AP · Personal profiles and caregiver access

Support field-level permissions on profiles, including profiles for people without a FamLogic account. Allow a later account to be linked to the existing profile without recreating its records.

Profile fields include name, preferred name, birthday, photo and pronouns; phone numbers, emails and addresses; family relationships, guardians and emergency contacts; allergies, conditions, medications and care instructions; school, teachers, schedules and transportation; favorite foods, interests, dislikes and comfort items; bedtime routines, dietary restrictions and special instructions; clothing and shoe sizes; authorized identification, insurance and other attachments; and custom fields and sections.

Authorized users can create **Care Cards** for named recipients, choosing exactly which fields, routines, meals and emergency instructions to include. Provide reusable templates for babysitters, relatives, teachers and other caregivers, a recipient-view preview, automatic expiration, immediate revocation and an access log showing when the card was accessed. Disable printing and export by default. Offer a printable version only with explicit permission and warn that previously printed or downloaded copies cannot be remotely revoked.

Acceptance example: a weekend sitter can see a child’s selected allergies, emergency contacts and bedtime routine, but not insurance documents or unshared medical details. The preview matches the sitter’s view, access is logged and the card stops working on expiration or earlier revocation. Linking the child’s future account preserves the existing profile.

**Extended 13 December 2026 (IDEA-142, IDEA-143, [§13](#ideas-review)).** Profile details such as clothing and shoe sizes record when each field was last updated, with optional, opt-out freshness reminders. Each person can have a **gift ideas list** hidden from its subject; the exclusion is enforced across notifications, [Universal Search](#xc-search), shared displays, Home tiles, exports and Steward ([03F](#d-03f)).

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Each person's profile (birthday, allergies, medicines, sleep, likes, sizes, doctor, emergency contacts) is a section of their People note. Everyone sees all profiles; parents change anyone's, older children and grandparents their own. | **Change** | Field-level permissions ([06AP](#d-06ap)); medical fields are `sensitive`. |
| A profile prints or shares as one page for a babysitter. | **Keep** |  |
| A square photo as someone's icon, cropped and made small, with the emoji or initial as fallback. | **Keep** | Photos are included in backups ([05D](#d-05d)). |
| People without the app (a baby, a pet) can be tagged; they never narrow who sees something. | **Keep** | Profiles without accounts, linkable later ([06AP](#d-06ap)). |

#### Features

- [ ] Person cards, interests, sizes, emergency contacts, routines, selected care information, printable sitter view and non-login profiles.
- [ ] Circular photo preview with pan, zoom, rotation and border; maintain one photo revision across mobile and web.
- [ ] Field-level sharing and expiring Care Cards with a recipient preview.
- [ ] Profile birthdays and significant dates feed the Calendar's birthday layer under field permissions ([Calendar](#area-cal)). (IDEA-084)
- [ ] Per-field “last updated” on details such as clothing and shoe sizes, with optional freshness reminders that can be turned off ([06AP](#d-06ap)). (IDEA-142)
- [ ] Gift ideas list per person, hidden from that person everywhere ([06AP](#d-06ap)). (IDEA-143)
- [ ] Add a feature…

#### Functions

- [ ] Select exactly which fields to include in a care handoff and preview as the recipient.
- [ ] Edit a photo from either client, apply orientation once and refresh every thumbnail by revision. Allow an icon instead of a photo.
- [ ] Review exactly which linked details a temporary caregiver will see and warn about saved copies where export is permitted.
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Keep account controls and sensitive care notes separate from ordinary directory fields.

**Built so far (S23 tasks 1 and 2: server, API and web).** A person's profile is a *card* (name, preferred name, pronouns, birthday, icon, colour, and the linked membership if any) with *sections* (contact, family, health, school, likes, routines, sizes, gift ideas, and custom ones). Every card and section is its own record, so each section has its own audience: that is the field-level permission. New sections take a default audience (everyone; health for the person, whoever may change any card, and the writer; gift ideas for everyone except the subject) which the writer can change. Each detail keeps its own last-updated time, which moves only when its value changes. A person with edit-own writes or changes their own card; edit-shared changes anyone's; a card needs no account, and linking one later keeps every section. On the web, Profiles is a card under Groups: a list of people (with "You" and "No account" tags), a card view with each section, how long ago each size changed, a note when a section is sealed or limited, an editor for the basics and for linking an account, and a section editor with a who-can-see choice. **Care Cards (task 3).** Someone with the share grant makes a card for a named recipient: they tick exactly which details to include (from a template such as babysitter, relative or teacher, or from nothing), choose when it expires (up to 90 days) and whether printing is allowed (off by default). They get a link once. The recipient opens it with no account and sees only those details as they are now; the maker can preview exactly that, see when it was opened, and stop it at once. Preset values for the `profiles` area (adults change anyone's; teenagers, older children and grandparents their own; younger children view; friends none) follow the prototype and were approved by Taylor on 22 December 2026. The legacy wiki's broad emergency access is not blanket authorization in the rebuild. A profile reference does not grant access to Health. **Pets (task 4).** A pet is a card with a kind of animal (Dog, cat, hens). It takes the same sections plus identity (breed, colour, microchip, birthday), feeding and vet, and the vet section is sealed like health and shares its default audience. Anyone who can see a pet's card can log care (fed, walked, medicine, groomed, other) with an optional note; the log shows who and when. Logging fed or medicine again soon after the same care asks first (fed within 3 hours, medicine within 6 hours) and names the earlier entry; sending it again with confirm logs it anyway, and a retry of the same save is logged once. A pet can be made a memorial: its details and history stay, and no more care can be logged. **Contacts (task 5).** A contact (the vet, the plumber, a neighbour) is separate from a person's card: a name, organisation, what they are to us, any number of phones, emails and addresses with labels, an emergency flag, a preferred way to reach them, and links to cards such as the pet a vet looks after. It need not be a member. A contact is personal to whoever adds it until they share it with the group or chosen people; a link in a contact never opens a profile for someone who cannot read it. Notes are private to their writer even when the contact is shared, and two people's notes on one contact are never combined. Adding a contact whose name, phone number or email matches one already visible asks first, and only a deliberate confirm adds a second. A vCard file can be read and previewed before anything is added (matches are left unticked), and one contact exports as a vCard, with notes only when the writer asks. **Size reminders (task 6).** Each clothing or shoe size already keeps when it last changed. Once a week the server looks for sizes older than six months and reminds the person the card belongs to (if they have an account) and everyone who may change any card, if they can read the sizes and have not turned the reminder off (Settings, "Remind me when a size on a profile is out of date", on by default). Each person hears about a card at most once every three months, the notice names the card and never the size, and changing the size makes it fresh again. Pets have no sizes. **Dates for the calendar (task 7).** `SignificantDates` returns the birthdays the viewer may already see: people and pets that are not memorials, from cards they can read, and contacts they can read, month and day always and the year only when the card has one. One person who is both a card and a contact appears once. Nothing is copied into the calendar; the Calendar's "Birthdays and anniversaries" layer asks for these at view time, so a date disappears the moment the viewer loses the card. Anniversaries and adoption dates need their own fields and are not modelled yet. A gift list is never visible to its subject, including through counts, search, tiles, displays, exports, notifications or Steward, even when the subject is a Group Admin; only an elevated, audited Server Admin read under [02A](#d-02a) is an exception.

**Photos (task 8).** A person or a pet can have a photo. The device crops it to a square first (drag to move, a slider to zoom, buttons to turn it, a circle showing what will be kept) and keeps a 512 pixel picture, so every client shows exactly the same photo. The picture is uploaded as a profile photo (an image of up to 2 MB) and attached to the card, so whoever may read the card may read the photo; the card's photo revision goes up with each new photo so a client fetches it once. Replacing or removing a photo deletes the old file. Changing a photo needs the same permission as editing the card (a person's own card with edit_own, anyone's with edit_shared), so a younger child cannot change a pet's photo. A card with no photo shows its emoji or first letter on its colour, in the same circle. **Border and contact photos (task 9).** A photo is drawn with a ring in the person's own colour (Proposed: a fixed rule, not a setting, so a photo and the colour tile read as one set; a card with no colour gets a neutral ring). A contact can have a photo the same way (`PUT …/contacts/{contactId}/photo`): the writer of a personal contact changes it with edit_own, anyone else with edit_shared as for any contact, a personal contact's photo is readable only by its writer and a shared contact's by everyone who can read the contact, and replacing or removing deletes the old file. Not built yet: choosing a different border, a contact tile on Home. **Vet visits (task 10).** On a pet's card, "Vet visit" records what happened, optionally which contact is the vet, and optionally one calendar entry for the next appointment (date, optional time, a calendar the person may add to, an optional reminder). The form says what will be made before it is made. The visit goes into the care log once (a retry changes nothing; the log keeps it as an entry that starts "Vet visit", because the log's kinds are fixed); the calendar entry is made once, as the person, so the calendar's own permission applies, and if the calendar refuses the visit is still kept. No cost is recorded and the budget is never needed, so a visit works with Budget switched off; a cost link waits for Budget. Not built yet: a cost on a visit, reminders for vaccinations. **Vaccinations (task 18).** A card (a pet or a person) keeps vaccinations: a name, when it was given, when the next dose is due and a note. Each is its own sealed record, not a section, so a client that does not know about vaccinations neither shows nor changes them, and saving a card or a section never drops one. A vaccination is read by the person, those who may change anyone's card, and whoever wrote it, unless the writer chooses an audience, and is changed by anyone who may change the card. A reminder goes to each person who can read the vaccination, once two weeks before the due date and once when it is overdue; a new due date starts again. The notice names the card and never the vaccine, so nothing sensitive shows on a lock screen. A person can turn the reminders off with the setting "Remind me when a vaccination is due or overdue" (on by default). The daily check runs at 07:00 UTC and a missed one runs once on return. Existing vet lines are left as they are and are not converted. The two-week lead, the daily check and the on-by-default setting are Proposed. **Place time zone and home (S07 task 5).** A saved place may carry the IANA time zone it is in (`timeZone`, empty when unknown) and a person may mark any number of their own personal places as their home (`home`; a shared place cannot be one). Adding a place on the web offers this device's zone and "This is my home". Both fields are optional on the place and on saving it: leaving them out keeps what is stored, an empty zone clears it, so an older client that does not know them never clears them by saving. An unknown zone name is refused. Existing places keep an empty zone and are not a home. **My reminders (task 19).** A person's own settings in a group (the notification modes, quiet hours and preview, and the two profile reminders) are read and changed through one endpoint, `GET /v1/groups/{groupId}/me/settings` with `PUT` and `DELETE` on `…/{key}`, always for the signed-in person's own membership, so nobody reads or changes anyone else's. A setting is listed only when the catalog says it is the person's own to read and change. A value that does not fit the setting's type is refused, and a setting a Group Admin has locked shows as locked and cannot be changed. On the web the two profile reminders are switches under the list of profiles; the notification settings now have a screen (below). **Notifications screen (S07 task 4, 03J).** Under Groups, "Notifications" shows the person's choices for the group in view, names that group in its title and says the choices are for that group alone. It has: how much to hear (All activity, Important only, Silent, Muted, each with one plain line); mute for a while (1 hour, 8 hours, 1 day, 1 week, with Unmute); quiet hours (on or off, from, until, time zone); what a notification shows (everything, who it is from, nothing); and the two profile reminders. It says that urgent notices, such as an SOS, always come through, even muted, silent or in quiet hours, and the server's decision code does exactly that (tested). A setting a Group Admin has fixed shows its value, is disabled and says so. The first time quiet hours are switched on the time zone is set, not left at UTC: to the zone of the person's own home place if they have marked one (Taylor, 21 December: the zone defaults to the member's home location), asking which when their homes are in different zones, and to this device's zone when they have none. A zone the person has already chosen is never replaced. The screen says which zone quiet hours run on. The server refuses a clock time, a time zone or a mute end the delivery code could not read, so a typo never stops someone's notifications. Web only for now; Android lists it once it has the screen.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-140 Care Card for a babysitter: named, expiring Care Cards already cover babysitters ([06AP](#d-06ap)); test preview, selected fields and immediate revocation.

#### Build contract

| | |
|---|---|
| Key | `profiles` |
| Records and storage | Profile card per person (non-sensitive fields plain; allergies, medicines, medical contacts sensitive), caregiver page; per-field last-updated time; gift ideas list (hidden from its subject) |
| Actions | edit own, edit managed (granted), share caregiver page (time-limited link) |
| Clients | W A L; D (caregiver page) |
| Tiles | `profiles` |
| Jobs and notifications | Caregiver link expiry |
| When switched off | Cards kept |
| Slice | [S23](#slices) |
| Checks | QA-PROFILES |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

**Built in S23 task 20 (23 December 2026).** A care card preview, shown to a manager, now includes only the sections that manager may read and says how many it left out; being allowed to share a card is not a right to read every detail on it. The recipient's view and the maker's own preview are unchanged. Guard tests in the policy package now cover the vault, kudos, credentials, webhooks, maintenance and meetings as well.

#### Acceptance · `QA-PROFILES` · not run

- [ ] Share a sitter card. The recipient sees selected information but not private Health history or account controls. Changing an avatar does not distort its aspect ratio.
- [ ] Expire a card. A previously authorized recipient cannot reopen linked care data or learn about other profile fields.
- [ ] Add a gift idea for Robin. Robin, signed in as an adult and Group Admin, finds no trace of it in search, tiles, notifications, exports, a shared display or Steward answers. (IDEA-143)

<a id="area-pets"></a>
#### Pets

`AREA-PETS` · M4 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Profiles](#area-profiles)

Maintain a care record for a pet even though the pet has no account.

**Current evidence · `b14168c`:** S: `profile_cards.go` (a vault note per pet); no registry row; A: `SOON_TILES` → “still being built”. **Status:** partial: notes only, no care schedule or livestock workflow.

**Related decisions:** [06AP](#d-06ap) · [06AR](#d-06ar) · [06AU](#d-06au)

<a id="d-06aq"></a>
##### 06AQ · Pets and animal care

Keep **Pets** simple by default for households with one or more pets. Include **livestock management as an optional advanced feature**. Users need not configure livestock or see herd-management controls to track a pet. Support grouping animals into flocks, herds, litters or shared habitats and recording care for multiple animals at once.

**Profiles:** name, photo, species, breed, sex, identifying features, birth and adoption dates, age, microchip and registration information, weight and growth history, diet and feeding instructions, allergies, medications, conditions, veterinary and emergency contacts, insurance, documents, attachments, custom fields and species-specific details.

**Care:** feeding schedules, portions and last-fed indicators to help avoid double feeding; medication schedules and administration history; vaccination records and expiration reminders; veterinary appointments and visit history; grooming, exercise and enrichment schedules; habitat, enclosure and litter maintenance; care assignments and rotations; food and supply inventory; and individual and combined expenses.

Provide temporary pet sitter Care Cards under 06AP, excluding costs and private records unless deliberately shared. Offer lost-pet cards with selectively disclosed details. Memorial profiles retain history while stopping recurring care activities. Integrate with Calendar, Tasks, Routines, Budget, Pantry, Contacts and Steward.

Acceptance example: a household can see when its dog was last fed without setting up livestock. A household using advanced management can record one feeding for a whole flock without changing the dog’s record. A temporary sitter sees only the selected care information. Moving a pet to a memorial profile stops future care reminders while preserving its history.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Each pet is a note with plain sections, kept with Profiles. | **Keep** | Care schedules and records ([06AQ](#d-06aq)). |

##### Features

- [ ] Food and walk schedule, instructions, vet, medications, vaccination reminders, identifying details and a care log.
- [ ] Optional links to assigned chores, contacts, calendar and costs.
- [ ] Simple pet profiles with optional advanced livestock and group care.
- [ ] Add a feature…

##### Functions

- [ ] Record a vet visit once. Preview a proposed next appointment and expense, then create only the authorized links.
- [ ] Prepare a limited handoff for a pet sitter without exposing the entire household profile or sensitive identifiers.
- [ ] Record shared feeding, link an authorized provider, or memorialize an animal without losing history.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Keep the pet record distinct from the human assignee. Protect identifiers and attachments. A disabled destination module must not prevent saving the visit.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-144 Pet feeding check: last-fed time and portions are already specified ([06AQ](#d-06aq)); show them only to authorized carers and test simultaneous check-offs. IDEA-145 Vet and vaccination reminders: veterinary appointments and vaccination expiry reminders are already part of animal care.

##### Build contract

| | |
|---|---|
| Key | `profiles.pets` |
| Records and storage | Pet profile, care schedule (feeds Tasks), vet records (sensitive) |
| Actions | create, edit, schedule care |
| Clients | W A |
| Tiles | `pets` |
| Jobs and notifications | Care reminders via Tasks |
| When switched off | Kept |
| Slice | [S23](#slices) |
| Checks | QA-PETS |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-PETS` · not run

- [ ] Record a visit with Budget disabled. The visit persists and a user-approved calendar reminder appears once without any financial record.
- [ ] A memorial profile stops future reminders but preserves old care records. A sitter sees only selected instructions.

<a id="area-contacts"></a>
#### Contacts

`AREA-CONTACTS` · M4 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Profiles](#area-profiles)

Maintain useful contact details without requiring everyone in the address book to be a member.

**Current evidence · `b14168c`:** S: `profile_cards.go` (a vault note per contact); no registry row; A: `SOON_TILES`. **Status:** partial: notes only.

**Related decisions:** [06AP](#d-06ap) · [06AQ](#d-06aq) · [06AS](#d-06as)

<a id="d-06ar"></a>
##### 06AR · Contacts and address book

Ship a comprehensive internal address book with selective import and export. Preserve a path to optional CardDAV and continuous synchronization with external address books, but defer those integrations beyond v1.0.

**Contact details:** names, nicknames, photos, multiple phone numbers, email and physical addresses, birthdays and anniversaries, organizations, occupations, job titles, relationships to household members, emergency contact designation, preferred communication methods, notes, attachments and custom fields.

**Management:** support personal and shared address books, field-level sharing, custom groups and categories, favorites, frequently used contacts, duplicate detection and merging, search and filters. Allow selective device contact import, vCard and CSV import/export, QR code contact sharing and optional birthday and anniversary calendar integration.

**Links:** associate contacts with relevant records, including pediatricians with children’s profiles and appointments, veterinarians with animal profiles and medical records, mechanics with vehicles and service history, contractors with home maintenance, teachers with school information and child profiles, babysitters with temporary Care Cards and insurance agents with policies and assets. Link an existing contact to a later FamLogic account without duplicating the contact. Links do not grant access to protected records.

Acceptance example: import only a selected babysitter from a phone, share their work number without private notes and link them to a temporary Care Card. When they later join FamLogic, associate the account with the existing contact without duplicating the entry or extending expired Care Card access.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Each contact is a note with plain sections, kept with Profiles. No phone sync. | **Change** | [06AR](#d-06ar); phone sync was a roadmap idea (CardDAV). |

##### Features

- [ ] Name, organization, relationship, phone, address, email, preferred method, relevant people or assets and optional external address-book sync.
- [ ] Separate private contacts from a shared directory.
- [ ] Selective import, field sharing and account linking without duplicate contacts.
- [ ] **Contact tile:** authorized name and photo with a configurable one-tap call or quick message. (IDEA-027)
- [ ] Add a feature…

##### Functions

- [ ] Link a vet, sitter or contractor to a record. Confirm identity before merging similar names.
- [ ] Preview included fields before exporting. A contact can be referenced without inviting them to sign in.
- [ ] Preview matching fields and distinguish merging a contact from granting permission to its linked records.
- [ ] Check field authorization again when the tile is tapped, before calling or messaging. (IDEA-027)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Device and file imports ship. CardDAV and continuous external sync are deferred. Keep external and local IDs separate. Removing an import source must not erase unrelated manual contacts.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-146 Contact cards linked to things: linked mechanics, contractors and vets are explicit ([06AR](#d-06ar)); following a link must not grant protected record access.

##### Build contract

| | |
|---|---|
| Key | `profiles.contacts` |
| Records and storage | Contact (sensitive personal details, encrypted), groups of contacts |
| Actions | create, edit, share, import vCard, export |
| Clients | W A; I |
| Tiles | `contacts`; `contact.<id>` (call or message) |
| Jobs and notifications | — |
| When switched off | Kept |
| Slice | [S23](#slices) |
| Checks | QA-CONTACTS |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-CONTACTS` · not run

- [ ] Two people share a name. A proposed merge or invitation requires a deliberate choice and does not combine their private notes.
- [ ] A shared provider phone number cannot open a private appointment through search or reverse links.
- [ ] Revoke access to a saved phone number and verify that the shortcut cannot call it. (IDEA-027)

<a id="area-health"></a>
### Health

`AREA-HEALTH` · M5 · v1.0 · approved behavior below · [Back to index](#modules)

Give a person control over their own activity and wellbeing information, one source and metric at a time.

**Current evidence · `b14168c`:** S: `outings` unavailable; `health.go` and `A: Health.kt` are phone health (app version, battery, permissions), not wellness. **Status:** not built.

**Related decisions:** [02F](#d-02f) · [02H](#d-02h) · [06AP](#d-06ap) · [06AT](#d-06at)

<a id="d-06as"></a>
#### 06AS · Health and wellness

**Launch priority, confirmed in 06AT:** Taylor already owns Pebble hardware and Index 01. Prioritize the FamLogic watchapp, FamLogic Face watchface and Index 01 ring in v1.0. Pebble health imports are an explicit exception to the general wearable deferral. Prioritize steps, sleep and heart rate where the watch supports and permits them. Treat Index 01 as a separate gesture and voice integration, not the source of watch measurements. Audit the prior check-in, reminder and SOS paths against current permissions and safety decisions. See 06AT for the full launch scope and freedom to redesign.

**Records:** medical history and conditions, allergies and sensitivities, medications, prescriptions and refill reminders, vaccinations, surgeries and procedures, appointments and visit summaries, laboratory results and attachments, insurance, providers, pharmacies and emergency medical information.

**Manual tracking:** weight, height and other measurements; blood pressure, heart rate, temperature and oxygen saturation; meals, calories, nutrients and hydration; exercise, workouts, steps and distance; sleep duration, quality, bedtimes and wake times; mood, stress and private journals; symptoms with severity, frequency, duration and notes; scheduled, taken, skipped and missed doses; menstrual cycles and related symptoms; and custom metrics and units.

**Coordination:** historical charts and trends, personal goals, Progress Tracker, medication administration history and caregiver coordination to help prevent duplicate doses, printable appointment summaries, selective Care Card sharing, CSV import/export, configurable reminders and links to Calendar, Meals, Tasks and Routines.

**Privacy and safety:** private and encrypted by default. No automatic sharing with relatives, Group Admins or the Family Feed. Offer permissions by category and record, explicitly authorized caregivers for dependents, no sensitive shared-display content by default and local-only Steward processing by default. No automated diagnosis, treatment recommendations or medication adjustments.

**Future scope:** leave room for Health Connect, Apple Health, Garmin, Fitbit, smart scales, blood pressure monitors, other devices and provider imports without making those additional integrations launch requirements.

**Acceptance example:** verify the app and face on physical Pebble hardware. With permission, compare steps, sleep and supported heart-rate readings against the watch data. A repeated sync must not double-count steps; an unavailable sensor must not produce a zero reading. Verify an Index 01 check-in or reminder separately without disclosing health data. A caregiver granted selected records sees no unrelated journal entries.

**Prototype evidence, not a passing test:** at checkout `382e207`, inspect `pebble/app`, `pebble/face`, the Android Pebble bridge and `server/index01.go`. The watchapp reads heart rate for SOS; that alone does not establish routine health synchronization. Test real devices before claiming compatibility.

**Extended 13 December 2026 (IDEA-161, IDEA-163, IDEA-164, [§13](#ideas-review)).** All three keep Health private and encrypted by default, with granular caregiver permissions, restrictive AI processing defaults and no automated diagnosis or treatment advice.

- **Illness episodes (IDEA-161):** named episodes with start, end and resolution history; several observations a day; linked measurements and medication administration records rather than duplicates; configurable symptoms and severity, hydration, appetite, sleep, photos, documents and notes; authorized caregiver collaboration, comparisons with earlier episodes, symptom and measurement timelines, and selective, date-limited printable or exportable visit summaries.
- **Water and sleep check-ins (IDEA-163):** private quick water and sleep entry; a customizable hydration Home tile, serving sizes, metric and US units, personal goals, optional reminders, corrections, trends and Progress Tracker integration; manual bedtime and wake time, interruptions, quality, naps, optional goals, comparisons and reconciliation with supported Pebble imports; Pebble hydration entry and sleep summaries, configurable Index 01 hydration gestures, optional Face hydration progress, Steward voice logging, and offline sync.
- **Appointment preparation (IDEA-164):** private Health notes linked to Calendar appointments. Before: questions, concerns, checklists, relevant illness history, selected measurements and trends, medication and allergy summaries, documents. During: check off questions, add notes and provider instructions, record prescriptions or requested tests for later review. After: save summaries, schedule follow-ups, create authorized tasks and reminders, link results and documents, track outstanding actions. Calendar visibility never grants access to Health notes, reasons or outcomes, which are never copied into shared event details or invitations.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A switch and a note format only; nothing reads the notes. (The prototype's "phone health" is about devices, not people.) | **New in v1.0** | [06AS](#d-06as). Roadmap ideas are in [§11.4](#roadmap-ideas). |

#### Features

- [ ] Opt-in walks, runs, cycling, steps, sleep, meals and macros, water, body measurements, workouts and a separately controlled cycle tracker.
- [ ] Distinguish manually entered, imported and estimated figures. Show source and freshness; do not make clinical judgments.
- [ ] Private manual tracking, caregiver coordination and opt-in Pebble metrics.
- [ ] Optional, explicitly authorized link from selected Health details to dietary tags; the planner sees the restriction, not the diagnosis ([dietary](#dietary)). (IDEA-125)
- [ ] Illness episodes with daily observations, linked measurements and doses, timelines and selective printable visit summaries ([06AS](#d-06as)). (IDEA-161)
- [ ] Quick private water and sleep check-ins with goals, trends, a hydration tile, Pebble and Index 01 entry and Pebble sleep reconciliation ([06AS](#d-06as)). (IDEA-163)
- [ ] Appointment preparation notes before, during and after a visit, linked to a Calendar appointment but never copied into it ([06AS](#d-06as)). (IDEA-164)
- [ ] Add a feature…

#### Functions

- [ ] Connect a supported device only after choosing metrics. Review duplicate imports and pause or disconnect each source.
- [ ] Keep high-accuracy recording deliberate, visible and stoppable. Separate sharing a workout summary from revealing its route.
- [ ] Offer a private calendar or progress link only after showing the exact fields and recipients.
- [ ] Review a reading’s source and sensor availability. Keep dependent care permissions separate from journal access.
- [ ] Link an existing temperature reading and dose to an illness episode instead of re-entering them. (IDEA-161)
- [ ] Reconcile a manually logged night with a Pebble sleep import without counting it twice. (IDEA-163)
- [ ] From appointment notes, create a follow-up reminder that names no Health detail. (IDEA-164)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Private-first. If no safe personal destination exists, do not offer personal logging in the shared area. Honor explicit category, record and caregiver grants under 06AS. The server file health.go describes device status, not proof of a wellness module.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-141 Growth log: height, weight and trends already fit Health ([06AS](#d-06as)) with explicit caregiver grants, not an automatic right for every guardian. IDEA-160 Medicine schedule with “given” ticks: use one administration history for authorized caregivers and test duplicate warnings, including concurrent and offline entries.

#### Build contract

| | |
|---|---|
| Key | `health` |
| Records and storage | Health entries (activity, measurements, conditions, medications) — sensitive, encrypted; caregiver grants; illness episode linking existing observations, measurements and doses; water and sleep entries; appointment preparation notes (all sensitive) |
| Actions | log, view own, share with caregiver (scoped), export |
| Clients | W A; P (steps where supported) |
| Tiles | Private-safe health tile |
| Jobs and notifications | Medication reminders |
| When switched off | Personal data kept, owner read/export/delete only |
| Slice | [S29](#slices) |
| Checks | QA-HEALTH |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

**Built in S29 task 1 (24 December 2026).** A person's own measurements, water and sleep, on the server, API and web (**Proposed**, see docs/decisions). Each entry is kept as a sensitive, private record: only the person who kept it can read, change or delete it, and no role, grant or Group Admin status changes that; this is enforced on the server and tested. A measurement names what was measured (weight, height, blood pressure, heart rate, temperature, oxygen, or any name the person types); the value and unit are kept exactly as typed, so showing them back never changes a number. Water has an amount and unit; sleep has a start, an end, an optional quality from 1 to 5 and a nap mark. An entry can be marked as an estimate. The API accepts only manual and estimated entries; a source from a device is reserved for later. Presets: everyone except friends keeps their own record. Also in this change, the recycle bin shows a Group Admin someone else's deleted record only when they could read it. Not built: medicines, caregiver access, conditions, allergies, vaccinations, illness episodes, appointment preparation, trends, Home tiles, reminders, the Care Card link, export, Android.

**Built in S29 task 2 (24 December 2026).** Medicines and their dose history, on the server, API and web (**Proposed**, see docs/decisions). A person keeps their own medicines: a name, the dose as typed, a note, an optional refill day and stopped day, and an optional minimum time between doses. That time is only ever what the person types: it starts empty, and the app never suggests a dose or a gap. Doses are recorded as taken or skipped at a time. When a dose taken is nearer another dose taken than the gap the person set, the screen warns before recording and offers to log it anyway, and the server returns a warning with the dose; the dose is always kept, because a dose really taken must be on record and an offline entry can arrive after the next one. A skipped dose is not counted as taken. Medicines and doses are private to their maker like every Health record: no role, grant or Group Admin status reads them, and deleting a medicine deletes its history. Not built: refill reminders (their notices will carry no medicine name), caregiver access and giving a dose for someone else (waiting on the owner), scheduled dose times and missed-dose marks, Android.

**Built in S29 task 3 (24 December 2026).** Medicine refill reminders (**Proposed**, see docs/decisions). A person who gave a medicine a refill day is told a week before it and again when it is overdue, once for each refill day, unless they turned the reminders off (the setting `health.refill_reminders`, on by default, shown with the other profile reminders in My notifications). Only the person who keeps the medicine is ever told, and the notice carries the Health area and an opaque reference, never the medicine's name or dose, so nothing about it shows on a lock screen. A medicine marked stopped is skipped, and a new refill day starts the reminders again. A daily check at 07:30 UTC sends them. Not built: caregiver access and giving a dose for someone else, scheduled dose times and missed-dose marks, running-low counts, Android.

**Built in S29 task 4 (24 December 2026).** Allergies and conditions (**Proposed**, see docs/decisions). A person keeps a name, details as typed (such as the reaction to an allergy), a since day and an ended day. They are private to the person like every Health record, and they are not on the emergency card, a Care Card or a profile: the screen says so in plain words and links to Safety and Profiles, where those are changed, so nobody believes an allergy kept here would be seen in an emergency. Vaccinations are not kept a second time; they stay on the profile, and the screen links to it. Not built: putting a selected allergy on a Care Card or the emergency card, illness episodes, appointment preparation, trends, Android.

**Built in S29 task 5 (24 December 2026).** Care grants (**Proposed**, see docs/decisions): a person names carers who may read chosen sections of their health records, read-only and with an optional end day. A person who can end access names and ends their own carers and nobody can override them, a teenager included; for a younger child a Group Admin names and ends carers and the child is told. A carer must be allowed to care, a Group Admin as such reads nothing, and naming, ending and reading go on the audit log. The Health screen has a Who can read tab. Android, Care Card sharing and logging a dose for someone else are not built.

**Built in S29 task 6 (24 December 2026).** Carers recording doses (**Proposed**, see docs/decisions): a person can allow a carer to record that a dose was given. It joins the person's own history and says who gave it, is always kept, and warns when another dose is nearer than the gap the person typed; the app never suggests a dose or a gap. Android is not built.

#### Acceptance · `QA-HEALTH` · not run

- [ ] Import the same activity twice, then turn off its source. One activity remains, no new points arrive, and no family tile reveals the person's route or cycle history.
- [ ] Reconcile two caregivers’ entries for the same scheduled dose without implying a second dose. Unsupported sensors must not produce zeros.
- [ ] Link an existing temperature and dose to an episode, add multiple daily observations, and print selected dates without unrelated private records. Resolving the illness preserves its history and does not duplicate the dose. (IDEA-161)
- [ ] Log hydration offline via a configured Index 01 gesture, sync once and correct the entry. Reconcile a manually logged night with a Pebble import without double-counting sleep or publishing private progress. (IDEA-163)
- [ ] Share an appointment time while keeping preparation questions, provider instructions and results private. Create an authorized follow-up reminder without exposing private Health content through the shared event. (IDEA-164)

<a id="area-budget"></a>
### Budget

`AREA-BUDGET` · M5 · v1.0 · approved behavior below · [Back to index](#modules)

Let someone manage personal finances independently of the household budget, including a teenager with personal access.

**Current evidence · `b14168c`:** S: `ledger` unavailable; `budget.go` covers Bills only (`Budget/Bills.md`); `teen_budget_test.go`; `kids.go` lets teens keep a budget. **Status:** partial: bills only, no transactions, categories or private ledger.

**Related decisions:** [02F](#d-02f) · [02H](#d-02h) · [06AI](#d-06ai) · [06AV](#d-06av)

<a id="d-06au"></a>
#### 06AU · Budget and financial management

**Launch scope:** comprehensive personal and household budgeting through manual entry and file imports. The module must be usable without a bank connection or an external financial subscription. Leave room for optional automatic bank synchronization, investment tracking and external integrations after v1.0. Taylor specifically identified **SimpleFin** and **Plaid** as future candidates, not launch requirements or a provider selection.

**Accounts and transactions:** checking, savings, cash, credit cards, loans, mortgages and other liabilities. Track income, expenses, transfers, category splits, recurring transactions, pending and cleared status, reconciliation, receipt and document attachments, custom categories, subcategories and tags. Import CSV, OFX and QFX with duplicate detection. Offer local receipt scanning and OCR where available; require manual confirmation before creating a transaction from a scan.

**Budgeting:** weekly, monthly and custom periods; planned versus actual spending; category limits; envelope and zero-based budgeting; optional rollover balances; savings goals, sinking funds and emergency funds; spending alerts; income forecasts and cash flow projections.

**Household permissions:** separate personal and shared budgets, individual and joint accounts, expense splitting, reimbursements, allowances and permission-based shared expenses. Allow balance-only sharing without transaction details. Encrypt financial information, including shared records. Use private defaults and restrictive Steward cloud-processing permissions (02F, 02H). Enforce underlying visibility in household totals, reports, exports and Steward analysis.

**Reporting:** income versus expenses, spending trends, category breakdowns, net worth history, debt payoff and savings progress, monthly and annual summaries, and PDF and CSV exports.

**Integrations:** link grocery spending to Meals and Pantry; fuel, repairs and operating costs to Vehicles; repair expenses to Maintenance; veterinary and care costs to Pets; planned and actual travel expenses to Trip Planner; authorized medical expenses to Health; upcoming obligations to Calendar; optional monetary allowances to Rewards; and authorized summaries and analysis to Steward.

**Acceptance example:** without linking a bank, import a statement twice and flag duplicate transactions before posting them again. Confirm a locally scanned receipt before creating its transaction. A member with balance-only access can see the shared balance but cannot recover private purchase details through a report, export or Steward.

**Allowance (added 13 December 2026, IDEA-105).** A recurring allowance is recorded in the child’s personal Budget. An optional parent-set star-to-money conversion is approved by a parent each time and recorded as linked entries in both ledgers, reversed together. No money moves. Existing Budget privacy applies.

<a id="shared-expenses"></a>**Shared expense management (added 13 December 2026: IDEA-182, [Q08](#ideas-review) option C).** Comprehensive cross-household shared expense management inside Budget, not a separate module. Selected participants can create ongoing or temporary arrangements without creating a FamLogic group. Support equal, percentage and custom splits, agreed recurring obligations, selective receipt sharing, balances, full or partial reimbursements, settlement history, balance simplification, Trip Planner summaries, optional Calendar due dates and reminders, statements and exports, and each person's share in their personal Budget. An expense submitted by someone else is a proposal: participants accept, dispute or request corrections; a change to an accepted expense needs renewed agreement. All financial records are encrypted. Neither group administration nor participation grants access to private arrangements, source accounts, unrelated budgets or transaction history. FamLogic tracks money but never moves it.

**Kids' money pots (added 13 December 2026, IDEA-183).** Spend, save and give pots in a child's Budget, with parent-recorded deposits and allowance integration. Records only; no money moves.

**Built in S28 task 1 (Proposed engineering choices):** the personal ledger. Records family `ledger`, all private and sealed, so only the person who made one can read it; a Group Admin who is not the owner gets no account, category, transaction, recycle-bin entry or count, and the `ledger` package never reads Group Admin status. An account has one currency and a kind (checking, savings, cash, credit, loan, mortgage, other); a transaction is a signed whole number of minor units (cents) in its account's currency, at most 10^15 so it stays exact in storage. Balances are worked out when read; the totals are one per currency and are never added across currencies. A transaction takes one category or splits that add up to the amount exactly, or an even split where the odd units go to the earlier parts (`Allocate`, tested over many random cases so nothing is lost). A transfer is two linked transactions between two accounts of the same currency and never moves money; deleting either side deletes both. Editing keeps the account; a transfer is deleted and made again. Categories nest one level and are archived, not deleted. The `ledger` area grants an adult and a teenager a personal ledger (02A), no other preset; Budget is a group tool, off until a Group Admin switches it on, and when it is off the owner can still read and delete what is theirs. Not built: budgets, goals and rollover, imports, bills and subscriptions, allowance and pots, receipts, shared and cross-household ledgers, reports and exports, the balance tile, and Android.

**Built in S28 task 2 (Proposed engineering choices):** budgets and savings goals, private sealed records like the ledger. A budget is for one currency and runs by the month, by the week (Monday to Sunday) or over one custom range of up to 400 days; it holds up to 100 lines, each a category and an amount for the period (an expense limit or expected income), and a parent category's line counts its subcategories. A report for any day shows, for each line, the limit, what carried in, what was spent or received, and what is left (negative when over), plus the totals and what no line covers; transfers and other currencies never count and a split counts in each of its categories. With rollover on (month and week budgets) what an expense line leaves unspent is added to the same line in the next period; an overspend does not carry. A goal is a target in one currency, with an optional deadline; its saved amount is the sum of contributions (a negative one takes money back, never below zero), and its plan spreads what is left across the months up to the deadline, the odd units to the earlier months, so the parts add up exactly. Goals move no money. Not built: balance-only sharing and the private-safe balance tile, spending alerts, cash-flow projections, envelope and zero-based budgeting beyond the limits, debt payoff, and Android.

**Built in S28 task 3 (Proposed engineering choices):** statement imports for one account, by hand and with no bank connection. A CSV, OFX or QFX file (up to 1 MB and 2,000 rows) is read on the person's device, sent only to this server, and parsed there; the preview marks each row new, already there or may already be there, and nothing is stored until the person confirms the rows they want. Amounts are read exactly into whole minor units (minus sign, brackets, a trailing minus, currency signs and grouping are understood; a malformed number leaves the row out with a line number, never the file's text). A CSV whose dates could be month first or day first is not guessed: the preview asks which, and the column choices, decimal mark and delimiter can be changed and the file read again. A statement whose currency differs from the account's is refused; the app never converts. A row is already there when an existing transaction in the account matches its bank id and amount, or its date, amount and payee; the same date and amount alone is only a possibility and starts unticked. Each existing transaction answers at most one row, so two real purchases of the same amount on one day both import. Confirmed rows are created with one change id per row, so sending the same confirmation twice adds nothing twice. Group Admins who are not the owner read nothing, as for the rest of the ledger.

**Built in S28 task 4, first part: bills (Proposed engineering choices; server and API only, the Bills screen follows).** A bill is a private sealed record in the personal ledger, in one currency, with a payee, an optional payment account and category, a reference, an https payment link, notes, an autopay note, a grace period (0 to 60 days) and a due-soon window (1 to 60 days, 5 by default). It holds terms: from each day, an amount (or a variable amount set for each due date) and a schedule (the same repeat rules as the calendar, or a single date). Changing the amount or schedule starts new terms on the chosen day, so earlier months keep what they had. Each due date is named by its day and carries its own payments; there is no rolling paid flag. A payment is money noted toward one due date, in full or in part: against an existing expense in the bill's currency (one transaction pays one bill once, and never more than its amount), with a new ledger entry added from it, or by hand. It cannot exceed what is left when the amount is known. Status is upcoming, due soon, due today, in grace, overdue, partially paid, scheduled, paid, skipped or disputed. Autopay and a scheduled payment never count as paid; only recorded payments do, and a partial payment past its grace is shown as partly paid and overdue. Skipping a due date takes no payments until cleared. The list suggests up to three unlinked expenses near the due date whose amount is exactly what is left or what was expected; nothing is linked until the person chooses. Nothing here pays or moves money. Group Admins who are not the owner read nothing, as for the rest of the ledger.

**Built in S21 task 20 and S17 task 25: Board put-back and calendar views (Proposed).** A notice that was taken down stays in the recycle bin for 30 days. Its author, or a Group Admin, sees it under "Taken down in the last 30 days" on the board and can put it back; nobody else sees the list. Posting a notice has a "Send a notification" switch, on by default: the other people who can read the board are told, with the notice's title or first words, and never the author or someone who cannot read it. The Calendar has three-day and work-week views as well as month, week, day and agenda; the work week runs Monday to Friday. Android follows these in its own thread.

**Built in S28 task 4b: the Bills screen (Proposed).** A Bills tab in Budget shows what is due and coming up with its status (coming up, due soon, due today, just past due, overdue, part paid, scheduled, disputed), the month's expected and paid amounts per currency, and the settled due dates below. A person pays toward one due date in whole or in part, optionally also adding it as an expense, or uses a matching expense; skips, disputes or marks a date scheduled; removes a payment; and adds, changes (earlier months keep what they had) or deletes a bill. Paid automatically is only a note. This is the personal ledger; the family's shared bills follow.

**Built in S28 task 4c: the family's shared bills (Proposed).** The Bills tab has two parts, Mine and The family's. The family's bills are their own permission area, Family bills: sealed records of bills, the payments noted against them and their per-date notes, and nothing else; no account or transaction is ever stored there or reachable from it. Adults see, add, change and note payments, and delete what they added; a Group Admin can delete any; teenagers and older children see nothing until a Group Admin changes the area's permissions. A family bill is noted by hand: it never links or adds an expense in anyone's own ledger, and the personal ledger and the family's bills never show in each other. Linked chores per bill, subscriptions and cross-household shared expenses are still to come.

**Built in S28 task 5: Subscriptions (Proposed).** The Subscriptions tab in Budget, personal and the family's. Each subscription has a cycle (weekly, monthly, quarterly, yearly), the price of one cycle, a renewal date, an optional trial end and cancel-by date, a cancellation link (https only) and notes, a kind label, a status (Keep, Review later, Plan to cancel, Cancelled), review reminders (none, monthly, quarterly, yearly) and a price history that grows when the price changes. The yearly cost is exact; the monthly cost is that divided by twelve and rounded to the nearest minor unit, for comparing only. Totals and the yearly savings of those planned to cancel are per currency and never add across currencies. Flags mark a trial ending soon, a cancel-by date soon, a renewal soon, a review that is due and a possible overlap. A status records what the person did or means to do and never contacts the provider. Reminder notifications for trials and renewals, linked chores per bill, forecasts and the optional Steward review are still to come.

**Built in S28 task 6: subscription reminders (Proposed).** A daily sweep at 07:00 UTC tells a person three days ahead when a trial is ending, a cancel-by day is close or a subscription renews (weekly renewals are left out), and when a review is due. Each person is told once for each date, so a changed date is told again; a cancelled subscription never reminds. The sweep reads each person's subscriptions as that person, so it reaches only their own ledger and the family's subscriptions if the Family bills area reaches them, and the notice says only what kind of thing it is, never the name, provider or price. Anyone can mute Budget or set quiet hours in My notifications. Linked chores per bill, forecasts and the optional Steward review are still to come.

**Built in S28 task 7: chores for bills (Proposed).** A bill can ask for a chore 1, 3, 7 or 14 days before each due date; it is off by default. The daily sweep makes one task for each due date, titled "Pay <bill name>" and due at 09:00 UTC on the day, acting as the person who made the bill. Paying the date in full or skipping it closes the chore, right away or at the next sweep; a part payment leaves it open. Finishing the chore never marks the bill paid: payment is only ever noted on the bill. A personal bill's chore is private to its owner and cannot name people. A family bill's chore goes to the people it names who still belong to the group and can see the family's bills. The title holds the name and no amount. Review record `S28-T7-2026-12-24`.

**Built in S28 task 8: forecasts (Proposed).** A Forecast tab in Budget, for a person's own bills and subscriptions and for the family's. It looks 30, 60, 90 or 180 days ahead (60 by default) over bills still to pay and subscriptions about to renew, and sets them against the cash accounts (checking, savings and cash) today. For each currency it shows what falls due, how much of that is an estimate, the cash on hand and what is left or short. For each account with bills assigned it shows today's balance, the lowest point and its day, and the balance at the end if every bill is paid on its day. What falls due is also grouped by pay period (a week, a fortnight or a calendar month, since FamLogic keeps no pay schedule). It warns when what falls due is more than the cash on hand and when an account would go below zero. A past-due bill counts as due today; a bill with no amount yet is estimated from the average of its last six settled due dates and marked as an estimate. Nothing guesses income, nothing is stored, and nothing moves money. Each currency stands alone. The family's forecast has no accounts and shows what falls due only. Dashboard tiles, a stored pay schedule and expected income are not built yet. Review record `S28-T8-2026-12-24`.

**Built in S28 task 9: Budget tiles on Home (Proposed).** Three tiles a person can add to their own Home: Bills coming up (the next bills due in 30 days, with a past-due bill marked as past due and an estimate marked as one), This month's bills (what has been paid of what is expected, skipped bills left out) and Balances (the total of the accounts). Each shows one line per currency and never adds across currencies, and each opens Budget. They read the person's own ledger, so a shared screen, or anyone who is not a party to that ledger, is refused by the server and the tile shows only its refusal line. The family's bills are not on these tiles. Review record `S28-T9-2026-12-24`.

**Built in S28 task 10: the pay schedule (Proposed).** A person can note pay they expect, by hand: a name, an amount, how often (once, every week, every two weeks or every month), the next pay day and optionally the account it goes into, up to ten. It is a record in their own private ledger, used only in their own forecast and never in the family's, and the family's bills hold none. In the forecast the pay is added to what is left for its currency and moves the account's balance on its day; on one day the bills are taken first, so a shortfall is not hidden by pay that may come later. With no pay schedule nothing changes. FamLogic reads no bank and guesses no income; sharing a pay schedule is not offered. Review record `S28-T10-2026-12-24`.

Acceptance example (IDEA-182): a co-parent submits a proposed school expense with a selected receipt. It is not counted as an accepted debt before agreement. After acceptance a partial reimbursement reduces the outstanding amount; a later edit requires renewed agreement. The other household can see the shared statement but not the source account. No funds move.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Only Bills is built; the rest shows "coming soon". | **Change** | [06AU](#d-06au). |
| Each person can keep a private budget of their own; teens by default; an admin in Admin Mode reaches a child's. | **Change** | Personal spaces ([§5](#s5)); [02A](#d-02a). |

#### Features

- [ ] Personal and separately authorized group ledgers, categories, income and expenses, recurring bills, grocery costs, savings, debts, payoff scenarios, receipts and import review.
- [ ] A summary specifies the ledger, time range, currency and whether amounts are planned or posted.
- [ ] Personal and household budgeting, statement imports and balance-only sharing.
- [ ] Recurring allowance in a child's personal Budget, with optional parent-approved star conversion as linked entries in both ledgers ([06AU](#d-06au)). (IDEA-105)
- [ ] Cross-household shared expense arrangements with splits, proposals to accept or dispute, reimbursements, settlement history, statements and exports ([shared expenses](#shared-expenses)). (IDEA-182)
- [ ] Kids' spend, save and give pots with parent-recorded deposits ([06AU](#d-06au)). (IDEA-183)
- [ ] Add a feature…

#### Functions

- [ ] Choose the ledger before showing transactions. Enter an amount, currency, date and optional category. Ask before using a group ledger.
- [ ] Preview duplicates in an import and allow correction. Link an approved expense to a vehicle or purchase through a reference, not a second charge.
- [ ] Keep debt scenarios separate from posted payments and state assumptions plainly.
- [ ] Review duplicate candidates across CSV, OFX, QFX and confirmed receipts before posting to the selected account.
- [ ] Submit an expense to an arrangement; it stays a proposal until the other participants accept it. (IDEA-182)
- [ ] Record a partial reimbursement and see the outstanding amount fall once. (IDEA-182)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Propose integer minor units with currency metadata and explicit precision rules. No cross-currency sum without a stated conversion method. A permission change must never roll private numbers into household totals. Catalog availability and Bills code disagree; verify each capability. A shared arrangement exposes only what its participants deliberately share: never source accounts, unrelated budgets or transaction history, whatever anyone's admin role.

#### Build contract

| | |
|---|---|
| Key | `ledger` |
| Records and storage | Account, transaction (minor units + currency), category, budget, receipt — sensitive, encrypted; shared expense arrangement (participants across households, splits, proposals, settlements; sensitive); money pots |
| Actions | create personal/shared transaction, categorise, set budget, share household ledger, export |
| Clients | W A; I |
| Tiles | Private-safe balance tile |
| Jobs and notifications | Budget period rollover |
| When switched off | Owner read/export/delete only |
| Slice | [S28](#slices) |
| Checks | QA-BUDGET, FLOW-02 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-BUDGET` · not run

- [ ] A teenager records a private expense. An ordinary or Group Admin session reveals neither amount nor existence through dashboards, CSV, counts, search or voice and cannot export raw backups. Test the distinct audited 02A path separately.
- [ ] Try to infer purchase details through a balance-only view, export or Steward summary. None may be disclosed.
- [ ] A co-parent submits a proposed school expense with a selected receipt. It is not counted as an accepted debt before agreement. After acceptance a partial reimbursement reduces the outstanding amount; a later edit requires renewed agreement. The other household can see the shared statement but not the source account. No funds move. (IDEA-182)

<a id="area-bills"></a>
#### Bills and Subscriptions

`AREA-BILLS` · M5 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Budget](#area-budget)

Separate an obligation from whether a specific installment has been paid.

**Current evidence · `b14168c`:** S: `budget.go`, `/api/budget/*` (4 routes), `steward_parity.go` (Steward acts on bills as the asker); W: `renderBills`; A: `Bills.kt`. **Status:** observed, though the parent `ledger` module is marked unavailable.

**Related decisions:** [06P](#d-06p) · [06AU](#d-06au)

<a id="d-06av"></a>
##### 06AV · Bills and recurring financial obligations

Provide **Bills** and **Subscriptions** as dedicated sections within Budget. Track and coordinate payments; v1.0 must not initiate payments or move money. Apply Budget privacy and permissions (06AU).

**Bill setup:** payee and contact details, fixed or variable amounts, custom recurring schedules, due dates, grace periods, autopay designation, payment account, budget category, account or reference numbers, payment portal links, statements, invoices, attachments and individual or shared responsibility.

**Payment history and reconciliation:** track each occurrence as Upcoming, Due soon (configurable window), Due today, Overdue, Partially paid, Scheduled, Paid, Skipped or Disputed. A scheduled payment is not a completed payment. Autopay alone never marks a bill paid; require confirmation or a verified matching transaction. Suggest matching imported transactions to avoid double counting. Let the user link an existing transaction, confirm creation of a new ledger entry, record payment without a transaction or record a partial payment. Keep outstanding balances visible. Close the paid occurrence’s reminder without affecting future occurrences.

**Subscriptions:** track monthly and annual subscriptions, trial expirations, renewal and cancellation deadlines, price history, monthly and annualized cost comparisons, and cancellation instructions and links. Flag potentially redundant subscriptions and offer optional Steward reviews.

**Forecasts:** include an upcoming payment calendar, projected account balances, obligations by pay period, configurable advance reminders, variable bill estimates from payment history, and warnings when projected obligations exceed recorded available funds. Offer dashboard tiles for upcoming bills, outstanding balances and monthly totals.

**Acceptance example:** a recurring utility bill marked for autopay remains unpaid until confirmed or matched. An imported partial payment reduces the outstanding balance once. Linking the remaining payment closes only that occurrence’s reminder without duplicating an expense or initiating a transfer.

**Extended 13 December 2026 (IDEA-180, IDEA-181, [§13](#ideas-review)).** **Bill responsibility through Chores:** generate a linked task or recurring chore for each applicable bill occurrence, for individual or shared responsibility, with due dates, configurable advance and autopay-verification reminders, permission-checked links to Budget and an optional payment portal shortcut. The reminder closes on confirmed payment. Completing the task never marks the bill paid; payment confirmation is separate, and FamLogic never initiates payments. **Subscription review:** monthly and annualized costs, monthly, quarterly or annual review reminders, renewal and trial alerts, price history, possible redundancy flags, authorized personal and household comparisons, cancellation guidance and links, Keep, Review later, Plan to cancel and Cancelled states, and projected savings. Optional Steward analysis; no AI or bank connection is required. A status change records the person's action only and never cancels an outside service.

Acceptance examples: complete the chore and verify the bill remains outstanding; confirm payment separately and close only this occurrence’s reminder without revealing private financial details (IDEA-180). Review a trial and potential savings without AI or bank access; marking it cancelled records the change without contacting the provider (IDEA-181).

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A bill is one line in `Budget/Bills.md` ("Rent: $1200.00, day 1, monthly, paid 2026-12"). Monthly bills are ticked paid for the month; what's due soon, overdue and the month's total show. Other repeats are left alone. | **Change** | Occurrences with statuses, any schedule, and Subscriptions ([06AV](#d-06av)). |
| Grown-ups only; any grown-up adds, changes or ticks one paid; deleting is for whoever added it. | **Keep** | Under Budget permissions ([06AU](#d-06au)). |
| FamLogic never pays anything. | **Keep** | [06AV](#d-06av). |

##### Features

- [ ] Recurring and one-off schedules, due soon and overdue views, per-period totals, reminders and optional calendar layer.
- [ ] Preserve prior months when editing amount or cadence.
- [ ] Subscriptions, partial payments, statement matching and cash flow forecasts.
- [ ] A linked task or chore per bill occurrence for the person responsible, with due date, autopay-check reminder and portal shortcut ([06AV](#d-06av)). (IDEA-180)
- [ ] Subscription review with annualized cost, review reminders, trial and renewal alerts, redundancy flags, review states and projected savings ([06AV](#d-06av)). (IDEA-181)
- [ ] Add a feature…

##### Functions

- [ ] Reconcile the current installment with an existing transaction, a confirmed new entry or a status-only update. Support corrections and partial payments. Never initiate payment.
- [ ] Preview how month-end dates and skipped occurrences resolve. Share a redacted due reminder only when explicitly selected.
- [ ] Offer a verified match, confirmed ledger entry or status-only payment; never initiate a transfer.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Use bill ID plus occurrence key, not a single rolling paid flag. Default reminders to the same audience. Marking something paid is a tracking action, not a transfer of funds.

##### Build contract

| | |
|---|---|
| Key | `ledger.bills` |
| Records and storage | Bill or subscription (amount, cadence, due), payment record (sensitive) |
| Actions | create, mark paid (records only; no money movement), remind |
| Clients | W A; I |
| Tiles | Next bill (private-safe) |
| Jobs and notifications | Due reminders |
| When switched off | Follows Budget |
| Slice | [S28](#slices) |
| Checks | QA-BILLS |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-BILLS` · not run

- [ ] Mark a bill paid in one month and navigate forward and back. Next month is still outstanding and the original mark remains. A calendar viewer without ledger rights sees no amount.
- [ ] Autopay and a scheduled date alone do not close the bill. A partial payment leaves the remaining amount due.
- [ ] Complete the bill chore and verify the bill remains outstanding. Confirm payment separately and close only this occurrence’s reminder without revealing private financial details. (IDEA-180)
- [ ] Review a trial and potential savings without AI or bank access. Marking it cancelled records the change without contacting the provider. (IDEA-181)

<a id="area-maint"></a>
### Maintenance

`AREA-MAINT` · M5 · v1.0 · approved behavior below · [Back to index](#modules)

Bring all things the group looks after into one workspace while preserving specialist records.

**Current evidence · `b14168c`:** S: `maintenance.go` (assets), `upkeep_log.go`, `steward_upkeep.go`, `/api/maintenance`, `/api/assets`; W: `renderMaintenance`; A: `Maintenance.kt`. **Status:** observed.

**Related decisions:** [06AF](#d-06af) · [06AG](#d-06ag) · [06AH](#d-06ah) · [06AI](#d-06ai)

<a id="d-06ae"></a>
#### 06AE · Maintenance

Link service history, tasks, costs and receipts to the asset. Apply the narrower access rules to details and totals so summaries cannot reveal hidden expenses.

Acceptance example: A member allowed to see a vehicle but not a linked repair expense cannot infer that expense from the vehicle total or open its receipt.

<a id="asset-documents"></a>**Document library (added 13 December 2026, IDEA-201).** A searchable asset document library with PDFs, photos, scans, web links, categories, descriptions and tags, [Universal Search](#xc-search), in-app previews, optional local OCR where available (full-document OCR is not a launch requirement), optional offline access, and links to several assets without duplicate files. An asset's QR code opens it subject to normal sign-in and permissions.

Acceptance example: link a manual to two assets, find it by tag and preview it. Scanning a QR code does not grant an unauthorized person access to either the asset or a restricted receipt.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Everything looked after is an asset: a home, a vehicle (or RV, boat, trailer) or anything else, each with a service history table (date, what, cost). | **Keep** |  |
| Upkeep that comes round again is a chore, made once per job and marked with its asset, so nothing shows twice. | **Keep** |  |
| One page gathers the assets, what's coming up and what's been spent. | **Keep** | Totals respect narrower access ([06AE](#d-06ae)). |

#### Features

- [ ] All assets, due next, overdue, cost history, service records, manuals and links to work. Filter by place, vehicle or custom type.
- [ ] Distinguish a planned interval from a finished service and a cost estimate from an actual expense.
- [ ] One service history per source asset and restricted cost summaries.
- [ ] Asset document library: manuals, receipts, scans and links, tagged, searchable, previewable, linkable to several assets, with QR codes that still require permission ([document library](#asset-documents)). (IDEA-201)
- [ ] Add a feature…

#### Functions

- [ ] Select an asset, review what changed, log service and optionally schedule the next action.
- [ ] Trace every generated task or reminder to its source. Disable an area without deleting its records or silently publishing them elsewhere.
- [ ] Check both the asset and each linked record before showing a total or export.
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Built so far (S27 task 1: server, API and web).** An asset (home, vehicle, appliance or other) has a name, a place, an optional parent, custom details (data only, never credentials), and its own meters (an odometer in km or mi, engine hours in h); a car is counted by distance and a generator by hours, and a reading keeps the unit it was recorded in. A rule plans a job by days, by distance or hours, or both, whichever comes first, and shows as due soon inside its lead time (a week, or 5 percent of the interval, Proposed). A meter reading lower than the last is refused unless it is marked as a baseline (a replaced or corrected meter), which adds no use. A service is planned or done, may carry a meter reading (which is also the meter's reading, so there is one history) and a cost. Costs are their own permission area, `maintenance_costs`: without it the history stays and no amount, total or chart shows, and asking to record a cost is refused rather than dropped. Estimates are never counted as spending. Due status is worked out in one place from the rules, the last done service of each rule and the readings; nothing stores a copy. Renaming, moving or archiving an asset never touches its history, which refers to the asset by id. A daily job (06:00 UTC, run once if the server was down) makes the reminder tasks, as the member who planned the job and for the people it names, one per rule and due occurrence, keyed so running it again, or editing a rule, never makes a second one; a rule switched off makes none and cancels nothing. Preset values for the new `maintenance` and `maintenance_costs` areas are Proposed: adults look after assets and see and record costs; everyone else views assets and sees no amounts. On the web, Maintenance is a card under Groups. **Home care (task 3).** A home asset lists what a home can have (furnace, alarms, gutters, water heater, dryer, extinguisher, air conditioning, chimney, septic tank, lawn). Ticking one plans its upkeep once, each job as its own rule with a starting interval the family can change, and ticking it again never makes a second series; unticking stops new reminders and keeps the history, any outstanding task, and every rule made by hand. The starting list and intervals are Proposed. **Collection days (task 9).** A home keeps trash, recycling and garden-waste days. Adding one makes a repeating all-day entry on a calendar the person chooses, every 1 to 8 weeks on the weekday of the next collection date (so a fortnightly day stays on the right fortnight), with an optional reminder (Proposed choices: none, 6 pm the evening before, noon the day before; the web offers the evening before first). The calendar owns the entry afterwards, so a holiday week is skipped there with the calendar's own exception and the reminder is the calendar's. Stopping a collection day takes its calendar entry off and keeps the record, marked retired. Adding one needs both the right to maintain the home and the right to add to that calendar, and a refused request makes no entry. **Warranties and removing a fill-up (task 10).** Something that expires can also be a warranty or a service contract, with the same reminder, responsible person and renewal history as insurance. A fill-up can be removed (it goes to the recycle bin and economy is worked out again without it); the meter reading it added stays in the history, because readings are never taken back. **QR codes (task 11).** Every asset has a QR code with a printable label (its name and the code). The code holds only a link, `/#/groups/maintenance?group=…&asset=…`, so it carries no access: a person who scans it signs in as usual, the app opens that group and asset, and the server shows only what their permissions allow. An asset they may not see is reported as not available to them, never as missing or forbidden. **Schedule changes with effective dates (task 12).** Changing a job's schedule (how often, by days or use) names the date it starts, today or later. The old schedule keeps counting and reminding until the day before; a new rule takes over on that date and counts from it, as its own series (a rule by use counts from the meter's reading when the change is made, Proposed). Past services stay with the old rule, reminder tasks already made are never touched or cancelled (cancelling one stays the person's own choice in Tasks), and a home feature's planned-once marker moves to the new rule, so ticking it again never makes a second series. A change to a schedule that has already ended or is switched off is refused. **What is due across assets.** `GET /v1/groups/{groupId}/maintenance/due` returns the due soon and overdue jobs across every asset the reader can see, overdue first, then by date, then by use, each with the asset's name, so a Home tile needs one request. It reads the same records as an asset's own detail. Not built yet: suggestions that offer a bin-day chore from the entry, moving a collection day (stop it and add a new one), suggestions for renters, the document library, and Android.

**Documents (S27 task 5).** An asset keeps manuals, warranties, receipts, photos, scans and web links. A file is uploaded to the group first and attached to the document by the person who uploaded it; a web address must start with http:// or https://, and a script address is refused. One document can serve several assets without a second copy (adding it to another asset twice does nothing). Search looks at the title, tags, kind and notes. A receipt is kept with the costs, so only someone who may see maintenance costs can see or search it; every other document follows who may read the asset. If a file cannot be attached the document is not kept. Removing a document moves it to the recycle bin and it can be restored; removing a receipt needs the cost permission. The file sweep (hourly) deletes any stored file whose record is gone for good, whether from emptying the bin or the retention purge, so no module has to remember to delete its files. **Driver card and glovebox sheet (task 7).** A vehicle keeps a card of lines (make and model, plate, VIN, insurer, roadside number, emergency contact, tyre pressures, or anything else), each with a label and a value. A line is on the offline driver card and on the printable glovebox sheet only where someone ticks it, so a line marked private (the VIN) is never shown by accident. Access is its own permission area, `vehicle_card`, separate from driving and from maintenance, and the lines are stored sealed. A person who may not see the card gets no card and no hint of its lines. The web shows the card on a vehicle, edits it, and prints only the sheet lines. The Android offline copy uses the lines marked on the card. The `vehicle_card` preset values are Proposed: adults keep the card; teenagers (who may drive) and grandparents view it; younger children and friends see nothing. **Fuel and mileage (task 8).** A vehicle keeps fill-ups: date, quantity in litres, US gallons or UK gallons (kept as entered), price and currency, a full or partial fill, notes and an optional meter reading. A fill-up reading joins the vehicle's one meter history when the person may add readings, so fuel and maintenance never keep two odometers, and a reading lower than the last is refused. Economy is worked out only from one full fill with a reading to the next, counting every fill between them once, converted to litres, and distance in kilometres (miles are converted) or hours; with too little history the screen says what is missing and shows no figure, never a zero. The web also shows miles per US gallon. Fuel is its own permission area, `fuel`, so a fill-up price is never shown to someone who may not see fuel; its preset values are Proposed: adults log and correct; teenagers log and edit their own; older children and grandparents view; younger children and friends see nothing. Not built yet: the Budget expense link (Budget is not built), logging a trip detected by Car mode, editing or removing a fill-up, a tile bound to one vehicle, and the QR code and offline driver card, warranties with end dates, and several properties. **Several homes (task 14).** A family can keep any number of homes (an asset of kind home); any other asset can say which home it is at, when it is added, and the list and the asset's page name it ("at Cedar house"). Home care and collection days already belong to one home. No asset has to be tied to a home. **Changing an asset and the document library (tasks 16 and 17).** An asset's name, place and home can be changed on the web; moving it to another home never touches its history, schedules or documents (they refer to it by id). The document library lists every document across all assets, searchable by title, tag, kind and notes, and names the assets each one serves; it follows the same rules as a single asset's documents, so a receipt appears only to someone who may see maintenance costs. **Archiving (task 18).** An asset can be archived from its Change dialog: it leaves the list, and its history, schedules, documents and costs stay. An Archived line on the list brings it back. Not built: Android. **Seasonal jobs (task 19).** A service rule can carry a yearly range (two month-days, both inclusive, for example 1 October to 30 November; it may cross the new year, as 1 November to 28 February does, and 29 February is allowed), the same range seasonal chores use. It is off by default and existing rules are unchanged. Out of season the job is quiet: it is not called soon or overdue and no reminder task is made, the way an out-of-season chore makes nothing. A job that falls due out of season is due on the first day of the next season, so it is never overdue before then, and its reminder is made once for that date. A schedule change keeps the rule's season unless a new one is given, and sending both ends empty clears it. The web asks for both ends or neither. Proposed (coordinator's pick, not yet Taylor's).

**Rules and implementation notes.** Aggregate authorized projections from source records instead of maintaining parallel Home, Vehicles and Maintenance copies. Permission to see an asset does not grant access to private costs or linked receipts.

#### Build contract

| | |
|---|---|
| Key | `maintenance` |
| Records and storage | Asset (home, vehicle, appliance, other), service rule, service log, linked task; asset documents (one file, many asset links; receipts follow Budget privacy) |
| Actions | create asset, log service, set rule, generate reminder task |
| Clients | W A; I |
| Tiles | `maintenance` |
| Jobs and notifications | Rule evaluation → reminder tasks (keyed) |
| When switched off | Reminders paused, history kept |
| Slice | [S27](#slices) |
| Checks | QA-MAINT, FLOW-03 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-MAINT` · not run

- [ ] One service appears under both its vehicle and Maintenance, but is counted once. Removing cost access also removes costs in charts, exports and Steward summaries.
- [ ] Remove ledger access while retaining the service history. No hidden cost survives in totals, tiles or export.
- [ ] Link a manual to two assets, locate it by tag and preview it. Scanning a QR code does not grant an unauthorized person access to either the asset or a restricted receipt. (IDEA-201)

<a id="area-house"></a>
#### Home care

`AREA-HOUSE` · M5 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Maintenance](#area-maint)

Track the property and its upkeep, not dashboard layout.

**Current evidence · `b14168c`:** S: `homecare.go`, `/api/home*`; W: `renderHomeCare`; A: `HomeCare.kt`; wiki `Home-care.md`. **Status:** observed.

**Related decisions:** [06H](#d-06h) · [06W](#d-06w) · [06AE](#d-06ae)

<a id="d-06af"></a>
##### 06AF · Home care

Generate work from schedules. Apply edits to future occurrences by default. On disable, stop new work, retain history and ask before canceling outstanding tasks.

Acceptance example: Disabling a filter replacement schedule stops new tasks, preserves past service records and asks before canceling an outstanding task.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Tick what the home has (furnace, smoke alarms, gutters, lawn…) and the trash day; the matching chores and bin days on the calendar are kept up by themselves. Each chore's history is the log. | **Keep** |  |
| Unticking something retires its chores. | **Change** | Stop new work, keep history and ask before cancelling what's outstanding ([06AF](#d-06af)). |

##### Features

- [ ] Multiple properties, features and equipment, seasonal jobs, customizable service intervals, trash and recycling days and completion history.
- [ ] Suggestions based on what the home actually has, for owners and renters alike.
- [ ] Property service schedules with effective dates and separate open work.
- [ ] Warranties, manuals and receipts for what the home has, through the asset warranty and document library ([06AH](#d-06ah), [document library](#asset-documents)). (IDEA-200, IDEA-201)
- [ ] Add a feature…

##### Functions

- [ ] Enable a filter change or recurring bin day. Review the proposed chore and calendar entry.
- [ ] Apply schedule changes prospectively. Ask before canceling outstanding generated work. Preserve past completions and independently created tasks.
- [ ] Apply changes prospectively and ask before canceling existing obligations.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Use a durable automation source key per property, rule and target. Keep location/fence bindings optional; a property address does not entitle a user to track residents.

##### Build contract

| | |
|---|---|
| Key | `maintenance.home` |
| Records and storage | Home profile (features), recurring upkeep rules, trash day |
| Actions | tick features, set schedules |
| Clients | W A |
| Tiles | `homestead` |
| Jobs and notifications | Upkeep reminders |
| When switched off | Kept |
| Slice | [S27](#slices) |
| Checks | QA-HOUSE |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-HOUSE` · not run

- [ ] Save the same collection schedule repeatedly. Only one future series exists per intended destination. Disable it and confirm an unrelated manual event survives.
- [ ] Change a filter interval while a job is outstanding. No completed history or unrelated chore is rewritten.

<a id="area-veh"></a>
#### Vehicles

`AREA-VEH` · M5 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Maintenance](#area-maint)

Manage cars, boats, RVs, trailers or other equipment without assuming every asset has the same meters.

**Current evidence · `b14168c`:** S: `vehicles.go`, `/api/vehicles` (10 routes); A: `Vehicles.kt`; W calls it. **Status:** observed.

**Related decisions:** [06AE](#d-06ae) · [06AI](#d-06ai) · [06AU](#d-06au)

<a id="d-06ag"></a>
##### 06AG · Vehicles

Support customizable vehicles and equipment, distance or engine-hour meters, service history and date-, distance- or hour-based reminders.

Acceptance example: A car can have a distance-based service reminder while a generator uses engine hours and both retain their service histories.

**Extended 13 December 2026 (IDEA-203, IDEA-206).** **Vehicle documents and renewals:** registration, insurance, inspections, title, purchase and financing records, roadside assistance, warranties, service contracts and custom documents, with expiry dates, configurable advance reminders that show restricted details only to those allowed, renewal schedules, Calendar entries, assigned responsibility, expected Budget expenses, renewal history and replacement documents. A configurable offline card for authorized drivers (make, model and year, plate, VIN, insurer, roadside and emergency contacts) is available, including in [Car mode](#area-launch) while parked. Sensitive information is encrypted, and access is controlled separately from driving or maintenance permission. **Glovebox sheet:** a printable per-vehicle sheet (for example insurance, roadside number, tyre pressures) with field-by-field selection and print preview; sensitive fields are left out unless chosen.

Acceptance example (IDEA-203): an authorized driver opens approved card fields offline while parked and sees a renewal reminder without gaining access to financing or ownership records. Renewal history is kept when a document is replaced.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Each vehicle with its details, fuel log and service history; jobs that come round again ("oil every 6 months") become chores; ticking the chore adds to the service history. | **Keep** |  |
| Time-based upkeep only. | **Change** | Distance- and engine-hour reminders ([06AG](#d-06ag)). |

##### Features

- [ ] Identity, units, dated meter readings, maintenance history, service due by date or use, costs, optional documents and preferred order.
- [ ] A vehicle-specific entry point to Fuel & Mileage and relevant service reminders.
- [ ] Shared vehicle service history and distinct operational and financial access.
- [ ] Vehicle documents and renewals with reminders, responsibility, expected costs and history, plus an offline driver card ([06AG](#d-06ag)). (IDEA-203)
- [ ] Printable glovebox sheet with chosen fields and a print preview ([06AG](#d-06ag)). (IDEA-206)
- [ ] Add a feature…

##### Functions

- [ ] Log a service and inspect the new due date or meter threshold. Accept distance, hours or time alone where appropriate.
- [ ] Handle a correction or meter replacement with a documented baseline rather than interpreting a decreasing reading as negative usage.
- [ ] Use a single meter history across fuel and maintenance, preserving the original recorded units.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Keep numeric readings and their original units. Derive due status from one source. Link a private personal vehicle only to authorized summaries. Do not create a second fuel database.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-204 Tyre and seasonal swaps: tyre changes fit date- and distance-based service rules ([06AG](#d-06ag)); use them as a concrete recurrence test.

##### Build contract

| | |
|---|---|
| Key | `maintenance.vehicles` |
| Records and storage | Vehicle, odometer readings, services, costs; vehicle documents with expiry and renewal history (sensitive); driver card field selection |
| Actions | create, log reading/service, set reminders |
| Clients | W A |
| Tiles | Vehicle summary |
| Jobs and notifications | Service due |
| When switched off | Kept |
| Slice | [S27](#slices) |
| Checks | QA-VEH |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-VEH` · not run

- [ ] Record one fill-up in Tools and a service in Vehicles. Both appear under Maintenance with correct units, no duplicate expense and no invented distance for an hour-based asset.
- [ ] A driver can update distance without gaining access to a private receipt or an unrelated vehicle.
- [ ] An authorized driver opens approved card fields offline while parked and sees a renewal reminder without gaining access to financing or ownership records. Retain renewal history when replacing a document. (IDEA-203)

<a id="area-asset"></a>
#### Other assets

`AREA-ASSET` · M5 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Maintenance](#area-maint)

Support appliances, computers, servers and a family's own categories without a new module for each kind.

**Current evidence · `b14168c`:** S: `maintenance.go` (appliances, computers, servers, own kinds), `/api/assets` (7 routes); D: `Connected-Design.md`. **Status:** observed.

**Related decisions:** [06AE](#d-06ae) · [06AF](#d-06af) · [06AI](#d-06ai)

<a id="d-06ah"></a>
##### 06AH · Other assets

Allow custom asset types, fields, documents, warranties and linked service schedules instead of limiting owners to a fixed catalog.

Acceptance example: An owner creates a custom appliance type, adds a serial number field, attaches a warranty and links a service schedule.

**Extended 13 December 2026 (IDEA-200).** Track several manufacturer and extended warranties per asset and component: purchase and expiry dates, advance reminders, serial and model numbers, receipts and warranty documents, support contacts, claim instructions, claim status and history, and repair or replacement history. Reminders work without AI.

Acceptance example: track independent drive warranties in one server. Only the approaching expiry generates a reminder, linking to the correct authorized documents and claims.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Anything else (an appliance, a computer, a server) as an asset written like a vehicle. | **Keep** |  |

##### Features

- [ ] Named asset types, location, purchase date, warranty, service interval, attachments, custom fields and related contacts.
- [ ] Optional parent property, linked jobs, service log and archive.
- [ ] Custom asset types, warranties and applicable distance or hours meters.
- [ ] Several warranties per asset and component with expiry reminders, documents, support contacts and claim history ([06AH](#d-06ah)). (IDEA-200)
- [ ] Add a feature…

##### Functions

- [ ] Create an asset type with only the fields it needs, add a device and schedule upkeep.
- [ ] Move it between rooms or rename it without breaking its history. Preview the effect of archive on open work.
- [ ] Keep historical service attached through renaming and reassignment of a location.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Never use free-form inventory fields for credentials. Protect serial numbers, addresses and purchase records. A custom field is data, not executable behavior or a permission grant.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-202 Paint and parts notes: room paint codes and filter sizes are examples of custom asset fields ([06AH](#d-06ah)), not new record types.

##### Build contract

| | |
|---|---|
| Key | `maintenance.assets` |
| Records and storage | Asset of custom kind, warranty, manuals (blobs) |
| Actions | create, attach, log service |
| Clients | W A |
| Tiles | — |
| Jobs and notifications | Warranty expiry |
| When switched off | Kept |
| Slice | [S27](#slices) |
| Checks | QA-ASSET |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-ASSET` · not run

- [ ] Rename an appliance and move it. All past work still resolves by ID and just one upcoming maintenance reminder remains.
- [ ] A relocated generator keeps its hour history. No distance-based calculation runs on those hours.
- [ ] Track independent drive warranties in one server. Only the approaching expiry generates a reminder, linking to the correct authorized documents and claims. (IDEA-200)

<a id="area-cam"></a>
### Cameras

`AREA-CAM` · M6 · v1.0 · approved behavior below · [Back to index](#modules)

Provide authorized on-demand household camera viewing without turning a shared screen into a recorder.

**Current evidence · `b14168c`:** Not found. Camera references are phone cameras (chat photos, EXIF in `exif.go`). **Status:** not built.

**Related decisions:** [04A](#d-04a) · [06AX](#d-06ax) · [06BE](#d-06be)

<a id="d-06aw"></a>
#### 06AW · Household cameras

**Required for v1.0:** replace the proposed camera deferral (F1, AREA-CAM and seed D11) with on-demand viewing. Support manually configured network cameras, live viewing on authorized devices, configurable Home tiles, full-screen viewing, optional automatic snapshot refresh, connection status and offline indicators. Clearly distinguish live video from cached snapshots.

**Compatibility and scope:** prioritize RTSP cameras, snapshot feeds and compatibility with feeds from self-hosted systems such as Frigate and go2rtc. Leave Home Assistant integration for later. FamLogic is a viewer, not an NVR: leave recording, retention and advanced detection to dedicated systems. No automatic recording or footage storage. Configurable camera event notifications are part of v1.0 (below); every automatic preview needs explicit configuration.

**Privacy:** require explicit permission per camera and independent authorization for each shared display. Group membership grants no camera access. Never expose camera credentials to clients, Steward or external agents. Immediately stop playback and clear cached previews on revocation.

**Acceptance example (QA-CAM):** approve the front door feed on the kitchen display but not on the living room display. Confirm the kitchen tile distinguishes a refreshed snapshot from live full-screen video. Revoke kitchen access during playback: video and preview disappear immediately. The living room display never shows either. Verify the viewing client receives no camera credentials.

<a id="camera-events"></a>**Camera event notifications (added 13 December 2026: IDEA-242, [Q10](#ideas-review) option C; supersedes the earlier statement that event pop-ups are not launch requirements).** For v1.0, configurable camera event notifications appear inside FamLogic and Launcher-controlled screens only. FamLogic consumes doorbell, motion, person, vehicle, package and authorized custom events from compatible sources such as Frigate; it does not detect, record or permanently store footage. Per camera, event and device, choose: ignore, notification only, snapshot, temporary live preview, an explicitly configured high-priority full-screen live view, an audible announcement, or a Pebble alert with the camera name. Configure size, position, duration, schedules, quiet hours, cooldowns, manual dismissal and expansion, and automatic dismissal that restores the prior screen. Automatic previews default to off and need a permission separate from ordinary camera viewing, for each camera and destination. Screen locks, audience restrictions and immediate revocation are respected. No system-wide overlays over unrelated apps. Taylor specifically wants in-player alerts during Jellyfin media as a reason for integrated playback: [FUT-01](#fut-jellyfin) stage 2 remains the future integration point, not a link to the external Jellyfin app, and the Jellyfin milestone is unchanged.

Acceptance example: a doorbell event briefly shows a snapshot over the kitchen display’s active FamLogic screen, then restores it. An otherwise camera-authorized TV without automatic preview permission never opens the image. A lock or revocation clears it immediately. When FUT-01 integrated playback arrives, test this during a film without relying on system-wide overlays.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Not built. The roadmap planned the family's cameras (doorbell, nursery, driveway) on the TV and in the app, with the doorbell camera popping up on the TV. | **New in v1.0** | [06AW](#d-06aw). |

#### Features

- [ ] Per-camera authorization, named previews, manual live view, display policy, offline indicator and short timeout.
- [ ] Leave recording and footage retention to dedicated systems. Event-driven notifications are opt-in per camera, event and device ([camera events](#camera-events)); superseded 13 December 2026 from “a future opt-in”.
- [ ] On-demand RTSP and snapshot viewing with Frigate and go2rtc compatibility targets.
- [ ] Camera event notifications from Frigate and similar sources inside FamLogic and Launcher screens: snapshot, temporary live preview, full-screen live view, announcement or Pebble alert, each opt-in ([camera events](#camera-events)). (IDEA-242)
- [ ] Add a feature…

#### Functions

- [ ] Select an approved camera on an eligible client, show an unmistakable live state and close it promptly.
- [ ] On timeout, switch, lock or revocation, discard frames and stop playback. Give an unavailable message instead of silently substituting another camera.
- [ ] Name each feed, authorize the specific viewer or screen, and distinguish live video from an aged snapshot.
- [ ] After an event preview is dismissed or times out, restore the screen that was showing before. (IDEA-242)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules.** Protect connection secrets from clients, layout exports, Steward, agents and logs. Require an explicit camera grant even on an approved display. Membership or an administrator badge is not a playback grant.

**Added in S33 task 1 (Proposed engineering choices):** the camera registry, viewing grants and snapshots are on the server and in the API (`/v1/groups/{groupId}/cameras`). A camera is a snapshot address (an http or https page that answers with one JPEG or PNG), with an optional username and password sent as Basic sign-in and kept sealed. Only a group admin (the `camera` area's `manage_area`, which no preset grants) adds or removes a camera and gives or takes back a person's viewing grant. Cameras share the server admin's outside-address list with Immich and are off until an address is listed; the address actually connected to is checked at connect time and on every redirect, and the server's own loopback is refused even for a listed address. Seeing a camera needs a viewing grant for that person and camera; being in the group or an admin grants nothing, an admin is not even shown a picture without one, and a camera someone holds no grant for is not found. A snapshot is fetched when asked, sent with `Cache-Control: no-store`, and never kept; one camera is read at most once a second. The picture must start as a JPEG or PNG whatever the camera calls it. Replies carry a host name only to an admin, never the full address or login, and any failure says only that the camera could not be reached. Status is `unknown`, `ok` or `offline` from the last read. Not yet: Android screens and tile, the screen app's camera tile, RTSP and live video, camera event notifications, QA-CAM.

**Added in S33 task 2 (Proposed engineering choices):** the web Cameras screen (`#/groups/cameras`; the server lists only cameras a person may see. Groups lists Cameras only for a Group Admin, who sets cameras up, or a person who may see at least one, as it does for every other screen it hides; a direct link to it opens nothing for anyone else). A viewer asks for one picture at a time (Show picture, then Refresh picture), sees it labelled "Snapshot taken at <time>. This is not live video.", and it is dropped on Hide, on leaving the screen, and as soon as the server says the grant is gone. Only a Group Admin sees the host name, the add form (name, picture address, optional username and password, which are never shown again), Who can view (a tick for each member, sent as each is ticked) and Remove.

**Added in S33 task 3 (Proposed engineering choices):** a shared screen shows a camera only when an admin has granted that one screen that one camera (`PUT /v1/groups/{groupId}/cameras/{cameraId}/displays/{displayId}`), kept apart from people's viewing grants in both directions. The Who can view sheet lists the group's shared screens with a tick each. For the screen routes the cameras package offers `ScreenCameras(group, display)` (names only) and `ScreenSnapshot(group, display, camera)`; they refuse a screen without the grant (as "not found"), a retired screen, and another group's ids, and a grant taken back while the camera was answering still stops that picture. The screen app's camera tile is wired by the displays work.

**Added in S33 task 4 (Proposed engineering choices):** a Camera tile on Home (2x2 and 4x2) with a `camera` setting chosen from the cameras the person may view. It loads nothing until tapped, then shows one picture read just then with "Snapshot at <time>, not live video", and refreshes only when tapped again. A camera the person may no longer view is replaced by "You cannot see this camera". The tile has no module switch of its own.

**Added in S33 task 5 (Proposed engineering choices):** cameras that ask for Digest sign-in (MD5 or SHA-256, with or without qop auth) are supported. A camera's login is sent only in answer to what the camera asks for: its own Digest challenge, or Basic when it asks for that or does not say, never on the first request.

**Added in S33 task 6 (Proposed engineering choices):** the Camera tile has a `refresh` setting: Only when I tap (the default), Every 30 seconds, Every minute or Every 5 minutes. Refreshing on its own is explicit configuration, never faster than 30 seconds, and it stops while the tile is off screen or the page is hidden.

**Added in S33 task 7 (Proposed engineering choices):** camera alerts from Frigate (Taylor approved them on 23 December 2026). Frigate publishes its events over MQTT but also answers an events question over HTTP, so the server asks it, every 10 seconds, for events newer than the last one it handled; this opens no new way into the server. A group admin connects Frigate (an address the server admin has listed, with an optional login kept sealed) and matches each Frigate camera to a FamLogic camera. Connecting starts from now, so old events never alert, and the newest event handled is remembered, so a restart repeats nothing. Repeated events for one kind of object at one camera are one alert for 5 minutes. Only people holding a viewing grant for the camera are told, only if they have not turned alerts off, and only for the kinds of object they picked (people until they choose); the notice names the camera and carries no picture and nothing Frigate said. If Frigate cannot be reached the admin is shown that and the server waits longer between tries, up to 5 minutes. Not built: the web screens, Android, an MQTT connection, live video.

**Added in S33 task 8 (Proposed engineering choices):** camera alerts on the web Cameras screen. Anyone who may view a camera sees "My alerts": one switch for alerts and ticks for the kinds of object (person, car, dog, cat, package, bicycle, plus any other already picked); people only until they choose. A group admin sees "Camera alerts from Frigate": connect with Frigate's address and an optional login (cleared from the form once sent), a box for each camera for its name in Frigate, a note when Frigate cannot be reached, and Disconnect. Android is not built yet.

#### Build contract

| | |
|---|---|
| Key | `cameras` |
| Records and storage | Camera source (RTSP/HLS/MJPEG URL, credentials encrypted), viewing grant; event source subscription; per camera × event × device notification rule; automatic-preview grant (separate from viewing) |
| Actions | add camera (admin), view on demand; configure event rules (authorized), dismiss or expand a preview |
| Clients | W A D |
| Tiles | Camera snapshot on demand |
| Jobs and notifications | Event intake from configured sources; notification and preview delivery with cooldowns and quiet hours |
| When switched off | Sources kept, viewing off |
| Slice | [S33](#slices) |
| Checks | QA-CAM |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-CAM` · not run

- [ ] Revoke a viewer during a session. The live surface and cached preview disappear. A shared screen that was not approved never presents the stream.
- [ ] Lock or switch the shared display during a session. Clear the last frame and never substitute a different camera.
- [ ] A doorbell event briefly shows a snapshot over the kitchen display’s active FamLogic screen, then restores it. An otherwise camera-authorized TV without automatic preview permission never opens the image. A lock or revocation clears it immediately. (IDEA-242)

<a id="area-tools"></a>
### Tools

`AREA-TOOLS` · M3 · v1.0 · approved behavior below · [Back to index](#modules)

Offer small focused utilities without requiring a full main-navigation module for each one.

**Current evidence · `b14168c`:** S: `ModuleInfo.Group == "tools"` (5 tools); W: Tools tile group; A: `TOOL_IDS`, `HomeShell.kt`. **Status:** observed. **Gap:** tools are enabled server-wide, not per group (06AJ); Timelines and Wake Up Clock are missing; Screen Time is present but not in the approved tool list.

**Related decisions:** [03G](#d-03g) · [06D](#d-06d) · [06BE](#d-06be)

<a id="d-06aj"></a>
#### 06AJ · Tools

Group Admins enable individual tools for their group. Members can hide their own shortcuts without disabling tools for others or granting themselves access.

Acceptance example: Hiding a tool shortcut affects only that member. Showing a shortcut cannot grant access to a tool the group has disabled.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Tools open on their own pages, and the admin switches each one on or off for the family. | **Keep** | Per group ([06AJ](#d-06aj)). |

#### Features

- [ ] A compact work area first and a catalog of optional tools second. Keep Tools discoverable in web navigation and eligible for mobile navigation.
- [ ] Every enabled tool can offer an optional Home tile; enabling does not place it automatically.
- [ ] Independently enabled utilities with distinct tile and navigation controls.
- [ ] Timers & Stopwatches as an eighth tool ([Q09](#d-q09)). (IDEA-222)
- [ ] Add a feature…

#### Functions

- [ ] On phones expand the tool within its own panel. On wider screens put the list at left and selected workspace at right. Put Disable tool in its overflow menu.
- [ ] Differentiate hiding a shortcut, disabling for myself and changing group availability. State exactly what will stop and who is affected.
- [ ] Explain the effects of hiding a shortcut, disabling a tool and disabling its parent module before saving.
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** The parent grants no access by itself. Require group enablement, permission for the specific tool, and permission for linked resources. Keep the stored configuration and records on disable. Pause owned jobs and check rights again on re-enable.

#### Build contract

| | |
|---|---|
| Key | `tools` |
| Records and storage | Per-group tool enablement, member shortcut visibility |
| Actions | enable/disable tool (Group Admin), hide shortcut (member) |
| Clients | W A L |
| Tiles | `tools` |
| Jobs and notifications | — |
| When switched off | Each tool keeps its records |
| Slice | [S16](#slices) |
| Checks | QA-TOOLS |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-TOOLS` · not run

- [ ] Disable one utility on web. Its tile and scheduled actions stop on the phone, unrelated tools still work, and re-enabling restores configuration without extra copies.
- [ ] Hide a shortcut for one member. A different member’s enabled tool and records survive.

<a id="tools"></a>
#### Tool index

| Workspace | Parent | First phase | Adult | Teenager | Older Child | Younger Child | Grandparent | Friend |
|---|---|---:|:---:|:---:|:---:|:---:|:---:|:---:|
| [Family Meetings](#area-meeting) | Tools | M4 | S | X | X | X | X | – |
| [Fuel & Mileage](#area-fuel) | Tools | M5 | B | P | – | – | – | – |
| [Progress Tracker](#area-progress) | Tools | M4 | B | P | P | X | P | – |
| [Timelines](#area-time) | Tools | M3 | B | P | V | V | V | – |
| [Wake Up Clock](#area-wake) | Tools | M3 | S | V | V | V | V | – |
| [Weather Alerts](#area-weather) | Tools | M4 | P | P | V | V | P | – |
| [Screen Time](#area-screentime) | Tools | M4 | S | – | – | – | – | – |
| [Timers & Stopwatches](#area-timers) | Tools | M3 | B | P | P | X | P | – |

Timers & Stopwatches was added by the owner's ideas review of 13 December 2026 ([Q09](#d-q09)); the owner confirmed its row on 14 December 2026. Screen Time's **S** applies only to the guardians of the child a device is set up for; being an adult in the group grants nothing on someone else's child's device ([OPEN-03](#open-03)).

<a id="area-meeting"></a>
#### Family Meetings

`TOOL-MEETING` · M4 · v1.0 · approved behavior below · [Back to index](#tools) · Parent: [Tools](#area-tools)

Guide a meeting from a short agenda to clear assignments and notes, including on a shared screen.

**Current evidence · `b14168c`:** S: `meetings.go`, `meeting_end.go`, `/api/meetings` (12 routes); W: `renderMeetings`; A: `Meetings.kt`, `MeetingEndTest`; wiki `Meetings.md`. **Status:** observed.

**Related decisions:** [03E](#d-03e) · [06U](#d-06u) · [06Y](#d-06y)

<a id="d-06ak"></a>
##### 06AK · Family Meetings

Support agendas, minutes, votes, volunteering and follow-up tasks. Finish shows a summary and lets the organizer confirm which assignments to create, without duplicates.

Acceptance example: Finishing a meeting previews the minutes, votes and volunteered follow-ups. Confirming the same summary twice does not duplicate tasks.

**Extended 13 December 2026 (IDEA-220, IDEA-221).** Recurring agenda items are added to each meeting automatically, without duplicates, and carry over from a skipped meeting. An optional rotating meeting chair uses the chore rotation engine, with eligibility, absences and a manual override.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A meeting is an agenda clicked through like slides on the TV, a tablet or the web: each heading is a slide with its text, jobs (for someone or for a volunteer) and notes. | **Keep** |  |
| Outcomes are staged during the meeting (jobs, stars, votes); one "Apply changes & end meeting" sends them where they belong; applying again only applies what's still waiting. Children can run meetings. | **Keep** | A summary to confirm first ([06AK](#d-06ak)). |
| A parent writes the agenda, or asks Steward to. | **Keep** |  |

##### Features

- [ ] Agenda topics, presenter controls, one-topic slides, notes, volunteers, named responsibilities and a review screen.
- [ ] Optional scheduled session and a Home tile for the next authorized meeting.
- [ ] Confirm the intended voting and stars behavior against the existing slide actions. Record eligibility and results without replaying awards.
- [ ] A meeting closeout with minutes, vote outcomes and reviewed follow-up work.
- [ ] Recurring agenda items added automatically, without duplicates, carried over from a skipped meeting ([06AK](#d-06ak)). (IDEA-220)
- [ ] Optional rotating chair through the rotation engine, with eligibility, absences and manual override ([06AK](#d-06ak)). (IDEA-221)
- [ ] Meeting votes use [shared polls](#xc-polls). (IDEA-061)
- [ ] Add a feature…

##### Functions

- [ ] Write topics, choose the invitation audience and start on a tablet, web screen or approved display.
- [ ] Collect volunteers, resolve unassigned work and preview the checklist or tasks to create. End once and link the resulting items back to their topic.
- [ ] Preview only intended assignments and create each accepted task once.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Keep presenter authority separate from display and participation. A meeting does not grant access to everyone's personal lists. Ensure closing twice or reconnecting creates no duplicate tasks. Disabling stops future meeting prompts, not accepted assignments. **Built so far (S26 task 1: server, API and web).** A meeting is one record (title, optional date, topics each with text, notes and jobs, minutes, and a state of planned, running or ended). The organizer, or anyone who may edit shared meetings, runs it (presenter authority); taking a job needs only the `interact` grant, so a child can volunteer without being able to edit, and a meeting never opens anyone's personal lists. A job is open or has a named member of the group; a volunteer takes an open job and a job someone holds cannot be taken, so two people reaching for one leave one winner. Closing first previews the tasks it would make, the jobs nobody holds, and the minutes; confirming makes one task per accepted job with a change id of the meeting and the job, so pressing Finish again, a reconnect or a retry makes none twice, and a task that cannot be made leaves the meeting open so the same close can be run again. An ended meeting is closed to changes. Preset values for the new `meetings` area are Proposed: adults run and edit; teenagers, older children and grandparents may make meetings and edit their own; younger children look and take a job; friends have nothing. On the web, Family meetings opens from Tools once a Group Admin switches the tool on. **Votes (task 2).** A meeting is a record, so the shared polls hang off it directly: whoever may make meetings may make a poll on one, anyone with the polls grant may vote, and results follow each poll's own setting. On the web, a Votes part of the meeting shows the polls. **Recurring items and the chair (task 3).** Anyone who may edit shared meetings can save the group's meeting setup: recurring topics and, optionally, a chore whose rotation says who chairs. Each new meeting starts with the recurring topics, once each (a topic already on the agenda by the same title is not added again). When a planned meeting's date passes without it being started, the next meeting you plan carries its own topics over, with their jobs not yet made into tasks, marks the old one skipped, and never carries them a second time. The chair for a dated meeting is whoever the chosen chore's rotation names for that date (absences honoured; the same rotation the chore uses, never a second one), else the person who planned it; whoever may run the meeting can pick another chair by hand while it is planned. The chair gets the same presenter authority as the organizer for that meeting and nothing more. **Stars and the next meeting (task 4).** Whoever runs a meeting and also holds the rewards right to give stars can give a member stars for something done in it, once a meeting has started: 1 to 10 stars with a reason, one award for each member in a meeting, posted through the rewards service's own manual adjustment (so its right, its audit entry and its never-twice rule apply). A vote or a volunteered job never gives stars by itself. A read of the next meeting (`GET …/meetings/next`) serves a Home tile: one under way, else the soonest planned meeting dated today or later (UTC date), else an undated planned one; only meetings the person may see. Not built yet: the Home tile itself (the calendar thread owns web Home), the display and shared-screen mode.

##### Build contract

| | |
|---|---|
| Key | `tools.meetings` |
| Records and storage | Meeting (agenda, notes, votes, outcomes), staged outcomes → tasks/stars |
| Actions | create agenda, run on display, vote, volunteer, end and stage outcomes |
| Clients | W A D |
| Tiles | `meetings` |
| Jobs and notifications | — |
| When switched off | Kept |
| Slice | [S26](#slices) |
| Checks | QA-MEETING |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-MEETING` · not run

- [ ] Reconnect after pressing Finish while offline. The same meeting closes once and produces a single assigned task per confirmed agenda action, with no draft notes on unrelated displays.
- [ ] A vote or volunteered item is not by itself permission to publish private minutes or credit points.

<a id="area-fuel"></a>
#### Fuel & Mileage

`TOOL-FUEL` · M5 · v1.0 · approved behavior below · [Back to index](#tools) · Parent: [Tools](#area-tools)

Make a fill-up quick to enter and the resulting figures transparent.

**Current evidence · `b14168c`:** S: `fuel` tool, `vehicles.go` → `POST /api/vehicles/{id}/fuel`; A: `Vehicles.kt`. **Status:** observed; fuel records live inside the vehicle store.

**Related decisions:** [06AE](#d-06ae) · [06AG](#d-06ag) · [06AH](#d-06ah) · [06AU](#d-06au)

<a id="d-06ai"></a>
##### 06AI · Fuel & Mileage

Track partial and full fills, costs, mixed units, distance or hours. Calculate full-to-full economy only with sufficient readings. Link each expense to Budget once.

Acceptance example: A partial fill alone produces no full-to-full economy figure. Once sufficient readings exist, the calculation includes intervening fills and retrying synchronization creates no duplicate Budget expense.

**Trips from Car mode (added 13 December 2026, IDEA-305, v1.0 part).** Trips detected by a Car mode vehicle profile ([Car mode](#car-mode)) can be logged into Fuel & Mileage after the person confirms them. Logging trips detected by the phone alone is after v1.0 ([§14](#later-ideas)).

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Fill-ups go in the vehicle's fuel log, by hand or by telling Steward ("15 gallons, 56 dollars"); a question comes after leaving a fuel station. | **Change** | Partial and full fills, full-to-full economy and one linked expense ([06AI](#d-06ai)). |

##### Features

- [ ] Vehicle picker, fill date, meter, quantity, price or total, currency, full versus partial fill, units, notes, cost trend and efficiency.
- [ ] Optional tile bound to one authorized vehicle, with quick entry and last reliable figure.
- [ ] Partial and full fill history with mixed-unit support and explicit expense links.
- [ ] Log a trip detected by a Car mode vehicle profile after confirming it ([06AI](#d-06ai)). (IDEA-305)
- [ ] Add a feature…

##### Functions

- [ ] Validate meter order and units, record the fill once and show which readings support a calculation.
- [ ] Include partial fills in the next valid full-to-full interval. Explain insufficient history instead of displaying a misleading zero. Offer a reviewed Budget link.
- [ ] Wait for a valid measurement interval before calculating economy and preserve original quantities.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Vehicles owns the log. This utility owns the entry workflow and derived views. Hiding it does not erase readings or alter service history. Never expose a vehicle or price the caller cannot view.

##### Build contract

| | |
|---|---|
| Key | `tools.fuel` |
| Records and storage | Fill-up (vehicle log entry: distance, volume, cost, units) |
| Actions | log fill-up, view economy |
| Clients | W A |
| Tiles | `fuel` |
| Jobs and notifications | — |
| When switched off | Kept |
| Slice | [S27](#slices) |
| Checks | QA-FUEL, FLOW-03 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-FUEL` · not run

- [ ] Enter a partial fill between two full readings. Verify the interval includes the partial quantity, the distance is counted once and switching display units does not change stored readings.
- [ ] A partial fill alone does not show a misleading consumption rate. Retry linking the same expense without duplication.

<a id="area-progress"></a>
#### Progress Tracker

`TOOL-PROGRESS` · M4 · v1.0 · approved behavior below · [Back to index](#tools) · Parent: [Tools](#area-tools)

Track a number over time without forcing every goal into one scoring system.

**Current evidence · `b14168c`:** S: `progress.go`, `/api/progress` (7 routes), configured tile `progress.<id>`; W: `renderProgress`. **Status:** observed.

**Related decisions:** [02F](#d-02f) · [06AS](#d-06as) · [06Y](#d-06y)

<a id="d-06al"></a>
##### 06AL · Progress Tracker

Offer count, target, milestone and streak goals with progress bars and trend charts. Respect the source audience; membership alone never exposes private goals.

Acceptance example: An authorized goal owner sees a streak chart, while another group member without access sees neither the private goal nor its chart.

**Extended 13 December 2026 (IDEA-103).** Optional per-person, per-routine streaks and configurable goals appear on Progress Tracker. Excused days pause a streak rather than breaking it; a one-time alternate routine counts. Breaking a streak carries no penalty or guilt messaging.

**Shared goals (added 13 December 2026, IDEA-224).** Progress Tracker extends to individual, selected-member and group-wide goals with configurable contribution rights, manual and authorized automatic contributions, optional individual breakdowns, cooperative goals without rankings, milestones, deadlines, progress bars, charts, themes, optional celebrations, Rewards and Stars integration, Home tiles, Family Display widgets and optional recurring challenges. Private goals, finances or Health data are never aggregated without authorization.

Acceptance example: create a household reading goal without rankings, add permitted contributions and show the shared total on an approved display without disclosing private goals or individual totals.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A tracker counts toward a goal (savings for a bike, minutes of reading), with dated entries. It's the family's or one person's own, and removing it only archives it. | **Keep** | More goal kinds and charts ([06AL](#d-06al)); a child's own tracker is private ([02A](#d-02a)). |

##### Features

- [ ] Personal or permitted shared trackers, unit, target, direction, dated entries, notes and charts. Examples: minutes practiced, scores, reading, savings or a custom rating.
- [ ] Independent Home tile per chosen tracker; show value, unit, goal and trend as space allows.
- [ ] Goal-specific access and independent tracker tiles.
- [ ] Gentle routine streaks and goals per person and routine; excused days pause rather than break them ([06AL](#d-06al)). (IDEA-103)
- [ ] Shared family goals for selected members or the whole group, cooperative and unranked, with contribution rights, milestones and display widgets ([06AL](#d-06al)). (IDEA-224)
- [ ] Add a feature…

##### Functions

- [ ] Choose cumulative total, latest reading or another explicitly defined aggregation. Preview its meaning before entering data.
- [ ] Add or correct a dated value, distinguish missing from zero, archive or restore. Do not sum percentages or average incompatible metrics implicitly.
- [ ] Recheck source permissions before drawing a trend or adding a linked metric.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** The prototype describes Trackers notes with an Entries table. Preserve entry identity on edits. Archive independently of tool enablement. Replace any legacy admin exception for private child trackers with the rebuild privacy rule.

##### Build contract

| | |
|---|---|
| Key | `tools.progress` |
| Records and storage | Tracker (goal, unit), dated entries |
| Actions | create tracker, add entry (deduped), share |
| Clients | W A |
| Tiles | `progress.<id>` |
| Jobs and notifications | — |
| When switched off | Kept |
| Slice | [S26](#slices) |
| Checks | QA-PROGRESS |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

**Built in S26 task 5 (23 December 2026).** Shared goals (**Proposed**, see docs/decisions): a goal can stay private, be shared with chosen people (each may only see it, or see it and add to it), or belong to the whole group. A goal shared with chosen people exists only for them and its maker: a Group Admin who is not named does not see it, and the rule is enforced on the server and tested. A group goal can take contributions from every member who can see it instead of only the people who may edit it. A person who may only contribute can remove their own additions, never change or archive the goal. Up to ten milestones (a name and a value) show as reached from the total, for a level that should come down once it is at or below the value. The breakdown, each person's own total on a count goal, is off by default; when it is on it is listed in name order and never ranked, and when it is off other people's additions do not say who made them. A change from a client that does not know these fields keeps the shares, milestones and settings as they are; an empty list clears them. Making a goal that other people can see needs the same right as a group tracker (`create_shared`), so a child's own tracker stays theirs alone. Not built: routine streaks and automatic contributions from routines and chores, the Home tile per tracker, Rewards and Stars links, celebrations, recurring challenges, Android.

**Built in S26 task 6 (24 December 2026).** Routine counts (**Proposed**, see docs/decisions): a count tracker can follow one of the group's routines, and each run its maker finishes adds one for the day, once however often steps are ticked or unticked. Nothing is taken away afterwards. Days away neither count nor break the streak, as before. Chores feeding trackers, the Home tile per tracker and Android are not built.

**Built in S26 task 7 (24 December 2026).** Chore counts (**Proposed**, see docs/decisions): a count tracker can follow one of the group's chores, as it can a routine (not both). Each completion by its owner adds one for the day, and undoing the completion takes that one away. The Home tile per tracker and Android are not built.

##### Acceptance · `QA-PROGRESS` · not run

- [ ] Place two trackers on Home, then revoke access to one. The other still refreshes; the revoked name, chart and trend do not leak in a placeholder or voice answer.
- [ ] A parent managing layout sees safe samples, not a child’s unshared goal or derived result.
- [ ] Create a household reading goal without rankings, add permitted contributions and show the shared total on an approved display without disclosing private goals or individual totals. (IDEA-224)

<a id="area-time"></a>
#### Timelines

`TOOL-TIME` · M3 · v1.0 · approved behavior below · [Back to index](#tools) · Parent: [Tools](#area-tools)

Help a person see what part of the day it is and what comes next. This is a visual clock, not the calendar or a history feed.

**Current evidence · `b14168c`:** Not found under Timelines or any alias. **Status:** not built.

**Related decisions:** [06X](#d-06x) · [06AN](#d-06an) · [06AX](#d-06ax) · [06AZ](#d-06az)

<a id="d-06am"></a>
##### 06AM · Timelines

Support weekly schedules, overnight blocks, gaps and linked routines. Default edits to future blocks; require an explicit choice to change an active one.

Acceptance example: Editing an overnight schedule while a block is running leaves that block unchanged unless the editor explicitly applies the change to it.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Not built. | **New in v1.0** | [06AM](#d-06am). |

##### Features

- [ ] Reusable schedules with a configurable range, nonoverlapping blocks, optional blank gaps, text or emoji, color, optional ticks and a moving current-time marker.
- [ ] Weekly assignment per person or display, including weekday/weekend presets. Full-bar tile where legible, current-block tile when small.
- [ ] Reusable weekly linear clocks with live markers, optional ticks and linked routines.
- [ ] Schedules can follow Day Profiles ([XC-DAYPROFILES](#xc-dayprofiles)). (IDEA-007)
- [ ] Add a feature…

##### Functions

- [ ] Create a block by start and end time. Show exactly where an overlap occurs. Assign a pattern to selected days and preview the week. Include Weekday and Weekend presets. Each person and shared display has its own weekly assignment. Authorized teens can design their own; authorized guardians can build managed schedules without reading another person’s private ones.
- [ ] Link an authorized routine from either editor. Open it once at block start with the same end behavior as a custom-time run.
- [ ] On Launcher, optionally reserve a chosen edge for the timeline across screens. Keep system gestures and app controls reachable.
- [ ] Preview whether an edit applies to this block or to future blocks and keep elapsed time separate from completed work.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Never turn calendar entries into blocks silently. Keep gaps blank. Store the zone and schedule revision; support overnight ranges. Edit future blocks by default. Explicit changes to active blocks must not launch a duplicate routine.

##### Build contract

| | |
|---|---|
| Key | `tools.timelines` |
| Records and storage | Timeline (blocks with times, gaps, overnight), assignment to people/devices, optional routine links |
| Actions | create, assign, link routine |
| Clients | W A L D |
| Tiles | Timeline bar |
| Jobs and notifications | Block transitions |
| When switched off | Kept |
| Slice | [S16](#slices) |
| Checks | QA-TIME, TIME-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-TIME` · not run

- [ ] Leave a gap after breakfast. The marker passes through empty space, no previous action remains current, and the next linked routine starts once even after a restart.
- [ ] Move across a blank gap and reconnect midway through a linked block. Show the correct time and never start a duplicate run.

<a id="area-wake"></a>
#### Wake Up Clock

`TOOL-WAKE` · M3 · v1.0 · approved behavior below · [Back to index](#tools) · Parent: [Tools](#area-tools)

Give a child a clear answer to “Can I get up yet?” without needing to read a time. This is a schedule cue, not a treatment or promise of sleep.

**Current evidence · `b14168c`:** Not found under Wake Up Clock or any alias. **Status:** not built. Use Wake Up Clock throughout; treat any historical color-based name as an alias, not a second utility.

**Related decisions:** [04D](#d-04d) · [06AM](#d-06am) · [06AZ](#d-06az)

<a id="d-06an"></a>
##### 06AN · Wake Up Clock

Use a configurable home time zone by default with an optional travel mode. Show separate labeled schedules with icons and colors when children share a display.

Acceptance example: Two children sharing a display see distinct labels, icons and colors. A time zone change does not shift the home schedule unless travel mode is chosen.

**Extended 13 December 2026 (IDEA-223).** A gentle sunrise on bedside Launcher tablets where brightness control is supported, plus “OK to wake” colour cues for small children, always paired with a non-colour cue (icon, shape or sound). Tested on real hardware.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Not built. | **New in v1.0** | [06AN](#d-06an). |

##### Features

- [ ] Adult-managed weekly schedule, large digital clock, red quiet/stay-in-bed state and green get-up state. Pair color with different symbols or faces.
- [ ] Optional child-tablet tile and shared wall or counter display. Keep it independent from Timelines.
- [ ] Home-time and optional travel schedules with separate labeled cues per child.
- [ ] Alarms follow Day Profiles; a closure day changes only the affected person's alarm ([XC-DAYPROFILES](#xc-dayprofiles)). (IDEA-007)
- [ ] Gentle sunrise on supported bedside Launcher tablets and “OK to wake” colours paired with non-colour cues ([06AN](#d-06an)). (IDEA-223)
- [ ] Add a feature…

##### Functions

- [ ] Set bedtime and wake time by day, preview tonight into tomorrow and optionally use a one-day exception.
- [ ] Let a child open the clock without reaching the schedule editor. Offer a dim quiet presentation without speaking unexpectedly.
- [ ] Keep the clock readable without opening schedule settings; provide its state to authorized access rules.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Use the last authorized schedule offline, show clock errors and avoid false wake cues. Default to home time, support optional travel mode and clearly distinguish multiple children’s schedules on a shared panel.

##### Build contract

| | |
|---|---|
| Key | `tools.wakeclock` |
| Records and storage | Wake schedule per child/device (sleep, nearly time, wake), colours and sounds |
| Actions | set schedule, override tonight |
| Clients | L D A |
| Tiles | Wake Up Clock |
| Jobs and notifications | State transitions |
| When switched off | Kept |
| Slice | [S16](#slices) |
| Checks | QA-WAKE |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-WAKE` · not run

- [ ] Cross midnight on a weekend transition, reopen offline and advance to the exact wake boundary. Icon and color change together once, without granting the viewer schedule editing.
- [ ] One child’s clock changes to green. A sibling’s access and incomplete prerequisites remain unchanged.
- [ ] On a real bedside tablet that supports brightness control, the sunrise ramps before wake time; on one that doesn't, the clock says so and the OK-to-wake cue still shows with a non-colour signal. (IDEA-223)

<a id="area-weather"></a>
#### Weather Alerts

`TOOL-WEATHER` · M4 · v1.0 · approved behavior below · [Back to index](#tools) · Parent: [Tools](#area-tools)

Warn subscribers about relevant weather without giving them a second way to track other people.

**Current evidence · `b14168c`:** S: `weatheralerts` tool (0.99.7), `weather_alerts.go` (US National Weather Service, per-person places and shared locations), `steward_weather.go` (read only); W: `renderWeatherAlerts`; A: `WeatherAlerts.kt`. **Status:** observed. **Gap:** United States only.

**Related decisions:** [03J](#d-03j) · [06F](#d-06f) · [06AX](#d-06ax)

<a id="d-06ao"></a>
##### 06AO · Weather Alerts

Let users choose locations, alert types and explicit quiet-hour exceptions. Show source and last update; warn about stale data rather than implying an all-clear.

Acceptance example: A stale weather source shows its last update and a warning, not an all-clear. Only an explicitly selected exception can bypass quiet hours.

**Extended 13 December 2026 (IDEA-051, split).** At launch include authorized saved-Place weather summaries, relevant alerts, optional journey and Trip Planner weather summaries, and permitted links from warnings to affected locations. A warning never reveals a hidden location through its details or links ([privacy zones](#privacy-zones)). Interactive radar layers, animation and detailed overlays are after v1.0 ([§14](#later-ideas)).

Acceptance example: a journey shows an enabled weather summary without radar. A weather warning never reveals a hidden location through its details or links.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Each grown-up (or a child the family allows) turns it on for themselves and watches where they are, places they can see, and family who share their location with them. | **Keep** |  |
| Warnings come from the US National Weather Service; elsewhere it says the place isn't covered rather than showing all clear. | **Keep** | US-only for v1.0, with the alert source replaceable so other countries can be added later ([OPEN-04](#open-choices)). |
| Only a point rounded to about 1 km is sent; no position goes in the log; notifications say "where someone you watch is", never the place, on a lock screen. | **Keep** |  |
| It says plainly that it's a supplement to the phone's own emergency alerts. | **Keep** |  |
| Quiet-hour exceptions and stale-data warnings. | **New in v1.0** | [06AO](#d-06ao). |

##### Features

- [ ] Opt-in per account for current location, Home or specifically authorized members. Select sources, alert types, severity, quiet preferences and destination.
- [ ] Optional tile for active alerts, issue and expiry time, source and last successful check. Separate a forecast from a warning.
- [ ] Per-location alert subscriptions with explicit quiet-hour exceptions and freshness.
- [ ] Weather summaries for authorized saved Places, journeys and Trip Planner trips, with links from a warning to the affected place where permitted. No radar at launch. (IDEA-051)
- [ ] Add a feature…

##### Functions

- [ ] Preview coverage before subscribing. Deduplicate updates by provider alert and revision, show cancellations and expire stale warnings.
- [ ] On lost permission remove dependent watches. Distinguish unavailable data, stale location and no current alerts; do not claim conditions are safe.
- [ ] Show source and retrieval time and distinguish stale data from a verified clear status.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Choose providers only after verifying coverage and privacy. Limit location precision and disclosure. No paid or external lookup by silent fallback. Disable subscriptions and pending delivery when the tool is switched off.

##### Build contract

| | |
|---|---|
| Key | `tools.weatheralerts` |
| Records and storage | Alert subscription per person (places, shared locations), received alerts |
| Actions | subscribe, choose places, view |
| Clients | W A |
| Tiles | `weatheralerts` |
| Jobs and notifications | Provider polling |
| When switched off | Polling stops |
| Slice | [S26](#slices) |
| Checks | QA-WEATHER |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-WEATHER` · not run

- [ ] Two subscribed locations match one warning. Show one coherent alert to the subscriber. Revoke a member's location permission before the next update; no further inference about that location is possible.
- [ ] A stale provider and a quiet device must not imply an all-clear or silently authorize a different provider.
- [ ] Watch a place outside the United States. The tool says the place isn't covered by Weather Alerts; it never shows it as all clear.
- [ ] A journey shows an enabled weather summary without radar. A weather warning never reveals a hidden location through its details or links. (IDEA-051)

<a id="area-screentime"></a>
#### Screen Time

`TOOL-SCREENTIME` · M4 · v1.0 · owner decision [OPEN-03](#open-03) · [Back to index](#tools) · Parent: [Tools](#area-tools)

Let guardians set app time limits and bedtimes on the Launcher devices they choose, see how long apps were used, and answer “Ask for more time”.

<a id="open-03"></a>
**Owner decision, 13 December 2026 ([OPEN-03](#open-choices)):** Screen Time is the seventh tool, and it works through FamLogic Launcher.

- **Switching it on** for a group adds it to Tools for that group's guardians. On its own it changes no device.
- **Choosing devices.** A guardian turns Screen Time on per Launcher device they are authorized to manage ([06C](#d-06c)): a kids' tablet, or a managed child's own phone or tablet in a personal Launcher mode. Shared family displays and adults' own devices are never offered. The child sees that limits apply, from the device itself ([06F](#d-06f) disclosure principle).
- **On the device.** The Launcher enforces the limits, bedtimes and extra time it receives; FamLogic itself never counts. The server holds the settings and never accepts changes to them from the device.
- **Switching it off** for one device stops enforcement there at once and keeps its settings and usage history. Switching the tool off for the group stops it on every device, keeps settings, and purges usage history after 30 days.
- Without the Launcher, the tool shows only how to set up a Launcher device; nothing else is collected.

**Current evidence · `b14168c`:** S: `screentime` tool (0.99.14), `screen_time.go`, `/api/launcher/screen-report`, `/api/launcher/ask`, `/api/launcher/{id}/asks/{ask}`; W: `renderScreenTime`; A: `ScreenTime.kt`, `ScreenRules.kt`, `ScreenRulesTest`; TV: `ScreenGuard.kt`. **Status:** observed. **Gap:** the prototype applies limits to any kids' tablet; v1.0 adds the per-device choice and guardian-only authority ([OPEN-03](#open-03)).

**Related decisions:** [06AJ](#d-06aj) · [06AZ](#d-06az)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A parent sets a daily limit for a kids' tablet's apps (FamLogic itself never counts), optional per-app limits, and bedtimes for school nights (Sunday to Thursday) and weekends. | **Keep** | A tool that guardians turn on per Launcher device ([OPEN-03](#open-03)). |
| The tablet counts use itself, brings the Launcher back when an app's time is up, and greys it out until tomorrow. The server keeps the settings and never takes them from the tablet. | **Keep** |  |
| "Ask for more time" reaches the parents, who give 15, 30 or 60 minutes or say no. Thirty days of minutes form a report for parents. | **Keep** |  |

##### Features

- [ ] Rules can follow Day Profiles ([XC-DAYPROFILES](#xc-dayprofiles)). (IDEA-007)
- [ ] “Homework first”: unlock chosen apps only after today's task, chore, checklist or routine occurrence is done, with optional guardian verification and a child-facing reason ([06AZ](#d-06az)). (IDEA-226)
- [ ] Add a feature…

##### Functions

- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

##### Build contract

| | |
|---|---|
| Key | `tools.screentime` |
| Records and storage | Per-device enablement, limits, bedtimes, extra-time grants, more-time requests, daily usage per app (`private` to the child and their guardians, 30 days) |
| Actions | turn on for a device, set limits and bedtimes, answer request, view report |
| Clients | W A (guardians); L enforces on chosen devices |
| Tiles | `screentime` |
| Jobs and notifications | Usage rollup |
| When switched off | Per device: enforcement stops, settings and history kept. For the group: enforcement stops everywhere, settings kept, usage history purged after 30 days |
| Slice | [S25](#slices) |
| Checks | QA-SCREENTIME |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-SCREENTIME` · not run

- [ ] A parent answers a child's request for more time on web; the tablet applies it once, and another group's parent cannot see the usage.
- [ ] With the tool on for the group but no device chosen, no device enforces limits or sends usage. Turning it on for one tablet affects only that tablet.
- [ ] An adult who is not the child's guardian cannot turn Screen Time on for the child's device, through the app, the API or Steward. A shared family display is never offered.
- [ ] Yesterday’s completed checklist does not unlock games today. Show the reason and open today’s homework. Keep guardian contact and emergency controls available. Apply any required verification before unlocking. (IDEA-226)

<a id="area-timers"></a>
#### Timers & Stopwatches

`TOOL-TIMERS` · M3 · v1.0 · owner decision [Q09](#ideas-review) · [Back to index](#tools) · Parent: [Tools](#area-tools)

Run named timers and stopwatches on any device, share them with the people and screens that need them, and let other modules reuse the same timing.

**Current evidence · `b14168c`:** not recorded; this tool was added by the owner's ideas review of 13 December 2026, after the audit, and the prototype was not re-inspected for it. Shared devices may already start timers under [04A](#d-04a). **Status:** not verified. **Gap:** the whole tool.

**Related decisions:** [04A](#d-04a) · [04D](#d-04d) · [06I](#d-06i) · [06X](#d-06x) · [06AC](#d-06ac) · [06AJ](#d-06aj) · [06AX](#d-06ax)

<a id="d-q09"></a>
##### Q09 · Timers & Stopwatches

Add Timers & Stopwatches as a dedicated tool in Tools for v1.0, with shared timing capabilities reused across modules. Support concurrent named personal and shared timers, custom durations and sounds, presets, start, pause, resume, reset and cancel, cross-device synchronization and handoff, separate viewing and management permissions, selected people and devices for alerts, Home tiles and Family Display. Include stopwatches with laps, splits and saved results, repeatable work and rest intervals, sequential timers, and progress bars, rings, digital and child-friendly visual countdowns. Integrate with recipe steps ([06AC](#d-06ac)), optional guided routines ([06X](#d-06x)), optional chore and task time tracking and suggested durations, Pebble controls and optional Steward commands. Continue offline; restore active timers after an app restart and identify expirations during downtime. Sharing a timer must not expose a private source record. Expiry may notify or start the next timer but must never mark a real-world activity complete. Keep safety timers and emergency escalation separately protected ([06I](#d-06i)).

Acceptance example: start two named timers on a phone and share one with a kitchen display. A view-only display cannot change either or see the private timer or its source task. Restart the phone offline; restore the running timer and flag any elapsed timer without completing a task or interfering with a safety check-in.

Decided by the owner on 13 December 2026 (IDEA-222, option C). [Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Not recorded as a tool in the audit of `b14168c`. | **New in v1.0** | [Q09](#d-q09). |

##### Features

- [ ] Several named timers at once, personal or shared, with custom durations and sounds and saved presets. (IDEA-222)
- [ ] Stopwatches with laps, splits and saved results; repeating work and rest intervals; sequential timers. (IDEA-222)
- [ ] Visual countdowns: progress bar, ring, digital and a child-friendly picture countdown. (IDEA-222)
- [ ] Home tiles, Family Display, Pebble controls, Android widget ([XC-ANDROID](#xc-android)) and Quick Settings preset timer. (IDEA-222, IDEA-012, IDEA-013)
- [ ] Timing reused by Cooking Mode, guided routines and optional chore and task time tracking. (IDEA-222, IDEA-121, IDEA-106)
- [ ] Add a feature…

##### Functions

- [ ] Start, pause, resume, reset and cancel; hand a running timer to another device without restarting it. (IDEA-222)
- [ ] Share a timer to view or to manage, separately; choose which people and devices are alerted. (IDEA-222)
- [ ] After a restart or time offline, restore running timers and show which ones ended in the meantime. (IDEA-222)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Viewing and managing a timer are separate grants. A shared timer shows its own name only, never its private source record. Expiry notifies or starts the next timer and nothing else: it never completes a task, step, chore or check-in. Safety timers and SOS escalation stay in Safety under their own rules ([06I](#d-06i)); this tool cannot pause or cancel them. A countdown tile for events is a Calendar view, not a running timer ([Calendar](#area-cal)). Timer state is kept on the server and on each device so it survives restarts and offline periods ([04D](#d-04d)).

##### Build contract

| | |
|---|---|
| Key | `tools.timers` |
| Records and storage | Timer (name, owner, audience, view and manage grants, duration, state, start and pause instants, alert targets, optional source reference); stopwatch (laps, splits, saved results); interval and sequence sets; presets |
| Actions | create, start, pause, resume, reset, cancel, hand off, share to view or manage, lap, save result |
| Clients | W A L D P; I |
| Tiles | `timers`, `timer.<id>` |
| Jobs and notifications | Expiry alerts to chosen people and devices; restore and catch-up after downtime |
| When switched off | Timers and results kept; running timers pause per [06AJ](#d-06aj) |
| Slice | [S16](#slices) Tools shell ([§12.9](#ideas-slices)) |
| Checks | QA-TIMERS |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-TIMERS` · not run

- [ ] Start two named timers on a phone and share one with a kitchen display. A view-only display cannot change either or see the private timer or its source task. Restart the phone offline; restore the running timer and flag any elapsed timer without completing a task or interfering with a safety check-in. (IDEA-222)
- [ ] Disable the tool for the group while a timer runs. The timer pauses, other tools keep working, and re-enabling restores it without a duplicate.

<a id="area-display"></a>
### Family display

`AREA-DISPLAY` · M4 · v1.0 · approved behavior below · [Back to index](#modules)

Run a shared TV, counter or wall screen as a restricted destination, not an adult account left unlocked.

**Current evidence · `b14168c`:** S: `display.go`, `display_access.go` (Edit, View only or Off per part, also for Steward), `screensaver.go`, `/api/display` (16 routes), `displayRefuses` in the device middleware; A: `FamilyDisplay.kt`; TV: `TvActivity.kt`, `TvRemote.kt`; wiki `Family-display.md`. **Status:** observed.

**Related decisions:** [04D](#d-04d) · [06AW](#d-06aw) · [06AY](#d-06ay) · [06AZ](#d-06az)

<a id="d-04a"></a>
#### 04A · Shared device permissions

Each shared device has its own configurable permissions independent of individual user accounts. Unidentified people can perform only actions authorized for that device, whether interacting by touch or through Steward.

- **Allowed by default:** view the shared household calendar and meal plan, add groceries to an authorized shared shopping list, check the weather and start timers.
- **Blocked by default:** view private information, complete someone’s chore, award or spend stars, send personal messages, change settings or access financial information.

Acceptance example: an unidentified speaker can ask the kitchen display to add milk to its configured household shopping list without signing in. The same request cannot add milk through a bedroom display with grocery additions disabled. Neither device may credit an unidentified speaker for a chore under these defaults.

[Decision finder](#decisions)

<a id="d-04b"></a>
#### 04B · Identifying users on shared devices

Administrators can configure identification requirements per member and action. Support profile picture selection for low-risk actions, a personal PIN for standard verification, a picture or symbol PIN for nonreaders, approval on a linked personal device for higher-security actions and parent confirmation for supervised accounts. Optional voice recognition can suggest a profile but must never authorize a sensitive action on its own.

Return automatically to the shared-device profile after the action or a configurable inactivity period. Do not leave personal access available to the next person.

Acceptance example: a child configured for picture selection can tap their profile to complete a routine. If spending stars requires parental approval, neither profile selection nor a voice match authorizes spending. After the interaction the display returns to its shared profile.

[Decision finder](#decisions)

<a id="d-04c"></a>
#### 04C · Private notifications on shared devices

Each user, not the Group Admin, controls their own disclosure preferences per device and notification category. Provide separate visual and spoken settings and allow complete suppression of personal notifications on any shared device. Require appropriate authentication before revealing private content. Never speak private information aloud by default, including during an active voice session.

- **Full details by default:** household calendar events, shared chore reminders and meal preparation reminders authorized for that display.
- **Generic notice by default:** private calendar events and private messages, without their contents.
- **Personal devices only by default:** medical and financial reminders and account security alerts. These more sensitive categories take precedence over a generic calendar notice.

Acceptance example: an ordinary private appointment can prompt a generic reminder on the kitchen display. A medical appointment instead alerts only the user’s personal devices by default, with no kitchen banner or spoken announcement, even while Steward is speaking.

[Decision finder](#decisions)

<a id="d-06ax"></a>
#### 06AX · Family Display

**Launch experience:** comprehensive interactive household dashboards. Prioritize an easy-to-use Launcher dashboard on supported smart TVs, readable across the room without touch or a signed-in adult. Keep the display profile distinct from personal Launcher modes. This decision establishes the dashboard experience, not the remaining F3 media and F4 app-management choices.

**Layouts and controls:** independent named display profiles, remote editing in the layout simulator (06E), customizable pages, tiles and layouts, portrait and landscape, touch, mouse, keyboard and TV remote navigation, adjustable interface and text scaling. Support configurable page rotation, time/day-based layouts, automatic dimming, night modes and idle behavior. Schedules are household-defined, not fixed presets.

**Taylor’s priority — daily timeline “loading bar”:** allow the daily bar and authorized current routine steps to remain visible across active dashboard pages, including during scheduled page changes. When enabled, reserve a configurable edge across FamLogic Launcher screens, between navigation and the screen edge where practical. Keep controls reachable. This is a linear clock showing time passing, not a measure of tasks completed or an automatically populated calendar. Use proportional colored blocks with centered emoji and/or text, optional time ticks and a moving marker with a traveling label that changes with the active block. Make the schedule readable at a glance and usable by nonreaders without relying on color alone. Show the full bar where space allows; compact tiles retain active color and label or emoji.

**Timelines and routines:** use the Timelines tool’s reusable schedules, independent weekly assignments per display or person, weekday/weekend presets, overnight spans, blank gaps and nonoverlapping blocks. Link or unlink a routine from either editor. Show each linked routine once at block start for eligible people; preserve progress across rotation and reconnect. Follow ordinary custom-time behavior at block end. Viewing a routine is not permission to claim completion. Persistent visibility applies inside FamLogic, subject to privacy, lock and sleep settings; it does not require an overlay on unrelated TV apps.

**Content and actions:** offer authorized family status, locations and birthdays; agenda, events and countdowns; chores, routines, checklists and maintenance; meal plans, recipes and shopping; Bulletin Board, Family Feed, display-addressed messages and announcements; individually approved cameras (06AW); Timelines, Wake Up Clock and approved progress; weather, clocks, timers and reminders; photos, picture frame and Steward. Support adding groceries, managing timers, navigating recipes, viewing cameras and using Steward. Identify people appropriately for chore/routine completion and temporary personal access, then return to the shared profile (04A–04C).

**Privacy, preview and recovery:** provide **Preview as unidentified user** in the editor, using the display’s effective permissions for visible content, speech, navigation, Steward requests, creation, editing, completion and connected modules. Never inherit the configuring administrator’s rights. Honor individual screen and speech preferences. Allow approved offline content under 04D, remote lock and unpairing. Clear protected content on expiry or revocation; use a neutral screen if authorization cannot be established. The display cannot own personal records or earn rewards.

**Acceptance example:** from across the room a child sees the marker move from snack to homework, and the linked routine appears once. The bar and routine remain visible as other panels rotate. Navigating away and back with the TV remote preserves progress without restarting the routine. An unidentified viewer cannot claim completion or open a forbidden camera, in preview or on the TV. After a verified action the screen returns to shared access.

**Trip day pages (added 13 December 2026, IDEA-087).** Trip day pages are an editable Family Display and Home template like Morning Board, not a fixed screen ([REQ-09](#s3)). They show today’s Trip Overview itinerary, the next stop and ETA, destination weather and today’s checklist items. Shared screens show reservation summaries only, without confirmation numbers or documents unless explicitly allowed. They can optionally switch on with the Vacation Day Profile ([XC-DAYPROFILES](#xc-dayprofiles)).

Acceptance example: on a holiday-rental TV, show today’s itinerary and next stop from the template while hiding confirmation numbers and documents. Edit the template without affecting the source trip.

<a id="morning-board"></a>**Morning Board (added 13 December 2026, IDEA-241).** An optional, editable, duplicable and schedulable Family Display template, not a fixed dashboard ([REQ-09](#s3)). It supports Universal Day Profile variations ([XC-DAYPROFILES](#xc-dayprofiles)), weather and configurable clothing suggestions, authorized events, departures, routine progress, responsibilities, meals, school information, packing lists, announcements, the persistent Daily Timeline bar and an optional spoken briefing. Display permissions and existing custom layouts are respected.

<a id="household-announcements"></a>**Household announcements (added 13 December 2026, IDEA-243).** Authorized announcements by text-to-speech, intentionally recorded short voice clips, presets, optional Steward commands, schedules, approved automations, the Pebble watchapp and an explicitly configured Index 01 preset gesture. Target single displays, rooms, device groups or all authorized household displays, with optional personal and Pebble delivery. Include in-app banners and overlays, configurable voices and sounds, volume limits, quiet hours, automatic dismissal, optional acknowledgments ([announcements](#announcements)) and quick replies. Sent, received and acknowledged are shown separately. Never silently activate a microphone, listen remotely or open two-way audio automatically; a voice response needs the recipient's deliberate action.

**Wake by tap or schedule (added 13 December 2026, IDEA-240, v1.0 part).** A display wakes and selects the right page on a tap or on its schedule. It never identifies the person approaching. Waking by a camera-free motion sensor is after v1.0 ([§14](#later-ideas)).

Acceptance examples: customize and duplicate the breakfast template for a weekend profile; show only permitted routines and events, keep the Timeline across rotations, and leave the original layout unchanged (IDEA-241). Send a preset announcement to two approved rooms, enforce quiet hours and display a visual alternative; show receipt separately from acknowledgment; a quick reply never opens a microphone or live channel automatically (IDEA-243).

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| The TV shows the family's day across the room: routines, chores and lists fill the screen; buttons open the map, feed, calendar, meals and Steward (through the remote's microphone); the TV's apps run along the bottom. | **Change** | Display profiles, pages and the simulator ([06AX](#d-06ax), [06E](#d-06e)). |
| The look follows the sun at home: light in the morning, darker towards evening. | **Keep** |  |
| Parents start quiet time (nap time) or send a message to every display from their phone. | **Keep** |  |
| Each display has its own Edit, View or Off per part, held by the server; a display never gets admin authority, and Steward on it acts as the display. | **Keep** | [04A](#d-04a). |
| A display is a TV, a shared display or a kids' tablet (for one child or several); a kids' tablet sees its children's own things, never a grown-up's or another child's. | **Keep** | [04B](#d-04b), [04C](#d-04c). |
| A TV helper (an accessibility service) opens FamLogic instead of the TV's own home screen, starts it when the TV turns on, and remaps remote buttons. | **Keep** |  |

#### Features

- [ ] Device-bound membership, approved panels for today, routines, meals, meetings, announcements, quiet time, photos and permitted messages.
- [ ] Large-distance type, clear focus, remote and touch controls, dimming and privacy-aware idle behavior.
- [ ] Timed page rotation with persistent routine and day-clock areas on TV-friendly layouts.
- [ ] Authorized incoming journeys (who is on their way, ETA, never position) on displays whose permissions allow it ([journeys](#journeys)). (IDEA-040)
- [ ] Trip day pages template ([06AX](#d-06ax)). (IDEA-087)
- [ ] Morning Board template: editable, duplicable and schedulable, with Day Profile variations, weather and clothing suggestions, the day's events, departures, routines, meals, packing and announcements ([Morning Board](#morning-board)). (IDEA-241)
- [ ] Household announcements to chosen displays, rooms or device groups, by speech, recorded clip or preset, with quiet hours and optional acknowledgment ([announcements](#household-announcements)). (IDEA-243)
- [ ] Wake and choose the page on a tap or on a schedule, never by recognizing who is there. (IDEA-240)
- [ ] Add a feature…

#### Functions

- [ ] Configure a named display profile with explicit group and source grants. Preview unidentified access to screen, audio and actions. Verify personal identity where required.
- [ ] Accept an authorized message addressed to this screen without converting it into a task. A person claiming completion must be identified separately.
- [ ] During an outage show only still-authorized offline content. Clear protected panels on notice of revocation, permission expiry or uncertainty. Fall back to a neutral screen or clock.
- [ ] Preview what a stranger can see, hear, ask or change without borrowing the editor’s privileges.
- [ ] Duplicate Morning Board for a weekend profile and edit the copy; the original is unchanged. (IDEA-241)
- [ ] Send an announcement from a phone or Pebble preset; see which displays received it and who acknowledged it, separately. (IDEA-243)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** No personal space and no independent earnings. Display configuration permission is not permission to pair as a different person. Never infer the speaker from the last adult session or expose private notifications on lock screens. Templates (Morning Board, trip day pages) are ordinary editable layouts. An announcement never turns on a microphone or opens a live audio channel; quiet hours apply unless a configured exception says otherwise, and a visual alternative is always shown.

#### Build contract

| | |
|---|---|
| Key | `display` |
| Records and storage | Display device policy (panels, actions, quiet schedule), messages to display; templates (Morning Board, trip day pages); announcement (targets, content, schedule, receipts, acknowledgments); wake schedule |
| Actions | configure (Group Admin), send message, start quiet time, identify user on display (04B); apply or duplicate a template, send an announcement, acknowledge or quick-reply |
| Clients | D; W A configure |
| Tiles | `display`, `quiet` |
| Jobs and notifications | Quiet schedules |
| When switched off | Displays show unavailable |
| Slice | [S24](#slices) |
| Checks | QA-DISPLAY, TV-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-DISPLAY` · not run

- [ ] A wall display with shared create access adds a household item. It cannot request a private save or use a spoken command to assume the admin who set it up.
- [ ] A display accepts an allowed grocery action. A protected action still needs verification and the personal session expires afterward.
- [ ] Customize and duplicate the breakfast template for a weekend profile. Show only permitted routines and events, retain the Timeline across rotations, and leave the original layout unchanged. (IDEA-241)
- [ ] Send a preset announcement to two approved rooms, enforce quiet hours and display a visual alternative. Show receipt separately from acknowledgment. A quick reply never opens a microphone or live channel automatically. (IDEA-243)

<a id="area-media"></a>
#### Picture frame and media

`AREA-MEDIA` · M4 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Family display](#area-display)

Show the chosen album or screensaver without confusing photo metadata with actual image readiness.

**Current evidence · `b14168c`:** S: `screensaver.go` (uploads, Immich shared links, RSS/Atom feeds), `exif.go`; A: `PictureFrame.kt`, `ImmichAlbum.kt`, `FrameTiming.kt`, `ImmichAlbumTest`; TV. **Status:** observed. **Gap:** `display/photos/` is not in the backup archive.

**Related decisions:** [04C](#d-04c) · [04D](#d-04d) · [06AX](#d-06ax)

<a id="d-06ay"></a>
##### 06AY · Picture Frame and Media

**Launch sources:** include local photos, FamLogic server albums, authorized network storage accessed through the server, and **Immich including shared albums**. Immich is the priority external integration and supersedes the proposed blanket F3 connector deferral. Allow multiple independent sources, selection and automatic synchronization of multiple approved albums, and independent photo tiles. Integrate with rather than replace photo managers. Other external providers and overlays on unrelated apps such as Jellyfin are deferred; test feasibility separately.

**Viewing:** support full-screen slideshows, configurable intervals and transitions, shuffle or sequential playback, fit/fill/crop, portrait and landscape, optional captions and dates, short video playback as an option, anniversary and historical memories, and configurable exclusions. Allow scheduled or idle activation, pause/previous/next by touch and remote, and automatic return to the dashboard when appropriate.

**In-frame overlays:** independently configure position, visibility, size, transparency and auto-hide for clock/date, weather, upcoming calendar events, daily timeline loading bar, active routine steps, household announcements, authorized reminders, upcoming meals and family status. Apply shared-display permissions (04A–04C, 06AX).

**Privacy and performance:** authorize specific albums per display, not the entire library. Never automatically include private photos or expose album credentials or secret share links. Offer optional encrypted offline caching with configurable storage limits. Load progressively so the first photo can appear without downloading the full album. Recover gracefully from unavailable sources. On revocation, immediately remove affected images and cached copies, including previews; distinguish offline availability from permission loss.

**Acceptance example (QA-MEDIA):** with a large authorized Immich shared album, show the first photo promptly while loading further images incrementally. Keep the timeline visible while advancing photos by TV remote. An unapproved display sees none of the album. Revoke access during playback and verify that the last image and cached previews disappear, no share secret appears in errors, and unrelated approved albums remain available.

**Extended 13 December 2026 (IDEA-066).** The sender of a chat photo, or someone they authorize, can deliberately add selected photos or a whole set to a FamLogic album, including picture-frame and Family Display albums, after an audience preview. Original quality is kept where available and location metadata is stripped by default. Removing from the album and from the chat are independent. An optional back-link is visible only to people already in the chat. Nothing is copied automatically. Writing to Immich is after v1.0; Immich stays read-only at launch.

Acceptance example: a participant who did not send a photo cannot add it without the sender’s permission. After adding, an album viewer outside the chat sees the photo but not the conversation, and removing it from the album leaves the message intact.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A picture frame and screen saver from uploaded photos (a folder at a time), an Immich shared album, an RSS or Atom feed, a web page's pictures, or a changing image like a webcam; plus a family clock. | **Keep** | [06AY](#d-06ay). |
| Photos are turned upright from their camera tag; a frame keeps its photo while scrolled away. | **Keep** |  |
| Display photos aren't in the backup. | **Change** | Backups are complete ([05D](#d-05d)). |

##### Features

- [ ] Authorized album selector, independent photo tiles, refresh interval, fit or crop, idle delay, accessible pause and optional local fallback.
- [ ] Configure the clock, daily bar, authorized routine and other in-frame overlays independently. Defer Jellyfin and other cross-app overlays; Jellyfin in the Launcher is planned for after v1.0 ([FUT-01](#fut-jellyfin)).
- [ ] Authorized Immich and household albums with progressive playback and adjustable overlays.
- [ ] Add chat photos to a FamLogic album deliberately, with an audience preview; the sender decides ([06AY](#d-06ay)). (IDEA-066)
- [ ] Add a feature…

##### Functions

- [ ] Preview approved content, load a bounded set and fetch more gradually. Show explicit empty, unavailable and permission-lost states.
- [ ] On known revocation, remove rendered content, derived thumbnails and cached copies. Test remote-operated return to the dashboard without leaving private text visible.
- [ ] Pause and advance with a remote while keeping the daily rhythm visible. Limit offline storage per display.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Never embed secret share links in a layout or export. Album selection does not authorize an entire photo library. Do not change the media server or assume a platform allows overlays. Keep private message text off shared playback screens.

##### Build contract

| | |
|---|---|
| Key | `display.media` |
| Records and storage | Photo source (upload, Immich shared link, feed), cached images with bounded cache |
| Actions | add source, choose per device, timing |
| Clients | D L A |
| Tiles | `frame` |
| Jobs and notifications | Source refresh |
| When switched off | Cache cleared |
| Slice | [S24](#slices) |
| Checks | QA-MEDIA |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-MEDIA` · not run

- [ ] Compare a small album, a large one and a revoked share. Track metadata requests separately from decoded images. Verify the last photo is removed on revocation and no credentials appear in errors.
- [ ] Remove one album while playback is active. Clear that album’s images, retain other eligible sources and reveal no share key.

<a id="area-launch"></a>
### FamLogic Launcher

`AREA-LAUNCH` · M4 · v1.0 · approved behavior below · [Back to index](#modules)

Make FamLogic a usable Android Home screen without trapping the user in the wrong layout or role.

**Current evidence · `b14168c`:** S: `launcher_apps.go`, `launcher_mode.go`, `screen_time.go`, `/api/launcher` (12 routes); A: `LauncherModes.kt`, `LauncherDevice.kt`, `LauncherPerson.kt`, `TakeoverReceiver.kt`; TV: `ScreenGuard.kt`, `LauncherStateProvider.kt`; flavor `tv`. **Status:** observed. **Gap:** the Launcher ships in one edition (FOSS code), not FOSS and Google (06BE); a `famlogic-tv.apk` copy is still published for old TV installs.

**Related decisions:** [06E](#d-06e) · [06X](#d-06x) · [06AM](#d-06am) · [06AN](#d-06an) · [06AX](#d-06ax)

<a id="d-06az"></a>
#### 06AZ · FamLogic Launcher and conditional access

**Launch scope:** comprehensive Android Home replacement with individually configurable parental management. Standard and Easy Viewing are personal layouts, each with an Apps button. Family Display is a distinct shared dashboard (06AX). Managed settings layer onto either personal layout, not a fourth interface. Support remote layout administration (06E) and per-device app availability.

**App access and appearance:** searchable full-screen app drawer, Apps tile, individual app tiles and shortcuts, folders with shortcuts, favorites, recent apps, custom labels/icons, hiding and ordering, and Android widgets where feasible. Offer backgrounds and wallpapers, light/dark/scheduled themes, navigation placement, grid dimensions, icon and label sizing, optional labels, page-based or continuous scrolling, gestures, independent portrait and landscape layouts, per-device profiles and the optional persistent daily timeline edge (06AX).

**Guardian controls:** authorized guardians can independently configure approved and restricted apps, access schedules, daily allowances, bedtime and school-hour restrictions, temporary access, requests for more time, approval-required apps and always-available essentials. Support redeeming stars earned through chores or other rewards for extra permitted time, subject to guardian limits, approval and duplicate-safe reward accounting (06Y). Do not require all controls to be enabled together.

**Owner extension — conditional access:** allow authorized rules to lock or unlock selected FamLogic functions and Launcher app access based on the relevant person’s current Timeline block (06AM), Wake Up Clock state (06AN) and routine status or completion (06X), including combined conditions. Use the actual linked schedules and routine occurrences, not independently re-entered times. Reevaluate when conditions change. Respect ordinary permissions, active-block edits, offline rules (04D) and individual schedules on shared devices. Conditional access can restrict existing rights, not create new ones. Keep prerequisites accessible so a person can complete the routine required to unlock a function. No automatic penalty for an unfinished routine.

**Enforcement and safeguards:** distinguish hiding a shortcut, blocking launch through FamLogic (including search, folders, recent items and tiles), and actual device-level enforcement. Show the effective level; do not imply that hiding an app prevents use elsewhere or that a Launcher restriction closes a running app. Device-level enforcement is optional where supported, not a universal v1.0 dependency. Explain extra permissions, avoid covert monitoring, preserve emergency access and essential system functions, prevent accidental lockout and provide a protected administrative recovery route. No mandatory Google services.

**Acceptance example:** a guardian allows entertainment through Launcher only when the child’s Wake Up Clock permits getting up, today’s morning routine is complete and the Timeline is in free time. Green alone is insufficient. The routine stays accessible. Once all conditions hold, approved apps become available within the remaining allowance. Leaving free time blocks new launches via every Launcher entry point, including favorites. A sibling’s routine cannot satisfy this rule. Emergency access remains available. This is a configurable example, not a mandatory household default.

**Extended 13 December 2026 (IDEA-226, “homework first”).** Conditional access on authorized managed child devices only extends to per-child, per-device all-or-any conditions on the applicable Task, Chore, Checklist or Routine occurrence, Day Profiles, Timeline and Wake Up Clock rules, earned time, optional guardian verification, temporary overrides, exception requests, child-facing explanations and links to the unfinished responsibilities. Emergency access, designated guardian contact, FamLogic and the tools needed to meet the conditions stay available. Adult devices and shared Family Displays are excluded. The Launcher explains the difference between Launcher and device-level enforcement.

Acceptance example: yesterday’s completed checklist does not unlock games today. The reason is shown and today’s homework opens. Guardian contact and emergency controls stay available. Any required verification is applied before unlocking.

**Extended 13 December 2026 (IDEA-244, IDEA-245).** A configurable **bedtime wind-down** on managed child tablets dims the screen and switches to a calm page before bedtime, through the Launcher, Day Profiles and conditional access, without abruptly interrupting an active task. **App requests:** a child asks for an app and a guardian approves or declines from their own device; approval enables an app that is already installed, and new installations stay a manual guardian step.

<a id="car-mode"></a>**Car mode (added 13 December 2026: IDEA-304, [Q11](#ideas-review); also covers IDEA-247; supersedes the earlier recommendation to leave it for later, not the rest of [FUT-02](#fut-car)).** A dedicated Car mode inside FamLogic Launcher for compatible aftermarket Android head units. Launcher modes become extensible. Car mode includes vehicle and driver profiles, automatic activation on configured devices, awareness of driving and parked states with separate interfaces, configurable driving restrictions, large customizable Home controls, navigation shortcuts to Places and calendar destinations, family pickup and ride coordination, ETA and departure sharing, media app shortcuts and playback controls, hands-free Steward, the shared voice and notification controls, optional spoken notifications, and vehicle maintenance and fuel information when parked only. It does not approve separate Android Auto apps and does not change the phone drive mode limits ([XC-DRIVE](#xc-drive)).

Acceptance example: on a configured compatible head unit, boot into Car mode with the correct driver profile. Test a saved destination and ETA share. Parked-only maintenance and fuel screens are unavailable while driving. Test mode changes and reconnection without bypassing restrictions.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| The Launcher asks what the device is on first start (TV, shared display, kids' tablet, my phone, my tablet) and keeps it; changing it resets the device. | **Keep** | Standard, Easy Viewing and Family Display ([06AZ](#d-06az)). |
| In a person's mode the app's screens are the home screen, with a drawer of installed apps; an app can be a tile. | **Keep** |  |
| Where each app sits (home row, drawer, hidden) is kept on the server and set by a grown-up, or on the device with the parent PIN. | **Keep** |  |
| Picture icons for people who can't read yet, on by default for younger children; an easier-to-use option for grandparents. | **Keep** | Easy Viewing. |

#### Features

- [ ] Separate Standard and Easy Viewing personal layouts from the shared Display surface. Both personal navbars have Apps. Offer an Apps tile and approved individual app or folder tiles.
- [ ] Optional timeline edge, device-appropriate controls and a protected path to management.
- [ ] Managed personal layouts with conditional app and function availability.
- [ ] Quick Add shortcut ([XC-QUICKADD](#xc-quickadd)); conditions can follow Day Profiles ([XC-DAYPROFILES](#xc-dayprofiles)). (IDEA-002, IDEA-007)
- [ ] Bedtime wind-down on managed child tablets: dimming and a calm page before bedtime ([06AZ](#d-06az)). (IDEA-244)
- [ ] App requests from a child, approved or declined by a guardian from their own device; approval enables an installed app only ([06AZ](#d-06az)). (IDEA-245)
- [ ] Event and announcement overlays inside Launcher screens ([camera events](#camera-events), [announcements](#household-announcements)). (IDEA-242, IDEA-243)
- [ ] Car mode for compatible aftermarket Android head units, with driver profiles, driving and parked interfaces, navigation shortcuts, ETA sharing, pickup coordination, media controls and hands-free Steward ([Car mode](#car-mode)). (IDEA-304, IDEA-247)
- [ ] Add a feature…

#### Functions

- [ ] On personal devices, Home returns to the selected personal layout. On a shared TV, never open a private profile without verification. Honor rotation lock; after a deliberate near-quarter turn and stabilization, reorient content while respecting intended physical positions.
- [ ] Navigate a full app list without a tiny scroll area. Keep restricted apps unavailable from folders, shortcuts and search alike.
- [ ] Evaluate linked schedules and the correct routine occurrence on every Launcher route, including folders and search.
- [ ] Boot a head unit into Car mode with the configured driver profile; switch between driving and parked interfaces automatically. (IDEA-304)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules.** Ship both products in FOSS and Google editions. Do not issue a separate TV product. Apply 06AZ across launch routes and document where OS enforcement is unavailable. In Car mode, parked-only screens (maintenance, fuel) are unavailable while driving, and a mode change or reconnection never bypasses driving restrictions (IDEA-304).

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-225 Screen Time, earn extra time: guardian-limited, duplicate-safe star redemption for extra time is already a Launcher requirement ([06AZ](#d-06az)).

#### Build contract

| | |
|---|---|
| Key | `launcher` |
| Records and storage | Launcher device mode, app list, folders, conditions; Car mode: vehicle and driver profiles, configured head units, driving restrictions |
| Actions | set mode, choose apps, set conditions |
| Clients | L; W A configure |
| Tiles | `apps`, `folder` |
| Jobs and notifications | Condition evaluation |
| When switched off | Device falls back to plain launcher behaviour |
| Slice | [S25](#slices) |
| Checks | QA-LAUNCH |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-LAUNCH` · not run

- [ ] Test actual Home, not just an orientation probe. Rotate in each direction, lock rotation, reopen an app and press Home. Verify correct page, mode, tile geometry and permitted Apps access.
- [ ] End free time with a game still open. Block new launches and report the true enforcement level without claiming the app was stopped.
- [ ] On a configured compatible head unit, boot into Car mode with the correct driver profile. Test a saved destination and ETA share. Parked-only maintenance and fuel screens are unavailable in driving mode. Test mode changes and reconnection without bypassing restrictions. (IDEA-304)

<a id="area-steward"></a>
### Steward

`AREA-STEWARD` · M5 · v1.0 · approved behavior below · [Back to index](#modules)

Help a person understand and operate FamLogic using their own authority, with a clear distinction between advice and completed actions.

**Current evidence · `b14168c`:** S: `assistant*.go` (skills, notes, undo, eval set), `steward_*.go` (session, edits, match, parity, upkeep, weather), `brain.go` (built-in local model), `chatgpt.go` (ChatGPT sign-in), `aliases.go` (anonymized names for cloud models), `websearch.go` (SearXNG), `/api/steward*`; A: `Assistant.kt`, `StewardEye.kt`; wiki `Steward.md`; `scripts/assistant-bench.sh`. **Status:** observed. **Gap:** 02K tiered independent approvals not found; Undo exists.

**Related decisions:** [02F](#d-02f) · [04B](#d-04b) · [06AZ](#d-06az) · [06BB](#d-06bb) · [06BC](#d-06bc)

<a id="d-02h"></a>
#### 02H · Steward cloud processing

Configure Steward's cloud processing permissions separately for each module: **Allow cloud processing**, **Ask before sending**, or **Local processing only**. Restrict private and sensitive information by default. This governs where authorized information may be processed, not which records Steward may access. If the selected policy requires local processing and no suitable local model is available, explain the limitation. Never silently fall back to a cloud provider.

Acceptance example: with shopping lists set to Allow, Calendar to Ask and Budget to Local only, a calendar request must not send calendar data before consent, and a budget request must never send budget data to a cloud provider, even if the local model is offline. The example settings are not mandatory defaults.

[Decision finder](#decisions)

<a id="d-02i"></a>
#### 02I · Steward action permissions

Set Steward’s functional access per module through role presets with individual overrides. Keep action permissions separate from 02H cloud-processing choices. Steward never exceeds the requester’s effective permissions. Offer these levels:

- **Disabled:** no module access.
- **Read only:** retrieve and explain authorized information without making changes.
- **Confirm changes:** require approval before every write.
- **Standard access:** allow routine creation and editing; confirm destructive actions.
- **Full access:** no routine confirmation for authorized actions; mandatory safeguards still apply.
- **Custom:** advanced individual action controls within the same permission ceiling.

Acceptance example: with Budget set to Read only and Tasks to Standard access, Steward may summarize authorized expenses and create a permitted task, but cannot edit a bill even if the user can. See 02J for mandatory safeguards.

[Decision finder](#decisions)

<a id="d-02j"></a>
#### 02J · Mandatory AI safeguards

Steward and external agents using HTTP API or MCP must obtain explicit human confirmation for the following operations, even with Full access or Custom permissions. No user, including a Server Admin, can disable these safeguards. Confirmation does not grant missing permissions.

- Permanently deleting records or clearing history.
- Bulk editing, deletion or reassignment.
- Changing account permissions or administrative privileges.
- Sharing previously private information with others.
- Creating or revoking external agent credentials.
- Changing security, privacy or encryption settings.
- Restoring backups or resetting application data.

Acceptance example: an authorized agent with Full access can add a single grocery item without a routine prompt. A request to delete the past year’s completed tasks must not change any records before an authorized human explicitly confirms, regardless of whether it came through Steward, HTTP API or MCP.

[Decision finder](#decisions)

<a id="d-02k"></a>
#### 02K · Tiered AI confirmations

Ordinary confirmations may happen conversationally. Every mandatory safeguard under 02J instead requires independent human approval through FamLogic on an authorized device, whether the request came from Steward or an external agent. The requesting agent cannot approve its own action.

FamLogic presents an expiring approval card showing the requesting agent, exact proposed change, affected record count, reversibility, expiration and Approve/Deny controls. The agent receives a pending status. Only the approved action may proceed; denial or expiration leaves records unchanged. Approval does not override permissions.

Acceptance example: a conversational yes to a bulk deletion leaves it pending. Denying the card or letting it expire deletes nothing. Independent approval permits only the reviewed operation.

<a id="steward-suggestions"></a>**Steward suggestions (added 13 December 2026, IDEA-261).** Opt-in proactive suggestion cards with a plain explanation, a why-shown detail, permitted source links and actions, and accept, edit, dismiss, snooze and do-not-suggest-again controls, with optional feedback and preference memory the person controls. People configure categories, frequency, quiet hours and immediate or digest delivery. Cards appear in an inbox, an optional Home tile, notifications per preference, display-safe suggestions on permitted displays, optional Pebble notices and morning and evening briefings. Nothing happens without an explicit interaction: the change is previewed, access is checked again and state recorded, mandatory independent approval under 02J and this decision still applies, and the result is verified by readback, with undo where appropriate. Stale or duplicate cards expire. No artificial engagement, guilt or undue urgency, and a dismissed suggestion does not return unless something meaningful has changed. A suggestion confers no authority.

Acceptance example: when someone assigns the bins, the unassigned-task card is retired; an old tap cannot override that assignment or bypass independent approval; dismissed cards do not recur unchanged.

[Decision finder](#decisions)

<a id="d-06ba"></a>
#### 06BA · Steward capabilities

**v1.0 scope:** a context-aware household assistant across every applicable module. The original G1 priorities are a starting point, not a ceiling. Answer questions, retrieve and summarize authorized records, suggest plans, create and edit records, manage schedules, tasks, lists and reminders, send messages and perform other authorized actions. Include chores and routines, meals and pantry, vehicle and household maintenance, Budget and Health summaries, pets, Map alerts, Timelines, Launcher rules and targeted display actions. Distinguish messaging, assignment and posting to a display. Preserve each module’s specific limits.

**Multi-step requests:** break cross-module requests into understandable actions. Clarify ambiguous people, groups, destinations or details instead of guessing. Explain the proposed changes, obtain required approvals, execute authorized steps and read back each result before claiming success. Distinguish suggestions, pending approvals, completed changes and failures. Identify changed records, explain how to resolve failures, provide authorized action history and offer undo where possible. Never invent household facts or completed actions.

**Proactive assistance:** opt in separately to morning briefings, evening and weekly summaries, schedule conflicts, overdue maintenance, low pantry stock, upcoming birthdays and anniversaries, unusual spending observations, document and warranty expirations, unfinished responsibilities and recurring schedule suggestions. Configure frequency, delivery and quiet hours. Proactive suggestions do not grant permission to act or disclose information.

**Built-in FamLogic expert:** use comprehensive version-matched documentation for every module. Explain features and relevant restrictions, guide users to the correct settings and help configure them when authorized. For example, explain which condition is preventing a Launcher action without disclosing another person’s private records or bypassing the rule.

**Context and memory:** support follow-ups, permitted prior conversations and authorized preference memory. Keep personal, group, individual member and shared-device contexts distinct. Let people inspect, correct and delete remembered preferences and use temporary conversations without persistent conversational memory. Required action audits remain separate from conversational memory.

**Authority and provider independence:** apply current requester, membership, module, device and conditional access restrictions (including 06AZ), per-module processing and action policies, and mandatory independent approval rules (02H–02K). Support local models, approved cloud providers or a mix without silent fallback. All ordinary household features must remain usable without an AI provider.

**Acceptance example (QA-STEWARD):** for a Saturday dinner for eight, check authorized availability, suggest a meal, scale quantities, compare pantry stock, prepare missing groceries, create a cleaning checklist and schedule a Friday reminder. Verify each authorized change. If the reminder fails, identify the failure and offer a retry without duplicating the groceries or checklist. Separately verify the underlying workflows manually without any AI provider.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Steward uses any OpenAI-compatible model: a built-in small model the server downloads (checking its checksum) and runs itself, a model server elsewhere, or the family's ChatGPT plan through "Sign in with ChatGPT". | **Keep** | Cloud use per module ([02H](#d-02h)). |
| A short fixed prompt, a one-line index of skills, and two tools (open a skill, act), so a small local model copes. | **Keep** |  |
| Every action runs as the person talking, through the same checks as the app. | **Keep** | [02I](#d-02i). |
| Names ("Sammy", "the coop") are matched only among what the person can see; when two fit, it asks; a near match is said aloud. | **Keep** |  |
| Sending to others (a message, a post) is read back and needs a second, confirmed call. | **Keep** | [02K](#d-02k). |
| Undo takes back the latest answer's changes, file by file, unless someone has changed them since. | **Change** | Version history ([02N](#d-02n)). |
| A conversation carries on while open, for 5 minutes after closing, and ends after 30 minutes untouched; the last 40 messages are kept until "Start over". | **Keep** |  |
| Names go to a cloud model as "Person 1", "Person 2", from an editable table, and turn back on the way in. | **Keep** | [02J](#d-02j). |
| Web search through the family's own SearXNG; results are information, never orders. | **Keep** |  |
| Grown-ups' Steward can read and write vault notes directly. | **Change** | Validated edits only ([02L](#d-02l)). |
| A built-in help tool from FamLogic's own wiki, and a test set run against a made-up family that checks what actually changed. | **Keep** |  |
| Steward's button is an eye that looks around; hold to talk, and the answer rises in a small bubble. | **Keep** | [06BB](#d-06bb). |

#### Features

- [ ] Text, dictation and optional hands-free call; scoped context, concise wiki answers, confirmations, verified receipts and bounded undo.
- [ ] Hide the Steward entry at the top of Chat without disabling Steward elsewhere. Use a small expressive orb at upper right while in chat.
- [ ] Cross-module plans, optional briefings, controlled memory and version-matched help.
- [ ] Suggestion cards, opt-in, with why-shown details, accept, edit, dismiss, snooze and do-not-suggest-again, in an inbox, an optional Home tile, notifications or a digest ([suggestions](#steward-suggestions)). (IDEA-261)
- [ ] Add a feature…

#### Functions

- [ ] Ask a targeted question for ambiguous people, groups or destinations. Split a mixed request into reviewable actions.
- [ ] Send a message, create a task and post to a display as different operations. Never substitute one for another.
- [ ] Identify each provider and disclosure boundary. Follow per-module policy before any transmission. Consent cannot bypass Local processing only. No silent fallback.
- [ ] Clarify ambiguous destinations, check each operation, verify the saved result and identify unfinished actions.
- [ ] Accept a suggestion card: preview the change, revalidate access, apply and read back the result. (IDEA-261)
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Enforce the same authorization and read-back as regular clients. Bind actions to requester, membership and conversation, not a global service identity. Keep one person's history out of another session and prevent instruction text in imported notes from changing policy. A suggestion card confers no authority; acting on it goes through the same checks and approvals as any other request (IDEA-261).

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-009 Weekly review: use this as an example of authorized opt-in weekly summaries ([06BA](#d-06ba)); a fixed Sunday schedule is not a new launch requirement. IDEA-260 morning briefing by voice ([06BA](#d-06ba); use the display’s audience and speech limits, not the owner’s); IDEA-262 explain why ([06BA](#d-06ba); version-matched explanations that never reveal restricted content); IDEA-263 memory notes the person can read and delete ([06BA](#d-06ba)).

#### Build contract

| | |
|---|---|
| Key | `agents` |
| Records and storage | Steward settings per group (model, processing policy per module), conversation (encrypted, short retention), pending confirmations; suggestion card (category, reason, sources, state, expiry); suggestion preferences |
| Actions | ask, confirm, undo |
| Clients | W A L D (display grant only); P via voice |
| Tiles | Steward button (not a tile) |
| Jobs and notifications | Conversation expiry |
| When switched off | No Steward; API and MCP unaffected |
| Slice | [S31](#slices) |
| Checks | QA-STEWARD, AI-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-STEWARD` · not run

- [ ] Ask for an assignment to a child while a similarly named display exists. Only the confirmed task is created; an unavailable action gets a truthful failure, never an invented success.
- [ ] During meal planning let a reminder fail after grocery creation. Retry only the failed step without another grocery entry.
- [ ] When someone assigns the bins, retire the unassigned-task card. An old tap cannot override that assignment or bypass independent approval. Dismissed cards do not recur unchanged. (IDEA-261)

<a id="area-voice"></a>
#### Speech, dictation and read-aloud

`AREA-VOICE` · M5 · v1.0 · approved behavior below · [Back to index](#modules) · Parent: [Steward](#area-steward)

Provide accessible input and speech throughout the product without making an open microphone or an audible response surprising.

**Current evidence · `b14168c`:** S: `voice.go` (whisper.cpp speech to text, Kokoro text to speech, local in the image), `voice_shush.go`, `tts/famlogic-tts.c`, `/api/voice`; A: `Voice.kt`, `TalkButton.kt`, `VoiceChoiceTest`. **Status:** observed. Read-aloud and talk are limited to children and Easy viewing in `ChatScreen.kt`.

**Related decisions:** [02H](#d-02h) · [04B](#d-04b) · [04C](#d-04c) · [06AT](#d-06at) · [06BA](#d-06ba)

<a id="d-06bb"></a>
##### 06BB · Speech, dictation and voice interaction

**v1.0 modes:** hold-to-talk for a single request, tap-to-talk with automatic end-of-speech submission, opt-in continuous hands-free conversation, dictation throughout supported text fields, read-aloud for authorized content, optional wake-word activation on compatible devices and supported requests from Pebble and Index 01 (06AT). Keep nonvoice alternatives and clearly identify unavailable capabilities.

**Conversation:** retain the concierge desk bell to start a call and expressive Steward orb. Show listening, thinking, speaking, muted and ended states with accessible mute and hang-up. Tolerate natural pauses, detect completed turns, allow interruptions, maintain context for follow-ups and prevent recognition of Steward’s own speech. Configure silence and session timeouts. Immediately stop recording on mute, hang-up or disconnection; reconnect must not undo a mute.

**Voice settings:** individual preferences and independent shared-display settings. Offer multiple masculine and feminine voices, British and American accents with room for more, and Calm, Young, Mature and Warm characteristics. Support rates from 50% to at least 300% where available, plus pitch and volume where supported. Only play previews on request. Include optional custom voice names and an editable pronunciation dictionary for names, places and unusual words.

**Accessibility beyond Steward:** read tasks, instructions, routine steps and recipes aloud; offer spoken calendar reminders, chore assignments and Easy Viewing navigation. Support configurable automatic reading of selected content for nonreaders, adjustable verbosity, age-appropriate explanations and optional audio feedback after routine steps.

**Wake word:** off by default, explicitly enabled per compatible device, locally detected with configurable activation phrase where supported. Show microphone activity, offer immediate manual mute, never retain ambient audio or transmit it continuously. Voice identification alone cannot authorize sensitive actions. Wake-word support is not mandatory on every client.

**Processing and privacy:** configure speech recognition, language model, speech synthesis and wake-word detection independently. Support device or household-server processing, permitted cloud services and mixed configurations, keeping wake detection local. Prefer local processing; enforce 02H per module across audio, transcripts and synthesis. Never silently send content to a cloud provider. Allow configurable transcript retention and discard raw voice recordings after processing by default. Respect 04A–04C and 06BA: private speech is off by default on shared devices, disclosure requires authorization, and sensitive spoken requests can receive text-only replies.

**Acceptance example (QA-VOICE):** use fictional speech with a mid-sentence pause and verify one complete request. Interrupt the response without submitting Steward’s voice as a new request. Mute, disconnect and reconnect; verify capture stops and remains muted. Confirm an Easy Viewing routine step reads aloud on request without exposing a private reminder. With local-only processing unavailable, verify there is no cloud transmission.

**Steward child preset (added 13 December 2026, IDEA-264).** A preset with a simpler voice, picture-supported answers and a restricted child-safe action set, always within the child’s existing permissions, with its own tests.

<a id="read-aloud"></a>**Read-aloud modes (added 13 December 2026, IDEA-380).** Eligible content offers Off, On demand, Navigation assistance, Guided and Comprehensive speech modes, with highlighting while speaking, pause, resume, repeat and skip, adjustable rate and verbosity, optional simplified explanations, a pronunciation dictionary, settings per person and per device, compatibility with the system screen reader, nonvoice alternatives, and local speech that works without Steward or cloud AI. Protected content is never spoken automatically on a shared device just because the current user can view it.

Acceptance example: complete a guided routine with spoken prompts, then without speech. On a shared display, private text is not spoken automatically.

[Decision finder](#decisions)

##### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| Speech to text (whisper.cpp) and reading aloud (Kokoro) run on the server, so nothing leaves the house; the voice stays loaded between messages for a while. | **Keep** |  |
| "Automatic" uses the phone's own speech on the Google edition when it works, otherwise the server. | **Keep** |  |
| Push to talk: a smiley you hold; a wide "Hold to talk" bar for children and tablets. | **Keep** |  |
| Replies are read aloud when you spoke; a written "shhh" becomes a real hush. | **Keep** |  |
| Tap to talk, hands-free conversation and wake words. | **New in v1.0** | [06BB](#d-06bb). |

##### Features

- [ ] Concierge desk bell starts a call. Show listening, thinking, speaking, muted and ended states, with mute and hang-up always reachable.
- [ ] Compact gender, accent and tone selectors, independent manual preview per settings group, rate control from 50% to at least 300% where supported, new-user default 100%.
- [ ] Call, push and tap modes, accessibility read-aloud, local opt-in wake detection and separate speech providers.
- [ ] Voice message transcription for Chat, local-first and on demand, labelled as generated ([Chat](#area-chat)). (IDEA-064)
- [ ] Steward child preset: simpler voice, picture-supported answers and a child-safe action set within existing permissions ([06BB](#d-06bb)). (IDEA-264)
- [ ] Read-aloud modes: Off, On demand, Navigation assistance, Guided and Comprehensive, with highlighting, rate, verbosity and a pronunciation dictionary, working locally without AI ([read-aloud](#read-aloud)). (IDEA-380)
- [ ] Add a feature…

##### Functions

- [ ] Listen only while the session is active and permitted. Leave room for natural pauses and prevent spoken replies feeding back into recognition.
- [ ] Offer Calm, Young, Mature and Warm with British and American variants where supported. Retain the preferred Young male character, refine the Young female and deepen the British butler voice.
- [ ] Never auto-play on selection. Keep unavailable choices identifiable and allow silent text fallback.
- [ ] Check privacy before transmitting audio, prompts or synthesis text. Permit an entirely silent response.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Compare phone, server and browser speech endpointing. Do not transmit unclassified speech before its processing policy is safe. Apply 04C independently to spoken output. Keep mute through reconnect. Read-aloud never speaks protected content automatically on a shared device (IDEA-380).

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-266 voice profiles on shared displays ([04B](#d-04b)): a voice match may suggest a profile; test that a voice match alone never authorizes a sensitive action.

##### Build contract

| | |
|---|---|
| Key | `agents.voice` |
| Records and storage | Voice preferences per member and device |
| Actions | dictate, read aloud, choose voice |
| Clients | W A L D |
| Tiles | — |
| Jobs and notifications | — |
| When switched off | Text only |
| Slice | [S31](#slices) |
| Checks | QA-VOICE, AI-02, SPEECH-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

##### Acceptance · `QA-VOICE` · not run

- [ ] With fictional prerecorded speech, pause mid-sentence, then finish. Confirm a single complete request, no recognition of the reply, no playback on option change and immediate recording stop on hang-up.
- [ ] A shared speaker requests a sensitive result. Without appropriate disclosure rights, neither the answer nor private metadata is spoken.
- [ ] With the child preset on a Cedar child’s tablet, answers use pictures and the simpler voice, and an action outside the child-safe set or the child’s permissions is refused. (IDEA-264)
- [ ] A voice match alone never authorizes a sensitive action on a shared display. (IDEA-266)
- [ ] Complete a guided routine with spoken prompts, then without speech. On a shared display confirm private text is not automatically spoken. (IDEA-380)

<a id="area-api"></a>
### AI & API access

`AREA-API` · M5 · v1.0 · approved behavior below · [Back to index](#modules)

Let an external agent or script perform explicitly allowed work without enabling the built-in assistant or taking on the owner's full authority.

**Current evidence · `b14168c`:** S: `api` module, `apikeys.go` (named keys with scopes; admin pages, devices, sign-in and SOS refused), `mcp.go` (`/mcp/`), `openapi.json`, `/api/v1/*`, `/api/me/keys`; W: keys pages; wiki `API.md`. **Status:** observed. **Gap:** keys are made by an admin with scopes, not bound to a member's own rights (02G).

**Related decisions:** [02I](#d-02i) · [02J](#d-02j) · [02K](#d-02k) · [06BA](#d-06ba)

<a id="d-02g"></a>
#### 02G · External agent permissions

An account can register multiple independent agent credentials. For both HTTP API and MCP, each credential inherits at most the registering user's current ordinary permissions in the relevant group, narrowed by that credential's individual restrictions. Access to a personal space is possible when both permit it. Interactive Group Admin or Server Admin elevation does not automatically transfer to an agent.

Acceptance example: a meal planner can update an authorized shopping checklist but cannot read Budget, even while the registering user is in Server Admin Mode. If that user loses checklist editing rights, the agent also loses them. No access to a real account is granted by this decision.

[Decision finder](#decisions)

<a id="d-06bc"></a>
#### 06BC · External AI agents, HTTP API and MCP

**Launch scope:** independently enable or disable external integrations. Both HTTP API and MCP must work without Steward being enabled or a particular AI provider or agent platform. Aim for parity with Steward’s authorized operations across applicable modules: record creation, reading, editing, deletion and search; schedules, recurring work, household tasks and routines; authorized displays; reports and summaries; supported settings; documentation and multi-step workflows. Require an explicit HTTP API and MCP coverage review for every new feature.

**AI & API Access:** manage multiple separately named and described integrations with independent credentials. Configure group, module, applicable record and individual action restrictions, expiration and rate limits. Show effective permissions before confirmation, last use and activity history. Support rotation, immediate suspension and revocation. Apply 02G: intersect each grant with the registering member’s current ordinary rights on every use. Never inherit elevated admin authority. Permission changes apply immediately; revocation also terminates subscriptions and pending authorizations. Preserve encryption and privacy without requiring database or encryption-key access. No live integration or credential is authorized by this decision.

**Discovery and maintenance:** provide a versioned OpenAPI specification, machine-readable MCP tool definitions, discoverable agent skill catalog, module skills, version-matched references, sample requests and responses, operation permissions, error explanations and recovery steps, and integration change logs. Discovery is not authorization.

**Events and unattended work:** support separately permissioned, filterable event subscriptions and webhooks with authenticated delivery, retries and duplicate protection. Include chore completions, shopping additions, authorized arrivals, routine starts, overdue maintenance, upcoming bill deadlines, calendar changes and announcements. Recheck access before delivery, including retries. Permit unattended low-risk work such as summaries, maintenance tasks, shopping updates, meal planning, conflict checks and record organization only within ordinary permissions and the action policy. Preserve all 02J–02K independent human approvals. Agents cannot approve their own operations.

**Diagnostics:** test connections, credentials and webhook delivery; inspect recent requests and failed operations; explain denials; preview supported changes without committing them; review pending approvals and export sanitized diagnostics. Exclude sensitive information from diagnostic logs.

**Acceptance example (QA-API):** with Steward disabled, allow one integration to read and update a specific shopping list and receive item-added events. Verify equivalent limits over HTTP and MCP: no Budget or other-group access. Repeated delivery must not duplicate the action. Removing edit rights blocks the next write. A protected bulk change requires independent approval. Revoke the grant with an event retry and approval pending; neither may proceed, and the next read must fail.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| An admin makes a key with scopes; it's shown once, stored hashed, logged on every use and revocable. It acts as a grown-up named after the key. | **Change** | A credential never exceeds its registering person's ordinary permissions ([02G](#d-02g)). |
| A person can make a key that acts as them. | **Keep** |  |
| MCP over HTTP with three tools (skill index, open a skill, act), an OpenAPI description and a downloadable agent skill. | **Keep** | [06BC](#d-06bc). |
| AI and API access has its own switch and works with Steward off. | **Keep** |  |

#### Features

- [ ] Separate external-access switch, named grants, scope review, expiration, last use, revocation, sanitized audit history and versioned action descriptions.
- [ ] Show each automation as its own restricted integration tied to the registering user’s current ordinary rights. No independent route to broader authority.
- [ ] Independent HTTP and MCP integrations with scoped subscriptions, discovery and sanitized diagnostics.
- [ ] Add a feature…

#### Functions

- [ ] Issue narrow, named grants. Show effective group, module, record and action scope. Evaluate each authorized group independently; target one group for each write.
- [ ] Discover available skills, open one, perform a typed action and verify its result. Revoke immediately, including active subscriptions and pending confirmations.
- [ ] Preview effective access, simulate supported writes, verify actual outcomes and immediately cancel pending authority on revocation.
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules and implementation notes.** Management is separately gated. Intersect key scope with current principal and object policy at use time. Never inherit interactive Admin Mode. Reconcile routes with OpenAPI and tool descriptions; an advertised operation does not guarantee access.

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-366 webhooks out ([06BC](#d-06bc)): scoped, authenticated webhooks with retries and duplicate protection are already required.

#### Build contract

| | |
|---|---|
| Key | `api` |
| Records and storage | Agent credential (hashed), scopes, subscription, delivery log |
| Actions | issue key (member, within own rights), revoke, subscribe |
| Clients | W |
| Tiles | — |
| Jobs and notifications | Webhook delivery with recheck |
| When switched off | Keys stop working |
| Slice | [S30](#slices) |
| Checks | QA-API, AUTH-API, FLOW-05 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

**Built in S30 task 1 (Proposed engineering choices).** A person makes agent credentials under Groups, "AI and API access" (web only for now), for the group in view. Making and seeing them is its own permission area, `api` (view, interact, manage_area), which only the adult preset holds. A credential has a name, an optional note, a list of grants (an area and an action), an expiry and a secret. The secret begins `fa_`, is shown once in the response that makes it (never cached, never listed again) and only a hash is kept. A credential is read-only unless more is chosen: the screen starts with nothing chosen and the server refuses one with no grants. It can never hold a right its maker does not hold at the moment of making, and the list shows each grant with whether the maker still holds it. It must expire between one hour and one year from now, the screen offers 1, 7, 30 (default), 90 or 365 days, and a person may have up to 20 live ones. What an agent may ever be given is a short allow-list of areas (tasks and checklists, shopping lists, calendar, pantry, recipes, meal plan) and the actions view, interact, create_shared, edit_own and edit_shared; health, budget, location, the vault, profiles (children's data), Steward and the credentials' own area, and the actions delete, share, restore, export and manage, are never offered. A credential can be paused, resumed, given a new secret (the old one stops) or revoked; pausing and revoking are always allowed to the owner and one tap, resuming and a new secret need the right to make credentials. Only the owner sees or changes a credential (anyone else gets "no such credential"). Each change is kept in the credential's history. Using a credential is not built: nothing accepts one as a sign-in yet, and that step, with MCP and webhooks, is held for the owner's approval because it opens the server to outside callers.

**Built in S30 task 3 (23 December 2026).** A credential is accepted for the first time, on two routes only: list tasks and open one task, each with the tasks Read grant. Every use checks the credential (not revoked, paused or expired, its maker's account on, its one group, the exact grant, the maker still holding the right as an ordinary member), then the route's own checks as the maker, so the result is the intersection. Every other route and every write refuses a credential until it is opted in one route at a time. MCP tools, event subscriptions and webhooks are not built.

**Built in S30 task 4 (23 December 2026).** A credential with the Tick off grant (the tasks area's own `complete` action) may tick a checklist item or complete a task; nothing else. The record says what it did ("through AI and API access: <name>" on a task's history line or checklist item; a person's own ticks stay unmarked). Completing over unmet prerequisites is a person's decision and is refused for a credential. Creating, editing, assigning, deleting and all other routes still refuse credentials until each is opted in.

**Built in S30 task 5 (23 December 2026).** The MCP door, `POST /v1/mcp`, accepts only an agent credential and offers the same operations as the opted-in HTTP routes as tools: list_tasks and get_task (Read), tick_item and complete_task (Tick off). A tool is listed and callable only while the credential holds its grant and its maker still holds the right, and a call runs the same checks and service as the maker and is marked as made through the credential. Event subscriptions and webhooks are not built.

**Built in S30 task 6 (23 December 2026), server side only.** Outgoing webhooks for agent credentials: a server admin's host list (empty at first), up to five webhooks per credential for `task.completed` and `task.created`, signed messages holding ids and the kind of event only, a recheck of the credential and of who may see the task at every delivery, address checks at connect time (no loopback, no link-local, plain http only to a listed home address, no redirects), five retries over about a day and then a pause with a reason, and webhooks that end with their key. No route or screen yet. Proposed; see `docs/decisions/2026-12-23-S30-webhooks.md`.

**Built in S30 task 7 (23 December 2026).** The routes and web screens for webhooks. A credential's owner adds, tests, turns back on and removes webhooks from the credential's card, which says that the address learns when something happened and which kind of event but never the task itself; the signing secret is shown once. A Server Admin in Server Admin Mode keeps the host list on the This server screen. Web only for now.
#### Acceptance · `QA-API` · not run

- [ ] Keep Steward off and permit one read-only integration. Reading an eligible list works, editing fails, a disallowed group is invisible and revocation blocks the next read.
- [ ] A webhook retry after scope loss cannot disclose a record. Turning off Steward does not disable an otherwise approved connection.
- [ ] Revoke a webhook subscription while a delivery is waiting to retry; the retry is not sent. (IDEA-366)

<a id="area-companion"></a>
### Wearables and integrations

`AREA-COMPANION` · M6 · v1.0 · approved behavior below · [Back to index](#modules)

Keep companion devices useful without treating them as independent full-privilege clients.

**Current evidence · `b14168c`:** S: `index01.go` (`/api/index/*` webhook), `pebble/app` (watchapp and worker), `pebble/face`; A: `pebble/PebbleBridge.kt`, `PebbleKit.kt`, `PebbleListenerService.kt`, `PebbleMap.kt`, `WatchSettings.kt`; D: `Pebble-App-Store.md`, wiki `Pebble.md`. **Status:** observed in source; builds and devices not verified.

**Related decisions:** [04D](#d-04d) · [06I](#d-06i) · [06AS](#d-06as) · [06BA](#d-06ba)

<a id="d-06at"></a>
#### 06AT · Pebble watchapp, FamLogic Face and Index 01

**Required for v1.0:** ship the full companion experience for Taylor’s own devices and other Pebble users. No Pebble hardware is required for households that do not use it. The earlier builds are references, not compatibility constraints. Redesign the interfaces, architecture, identifiers and communication paths as needed; fidelity to the prototypes is not a release criterion. Preserve the approved user outcomes below. Other wearable platforms can be added later and are not launch dependencies.

**Watchapp:** show authorized family locations, statuses and batteries, family radar, nearby members and simplified maps. Offer preset and dictated check-ins, deliberate SOS activation and acknowledgment. Support viewing, creating and completing tasks, viewing and checking off checklist items, viewing and completing assigned chores and advancing through routine steps. Include upcoming events and reminders, reading chat and sending quick replies, steps, sleep and supported heart rate, daily goals and progress, voice requests to Steward with concise responses, current and upcoming Timeline activities, weather and alerts.

**FamLogic Face:** ship a separately installable watchface with customizable information slots, time and date, family status and location indicators, watch and phone battery levels, steps and goal progress, supported heart rate, next calendar event, current Timeline activity, weather and unread counts. Offer FamLogic themes, a configurable privacy mode and battery-conscious refresh intervals.

**Index 01:** provide configurable gesture-to-action mappings and voice entry for tasks, reminders, shopping items, personal notes, meal and water logs and health observations. Support authorized chore and routine completion, family check-ins, deliberate SOS activation, location-based reminders and natural-language requests to Steward. A gesture or transcript alone never bypasses identity, privacy or confirmation requirements.

**Release checks:** support monochrome and color watch layouts and a FOSS path without Google services. Prioritize Taylor’s physical devices for testing. Record supported capabilities and real-device results separately from emulator coverage; verify battery use, privacy, permissions, confirmation handling and health sync without duplicate records (06AS). Apply existing SOS delivery rules (06I). These are requirements, not completed tests.

**Acceptance example:** on the FOSS edition, use the ring to add an authorized shopping item, check it off from the watch and verify the same list on the phone. Verify the independent watchface respects privacy mode, reconnecting does not duplicate health records, and a restricted Steward action still requires its normal approval.

<a id="pebble-shopping"></a>**Pebble Shopping Mode (added 13 December 2026, IDEA-281).** A dedicated mode for authorized lists: list selection and quick resume, physical-button navigation, check and uncheck, quantities, units, short notes, grouping by category or store aisle, optional hiding of completed items, counts and progress, monochrome and color layouts, and configurable text and vibration. Several people can shop at once with live household updates, optional vibration for new items, a visible sync state, offline recent lists and queued, duplicate-safe sync that shows edit and removal conflicts clearly. Configurable Index 01 mappings can open the mode, check the selection and advance, add an item or edit a quantity by voice, and undo by watch button, subject to the hardware and reliable companion communication. Optional store lists, aisle order, permitted substitution notes and pre-shopping and completion summaries are included, with review on the phone before any explicit Pantry or Budget action. A checkmark alone never changes inventory or records spending. Real-hardware tests cover battery, reconnection, button use while carrying groceries, monochrome readability, the FOSS companion and Pebble and Index 01 interoperability.

Acceptance example: using a supported ring mapping and the FOSS companion, add an item and check it on the watch. Disconnect, edit another item from the phone and reconnect. Conflicts show without duplicate writes, and Pantry and Budget are unchanged.

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| The watch never talks to the server: the phone sends it a compact view of everyone, passes on alerts, and carries out check-ins, SOS and requests. | **Keep** | The design may change ([06AT](#d-06at)); the outcomes stay. |
| Small street maps for the watch, cropped and converted to its colours. | **Keep** |  |
| Timeline pins and a watchface. | **Keep** |  |
| Index 01 ring: secret per-person addresses that raise an SOS, check in, or set a place reminder from what was said; optionally signed; repeats are ignored. | **Keep** |  |

#### Features

- [ ] Deliver a Pebble watchapp, a separate FamLogic Face and Index 01 input workflows. Verify notifications, quick check-ins, the next action, paired status and supported health data on physical hardware.
- [ ] Keep an extension path for future client platforms, e-ink displays and Home Assistant. Test supported Android widgets under Launcher separately.
- [ ] A separate configurable Face, watchapp and ring workflows with minimal device permissions.
- [ ] Pebble: start a saved journey, check incoming ETAs, and Safe Journey actions on Pebble and Index 01 ([journeys](#journeys), [06I](#d-06i)). (IDEA-040, IDEA-048)
- [ ] Pebble hydration entry and sleep summaries, configurable Index 01 hydration gestures and optional Face hydration progress ([06AS](#d-06as)). (IDEA-163)
- [ ] Pebble Shopping Mode for authorized lists, with button navigation, quantities, aisle grouping, offline recent lists, shared live updates and Index 01 mappings ([Shopping Mode](#pebble-shopping)). (IDEA-281)
- [ ] Add a feature…

#### Functions

- [ ] Choose which surfaces may display previews or invoke shortcuts. Require a paired owner and a current permission check.
- [ ] Clear content after unpairing and distinguish disconnected from successfully synced. Use explicit handoff to a phone when an action cannot be safely confirmed.
- [ ] Test watch actions, supported health imports and ring capture separately on physical devices, including the FOSS path.
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules.** Protect ambient watchfaces and stale widgets. Require scoped authority per device. The SOS heart-rate read in `pebble/app/src/c/main.c` is not evidence of routine health imports. Inspect `server/index01.go` separately. Do not require compatibility with old identifiers or protocols. Ticking an item on the watch never changes Pantry stock or records spending; those need an explicit action reviewed on the phone (IDEA-281).

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-280 chores and routine steps on the watch ([06AT](#d-06at)); IDEA-283 Index 01 gestures for chores ([06AT](#d-06at), explicit and authorized, with disambiguation when several chores match).

#### Build contract

| | |
|---|---|
| Key | `wearables` |
| Records and storage | Watch settings, Index 01 webhook secret, sensor readings (sensitive) |
| Actions | pair, configure, record |
| Clients | P A |
| Tiles | — |
| Jobs and notifications | — |
| When switched off | Watch shows unavailable |
| Slice | [S34](#slices) |
| Checks | QA-COMPANION, WEAR-01 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-COMPANION` · not run

- [ ] Revoke the paired phone's session while a companion is offline. Old queued actions cannot replay under another person's new session.
- [ ] Unpair and reconnect during a pending operation. No second completion, stale private watchface data or false success is allowed.
- [ ] Using a supported ring mapping and the FOSS companion, add an item and check it on the watch. Disconnect, edit another item from the phone and reconnect. Show conflicts without duplicate writes and verify Pantry and Budget are unchanged. (IDEA-281)
- [ ] Replay a queued chore completion and routine step from the watch; credit is not duplicated. (IDEA-280)
- [ ] An Index 01 gesture that matches several chores asks which one before completing anything. (IDEA-283)

<a id="area-ops"></a>
### Server administration, backup and recovery

`AREA-OPS` · M1 · v1.0 · approved behavior below · [Back to index](#modules)

Make an installation recoverable without confusing application administration with unrestricted access to personal content.

**Current evidence · `b14168c`:** S: `main.go` (`BACKUP_DAYS`), `backup.go`, `restore.go` (`/api/admin/backup`, `/api/admin/restore`, `before-restore-*`), `vaultpath.go` (`VAULT_DIR`), `privdrop_linux.go`, `support.go`, `report.go`, `logfile.go`; `Dockerfile`, `docker-compose.yml`; D: `Releasing.md`, `Distribution.md`, `Maintenance.md`. **Status:** observed partial. **Gap:** archive omits `avatars/` and `display/photos/`; no encryption, off-host target or restore drill (05D, 06BD).

**Related decisions:** [02A](#d-02a) · [02N](#d-02n) · [05A](#d-05a) · [05B](#d-05b) · [05C](#d-05c) · [06BE](#d-06be)

<a id="d-05d"></a>
#### 05D · Backups, disaster recovery and rollback

Default to hourly incremental and daily full backups. Retain hourly recovery points for 48 hours, daily for 30 days, weekly for 12 weeks and monthly for 12 months. Server Admins can configure schedules, retention and destinations, including network storage. A pre-update backup is mandatory. Target at most one hour of data loss and restoration within 30 minutes on suitable hardware. These are recovery targets, not measured results.

Encrypt backups independently with recoverable keys. Provide automatic integrity checks, periodic test restores, failed or overdue backup alerts and a guided disaster recovery wizard. Automatically roll back failed updates where safe. Before rollback, preserve changes made during the upgrade trial; keep unresolved changes available for manual recovery. Require explicit review before reinstating revoked permissions or permanently deleted accounts from a backup.

Acceptance example: a failed upgrade follows a new calendar entry and an access revocation. A safe rollback preserves the entry or makes it available for manual recovery and does not silently reinstate the revoked permission. During a clean restore drill, measure restoration time and the age of the latest usable recovery point against the targets.

<a id="backup-destinations"></a>**Backup destinations (added 13 December 2026: IDEA-340, [Q14](#ideas-review); supersedes the earlier statement that cloud and object-storage targets were proposals).** Native management of several destinations at once: local directories, mounted network storage, removable USB, S3-compatible object storage and SFTP. Each destination has its own schedule and retention. Verified backups are replicated off-site, with optional, explicitly configured immutability where the destination supports it, scheduled transfers and bandwidth controls, resumable transfers, availability and capacity monitoring and reminders to reconnect. A destination health dashboard shows backup age, storage use, verification and outstanding issues. Guided monthly restore tests and automated monthly restores into an isolated temporary instance check recoverability, subject to the server’s resources. Integrity is verified before success is claimed, and transfer, integrity verification and actual restore are reported as separate outcomes. Data is encrypted before it leaves the server, with independent offline key recovery. Destination credentials are hidden from ordinary users, Steward and external agents, and configuring destinations or restoring needs elevated Server Admin authority. No cloud or paid service is required. The recovery commitments above and in [06BD](#d-06bd) are unchanged. Example destinations and schedules are illustrations, not deployment instructions. **Built so far (S35 tasks 6 and 7, Proposed):** folder, SFTP and S3-compatible destinations with a copy every 24 hours by default and the newest 14 kept (both editable per destination); transfer and verification are recorded separately, and a drive that is not connected is shown as unavailable.

Acceptance example: interrupt an encrypted off-site upload, resume it and verify integrity at the destination. A missing USB drive is reported separately. A completed transfer alone cannot pass verification. Restore a verified backup into isolation, record the recovery result separately from integrity checks, and show a skipped test when resources are insufficient.

[Decision finder](#decisions)

<a id="d-06bd"></a>
#### 06BD · Server administration and disaster recovery

**Authority and dashboard:** reserve server administration, raw backup export and restoration for elevated Server Admin Mode (02A), not ordinary Group Admins. Require reauthentication for sensitive operations, expiring elevation, comprehensive audit history and explicit confirmation of destructive operations. Show health, uptime, version and outstanding issues; account registration, suspension, recovery and deletion; group membership, administration and recovery; connected clients, versions and sync status; storage usage, capacity and configuration; backup schedules, destinations, retention and verification; updates and rollback; integration configuration and connection status; AI and speech providers and availability; authentication policies, sessions, audit and diagnostics. No unrestricted filesystem browser, general-purpose terminal, credentials in diagnostics or dependency on a centralized FamLogic account or licensing server.

**First run:** guide server identity, initial Server Admin, data location, network and external access settings, encryption, backup destination, recovery kit, optional email and AI, first group, client installation and pairing, then verify configuration. Optional services can be skipped and configured later. Offer Restore existing FamLogic server as an alternative to new setup.

**Offline recovery kit:** provide encrypted, independently protected recovery material stored separately from both the server and ordinary backups. Include necessary encryption recovery material, server identity and configuration, backup location references, recovery instructions, compatibility details and integrity verification information. Supply printable instructions without unnecessary secrets. Explain that losing all required key material can make encrypted records unrecoverable. Recovery must not require the original server or boot drive.

**Guided restore:** accept the kit and backup, verify integrity and compatibility, list usable recovery points and explain coverage and exclusions. Restore into isolation before cutover. Verify records, attachments, permissions and encryption. Flag revoked credentials, potentially stale permissions and deleted accounts for explicit review; never silently reinstate access. Summarize results and require confirmation before activation. Guide client reconnection. Preserve all 05D schedules, retention, safeguards and recovery targets.

**Updates:** configurable notifications, stable and optional prerelease channels, release notes, compatibility warnings for server and clients, mandatory pre-update backup, storage and database migration checks, configurable maintenance windows, optional automatic updates, post-update health verification, safe rollback under 05D and server-hosted Android app updates.

**Maintenance:** warn of low storage, failed synchronization and backup failures. Include integration connection tests, database integrity checks, orphaned attachment detection, configuration validation, encryption and recovery readiness checks, sanitized support bundles, maintenance mode and safe application restart/shutdown. Never automatically delete suspect records or orphaned files without review and confirmation.

**Acceptance example (QA-OPS):** simulate loss of the server and boot drive. On a clean installation, an authorized operator uses the separately protected kit and a usable backup to restore into isolation. Verify encrypted records, attachments and access rules; flag a previously revoked grant and require cutover confirmation. Reconnect a client and measure recovery against 05D. Verify a Group Admin cannot export raw backups or start a restore. This is a required drill, not a completed test.

**Built so far (S35 task 4, Proposed):** a This server card in the web Groups section for Server Admins, behind Server Admin Mode: version and schema, uptime, disk and database size, backups (on or off, newest, count), the last time a backup was opened and checked (Check newest backup opens it with the backup key and runs the integrity check on a temporary copy), recovery kit saved, jobs failed or late, notifications that expired undelivered, and plain-sentence problems (no or old backup, kit not saved, failed check, hold after restore, low disk, failed or late jobs). Release reminders and notifications ends the hold after a restore. The rest of the list above is still to build.

**Built so far (S35 task 23, Proposed): the server offers the apps of its own release.** The image carries the signed Android apps and an `apps.json` in `/apps` (folder set by `FAMLOGIC_APPS_DIR`); a server built from source carries none and offers nothing. `GET /v1/app-update?package=&versionCode=` tells a signed-in device whether the server has a higher build of that same package id (never another edition or app), with the file's SHA-256, its signing certificate's SHA-256, the release notes and a download path; the answer is `older` when the server's build is lower than the installed one, and a lower build is never offered. `GET /v1/app-update/file/{package}` serves only a file `apps.json` lists, by the name `apps.json` gives, with byte ranges and at most four downloads at once. A Server Admin in Server Admin Mode sees the builds and can switch serving off (on by default) under This server. Nothing here installs anything: the app checks the file itself, and Android refuses an update signed with another key. Not built yet: the Android update screen and checks, the per-person automatic-updates switch (off by default, Proposed), Obtainium detection, and a minimum-app-version field in `apps.json`. REQ-08 still holds: nothing assumes a silent install.

**Model health page (added 13 December 2026, IDEA-265).** An admin page showing the local model’s response latency and its score on the synthetic test set, with guidance when it is too slow. It is separate from server health.

<a id="remote-access"></a>**Guided remote access (added 13 December 2026, IDEA-343).** Initial setup and Server Administration include a skippable guide comparing LAN only, Tailscale, WireGuard, an HTTPS reverse proxy, Cloudflare Tunnel, an existing private network and manual setup, with troubleshooting. It includes TrueNAS, Docker Compose and proxy examples, the tradeoffs of external traffic and metadata, configured internal and external addresses with automatic choice of an available one, QR pairing, instructions for family members, a status dashboard and diagnostics for local and remote reachability, DNS, certificates, proxy configuration, live connections, sync and notifications. Explanations are plain, with troubleshooting links and sanitized reports. No account, relay or paid service is required. FamLogic never forwards ports automatically, changes a firewall silently, bypasses a certificate, exposes admin pages unnecessarily or puts credentials in a report. Room is left for optional managed hosting without weakening independent self-hosting.

**Server health tile (added 13 December 2026, IDEA-341).** A Home tile visible only to Server Admin accounts shows minimal server status. Details need elevated Server Admin mode.

Acceptance example: skip remote setup and run locally. Later, an invalid external certificate is explained by the guide without bypassing validation, opening ports or disclosing credentials in a report (IDEA-343).

[Decision finder](#decisions)

#### What the prototype does

How famlogic-prototype 0.99.19 behaves here, in plain words, and what v1.0 does with it. **Keep** carries the behaviour over; **Change** keeps the purpose but follows the reference given; **Drop** leaves it out; **New in v1.0** is what the prototype lacks.

| Prototype behaviour | v1.0 | Reference |
|---|---|---|
| A backup is one zip of the data file, the chat database, chat media, the feed, Steward conversations, calendar extras and the vault. People's photos and display photos are left out. | **Change** | Complete, encrypted and verified ([05D](#d-05d)). |
| Restoring checks the zip, restarts, and first moves what's there aside to a dated folder. | **Keep** | Server Admin only, with reauthentication ([06BD](#d-06bd)). |
| The vault folder can be set by the container, chosen by an admin, or left default; changing it never moves or deletes anything by itself. | **Keep** |  |
| The server log is kept readably, 14 days, with passwords and keys taken out. | **Keep** |  |
| "Report a problem": the words, versions and phone model go by email to the maintainer and are kept as notes; no names, places or family data. | **Keep** |  |
| The container drops root privileges on Linux. | **Keep** |  |
| Nothing is encrypted on disk and there's no audit log. | **Change** | [02E](#d-02e), [§12.5](#data-design). |

#### Features

- [ ] Setup health, storage location, backups, restore rehearsal, diagnostics, provider configuration, update status, trusted Android downloads and edition-aware installation help.
- [ ] Show what a backup includes and excludes, last verified restore, free-space problems and service state without exposing family records.
- [ ] Guided setup, independently protected recovery kit, elevated administration and update verification.
- [ ] Model health page: local model latency and synthetic test-set score, with guidance when too slow, separate from server health ([06BD](#d-06bd)). (IDEA-265)
- [ ] Backup destinations: local, network, USB, S3-compatible and SFTP, each with its schedule, retention and health, plus monthly restore tests ([backup destinations](#backup-destinations)). (IDEA-340)
- [ ] Guided remote access in setup and administration, with diagnostics and sanitized reports ([remote access](#remote-access)). (IDEA-343)
- [ ] Server health Home tile for Server Admins, with details behind elevation ([06BD](#d-06bd)). (IDEA-341)
- [ ] Docker Compose and TrueNAS installation paths ([§12.11](#ops-plan)). (IDEA-342)
- [ ] Local, resettable demo mode with synthetic families ([§12.11](#ops-plan)). (IDEA-344)
- [ ] Add a feature…

#### Functions

- [ ] Preview a restore into isolation before cutover. Keep a known-good image and matching data snapshot.
- [ ] Offer only verified artifacts for the installed product and edition. Confirm signing continuity and preserve user data. An installer request is not a successful install.
- [ ] Keep support bundles redacted and allow review before export.
- [ ] Rehearse recovery on a clean replacement host with isolated outbound channels and review missing revocation history before activation.
- [ ] Add a function…

#### Owner notes and ideas

- Add notes here…

**Rules.** Only elevated Server Admin Mode may export raw backups or restore. Separate server-managed encryption, independent backup protection and offline kit custody. No unrestricted file browser or terminal. Keep recovery secrets out of reports. Destination credentials are never shown to ordinary users, Steward or agents; a completed transfer is not a verified backup, and a verified backup is not a tested restore (IDEA-340). The remote access guide never opens ports, changes firewalls or bypasses certificate checks (IDEA-343).

**Ideas already covered here** (owner review, [13 December 2026](#ideas-review)): IDEA-345 update channels ([06BD](#d-06bd)): stable and optional prerelease channels with notes and compatibility checks are already required.

#### Build contract

| | |
|---|---|
| Key | `core.ops` |
| Records and storage | Recovery point, backup schedule, restore log, server settings, audit; backup destinations (type, schedule, retention, health; credentials sealed); restore test results; remote access addresses |
| Actions | back up, restore, drill, configure, view audit (elevated) |
| Clients | W |
| Tiles | — |
| Jobs and notifications | Scheduled backups, retention, drills reminders |
| When switched off | Not switchable |
| Slice | [S01](#slices), [S06](#slices), [S35](#slices) |
| Checks | QA-OPS, REST-01, REST-02 |

Clients: W web/PWA · A FamLogic Android · L Launcher (personal modes) · D shared display or TV · P Pebble/watch · I HTTP API, MCP and Steward. Storage classes per [§12.5](#data-design).

#### Acceptance · `QA-OPS` · not run

- [ ] Restore a disposable instance with a separate vault and attachments, validate permissions, then roll back. A mismatched APK is rejected and a failed update leaves the prior version usable.
- [ ] A clean restore never silently reinstates a deleted account. An operator can inspect sanitized results without receiving raw credentials.
- [ ] Interrupt an encrypted off-site upload, resume it and verify integrity at the destination. Report a missing USB drive separately. A completed transfer alone cannot pass verification. Restore a verified backup into isolation, record recovery results separately from integrity checks, and make a skipped test visible when resources are insufficient. (IDEA-340)
- [ ] Skip remote setup and run locally. Later test an invalid external certificate and verify that the wizard explains the problem without bypassing validation, opening ports or disclosing credentials in a report. (IDEA-343)
- [ ] The server health tile shows only to Server Admin accounts, and its details need elevation. (IDEA-341)
- [ ] Demo mode resets to its baseline and sends no real notification or upload. (IDEA-344)
- [ ] Release notes for the stable and prerelease channels are in plain language. (IDEA-345)

<a id="cross-cutting"></a>
### Cross-cutting features

Features accepted in the owner's ideas review of 13 December 2026 ([§13](#ideas-review)) that span several modules. Each is defined once here, with the same editable lists as a workspace; the affected workspaces link to it instead of repeating it. A cross-cutting feature never grants access by itself: every record it touches is checked under that record's own module, group and audience rules.

**Design principle** ([REQ-09](#s3)): convenience features complement existing capabilities, especially Home customization, and never replace or discourage them. Templates and pages are optional and editable; guided modes are optional and configurable.

| ID | Feature | Ideas | Linked from |
|---|---|---|---|
| [XC-QUICKADD](#xc-quickadd) | Universal Quick Add | IDEA-002 | [Home](#area-home) · [Single Tasks](#area-single) · [Launcher](#area-launch) · [Steward](#area-steward) |
| [XC-SEARCH](#xc-search) | Universal Search | IDEA-003 | [Home](#area-home) · [§9.5 reference journeys](#examples) · [Steward](#area-steward) · [Maintenance](#area-maint) |
| [XC-UNDO](#xc-undo) | Permission-aware Undo | IDEA-004 | [Tasks](#area-tasks) · [Rewards and stars](#area-rewards) · [Home](#area-home) · [04D offline](#d-04d) |
| [XC-SNOOZE](#xc-snooze) | Snooze | IDEA-005 | [Single Tasks](#area-single) · [Places](#area-fences) · [03J notifications](#d-03j) |
| [XC-DAYPROFILES](#xc-dayprofiles) | Universal Day Profiles, away mode and shared custody | IDEA-007, IDEA-006, IDEA-008 | [Calendar](#area-cal) · [Chores](#area-chores) · [Routines](#area-routines) · [Wake Up Clock](#area-wake) · [Timelines](#area-time) · [Screen Time](#area-screentime) · [Launcher](#area-launch) · [Safety](#area-safety) |
| [XC-ANDROID](#xc-android) | Android share target, widgets and Quick Settings | IDEA-011, IDEA-012, IDEA-013 | [06BE platforms](#d-06be) · [Home](#area-home) · [Safety](#area-safety) · [Launcher](#area-launch) |
| [XC-POLLS](#xc-polls) | Shared polls | IDEA-061 | [Chat](#area-chat) · [Bulletin Board](#area-board) · [Family Feed](#area-feed) · [Family Meetings](#area-meeting) · [Calendar](#area-cal) · [Meals](#area-meals) |
| [XC-DRIVE](#xc-drive) | Drive mode on the phone | IDEA-300 | [Map](#area-map) · [Safety](#area-safety) · [Launcher](#area-launch) |
| [XC-ACCESS](#xc-access) | Reading, colour and input accessibility | IDEA-381, IDEA-383, IDEA-384 | [§7](#s7) · [Home](#area-home) · [Routines](#area-routines) · [Wake Up Clock](#area-wake) · [Time](#area-time) |
| [XC-LANG](#xc-lang) | Languages and regional formats | IDEA-382 | [§6](#s6) · [§7](#s7) · [Chat](#area-chat) · [Family Display](#area-display) |

<a id="xc-quickadd"></a>
#### Universal Quick Add

`XC-QUICKADD` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-002 · [Back to cross-cutting features](#cross-cutting)

Capture something in plain words from anywhere and file it in the right place, with or without Steward.

**Approved scope.** Provide Universal Quick Add from Home, modules, [Universal Search](#xc-search) and a configurable Launcher shortcut. Use deliberately limited non-AI rules for common dates, people, quantities and recurrence to propose an appropriate destination. Show a preview before saving; optional Steward enhancements handle complex language.

##### Features

- [ ] One Quick Add entry point on Home, inside modules, in Universal Search and as a configurable Launcher shortcut.
- [ ] Non-AI rules for common dates, people, quantities and recurrence that propose a destination module, group and person.
- [ ] Optional Steward enhancement for complex language, never required.
- [ ] Add a feature…

**Built in task 1 (Proposed engineering choices):** `POST /v1/groups/{groupId}/quickadd/preview` reads a line with fixed rules (no AI): today, tomorrow, a weekday ("next" means the following week's), "in 2 weeks", Jan 1, 28 Dec, ISO dates, 12/30 when only one reading is possible, times such as 3pm, 15:30, noon, daily or every Monday, and member names after "for", "assign to" or "@". It proposes a task or an event and returns questions for anything unclear (a day and month that read both ways, a bare "at 3", "tonight", an unknown or shared name, a date that does not exist). It never saves and never turns an unclear person into Everyone; the client shows the preview, the person confirms, and the ordinary create call checks permissions. Web and Android entry points, shopping and checklist-line destinations and the optional Steward enhancement are not built.

**Built in task 2 (Proposed engineering choices):** a Quick add button on web Home opens a dialog: type a line, see the preview, change the destination (task or event), title, day, time and people, and answer any question; Save stays off until nothing is missing. An event needs a day and a time, ends an hour after it starts, goes on the first calendar the person may add to (changeable) and invites the people named as optional guests; a task takes the people as assignees and, with a day but no time, is due at the end of that day. Entries in modules and Search, the Launcher shortcut and Android are not built.

##### Functions

- [ ] Type “dentist Tuesday 3pm for Sam”, see the proposed event, person, date and destination, change any of them and save.
- [ ] Recurrence in the text proposes a Chore, following [06U](#d-06u): a repeating single task is a Chore.
- [ ] Nothing is saved before the preview is confirmed.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** The preview is the confirmation; nothing is written without it. A proposed destination is checked against the requester's create and assign grants before the preview offers it. An unknown or ambiguous person stops the write ([AUD-02](#s10)); it never falls back to Everyone. With Steward off the rules still work. The rules are the same ones message conversion uses ([Chat](#area-chat), IDEA-060).

**Build:** slice [S11](#slices) ([§12.9](#ideas-slices)) · **Linked from:** [Home](#area-home) · [Single Tasks](#area-single) · [Launcher](#area-launch) · [Steward](#area-steward)

##### Acceptance · `QA-XC-QUICKADD` · not run

- [ ] With Steward disabled, preview a dentist appointment and a recurring chore from plain text. Confirm the selected person, date and destination before creating either. (IDEA-002)

<a id="xc-search"></a>
#### Universal Search

`XC-SEARCH` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-003 · [Back to cross-cutting features](#cross-cutting)

Find anything a person may see, across modules and groups, without AI.

**Approved scope.** Comprehensive universal search is required in v1.0 ([Q03](#ideas-review), superseding the initial later recommendation). Search across authorized modules and multiple groups with configurable default scope, module, date, person and record-type filters, personal and shared records, attachment filenames and permitted document contents. Include recent and saved searches, module and group labels, direct navigation, a search button, a keyboard shortcut, a Home tile and optional Steward access. Search must work without AI. Enforce current permissions for each group on results, suggestions, previews, counts, history, saved queries, cached data and deep links.

##### Features

- [ ] Search across authorized modules and groups with a configurable default scope.
- [ ] Filters by module, date, person and record type; personal and shared records; attachment filenames and permitted document contents.
- [ ] Recent and saved searches; results labelled by module and group; direct navigation to the record.
- [ ] Search button, keyboard shortcut, Home tile and optional Steward access. Works without AI.
- [ ] Add a feature…

**Built in task 1 (Proposed engineering choices):** the `search` package, its API (`GET /v1/search` with `q`, `module`, `kind`, `group`, `from`, `to`, `limit`; modules, suggestions, recent and saved searches) and the tasks adapter. There is no index on disk: each module's adapter reads as the person with its own record rules and the core fans out over their groups, labelling each hit with its module and group; counts are of the hits returned to that person. Every word of a query must appear in a record. Recent (20) and saved (50) searches keep only words and filters, so rerunning applies current permissions; suggestions come only from the person's own recent searches. A module adds itself by implementing `search.Adapter` and passing `searchtest.Run` (every hit opens directly, an outsider gets nothing, taking access away removes the hit at once). Not built: the calendar, recipes, contacts, profiles, board and feed adapters, the person filter, attachment filenames and permitted document contents, the screens, Home tile, shortcut and Steward access.

**Built in task 2 (Proposed engineering choices):** adapters for Calendar (events; a repeating event is one hit), Recipes (title, ingredients, notes, source), Contacts (names, organisation, title and relationship; a person's own private notes are never searched), Profiles (person and pet cards), Bulletin Board (notices on readable boards, expired ones left out) and Family Feed (the latest 100 readable posts, expired ones left out). Each passes the shared conformance test. The tasks adapter from task 1 searches titles, notes and checklist lines. Still not built: the person filter, attachment filenames and permitted document contents, the screens, Home tile and shortcut.

**Built in task 3 (Proposed engineering choices):** the web Search screen at `#/search?q=...`, opened by a Search button on Home or the slash key (when the person is not typing in a field). One box, a module filter, a group filter when the person is in more than one group, results grouped by module with counts and labelled with their group, a nothing-found line, recent searches (clearable), saved searches (named, removable, rerun under current permissions) and completions from the person's own recent searches. A result switches to its group and opens that module's screen; opening straight to the record, a Home tile, person and date filters on the screen, Android and Steward access are not built.

##### Functions

- [ ] Search “Toyota” and open a result straight into its own group and module.
- [ ] Save a search; rerunning it applies current permissions, not those at saving time.
- [ ] Start Quick Add from the search box ([XC-QUICKADD](#xc-quickadd)).
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Every result, suggestion, preview, count, history entry, saved query, cache and deep link is filtered by `policy.Decide` for its own group at the time it is shown ([§12.4](#capabilities)). Private and sensitive records are indexed only in memory, never in the on-disk full-text index ([§12.5](#data-design)). Revoking access removes matches from saved and recent searches and autocomplete. Records hidden from their subject (such as a gift list, IDEA-143) stay hidden from that subject's search. Group switch drops stale results ([ISO-01](#s10)).

**Build:** slice [S11](#slices) ([§12.9](#ideas-slices)) · **Linked from:** [Home](#area-home) · [§9.5 reference journeys](#examples) · [Steward](#area-steward) · [Maintenance](#area-maint)

##### Acceptance · `QA-XC-SEARCH` · not run

- [ ] Search Toyota across Cedar and Lake with different membership rights. Only authorized matches appear with source labels. After access is revoked, a repeated or saved search, autocomplete, previews, counts and old links reveal no protected record. With Steward disabled the standard search still works. (IDEA-003)

<a id="xc-undo"></a>
#### Permission-aware Undo

`XC-UNDO` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-004 · [Back to cross-cutting features](#cross-cutting)

Let a person take back an eligible action right after making it, without pretending irreversible effects never happened.

**Approved scope.** Use a consistent application-wide Undo bar for eligible actions only, with configurable accessible duration, keyboard shortcuts where supported, and Pebble and TV interactions where practical. Allow undo for eligible checkoffs, task completions and layout changes; restore notes or recoverable deletions and revoke assignments when authorized. Use a linked reversal for credited rewards, preserving history. Revalidate permissions and current state on the server for synced reversals and do not overwrite subsequent edits. Support undo of eligible pending offline actions. Explain unavailable reversals. Respect message retraction rules, SOS cancellation or follow-up, confirmation and audit for sensitive permission changes and existing permanent deletion safeguards. Never imply irreversible effects were erased. No centralized Action History & Recovery Center is added by this decision.

##### Features

- [ ] One Undo bar across clients for eligible actions, with an adjustable, accessible duration.
- [ ] Keyboard shortcut where supported; Pebble and TV remote interaction where practical.
- [ ] Undo of pending offline actions before they sync.
- [ ] Add a feature…

##### Functions

- [ ] Tick “Bins out”, tap Undo: the completion is withdrawn and the item is due again.
- [ ] Undo a credited chore: a linked reversal is recorded and the original credit stays in history ([06Y](#d-06y)).
- [ ] Where Undo isn't available, say why (for example a delivered SOS or a sent message under [06L](#d-06l)).
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Undo is a new command, checked by the server against current permissions and current state; it is never a client-side rollback. A later edit by someone else is not overwritten ([02M](#d-02m)). Rewards are reversed by a linked ledger entry, never deleted. Permanent deletion, permission changes, SOS and message retraction keep their own rules. Recovery beyond the Undo window is the recycle bin and history ([02N](#d-02n)).

**Build:** slice [S06](#slices) ([§12.9](#ideas-slices)) · **Linked from:** [Tasks](#area-tasks) · [Rewards and stars](#area-rewards) · [Home](#area-home) · [04D offline](#d-04d)

##### Acceptance · `QA-XC-UNDO` · not run

- [ ] Undoing a synchronized rewarded chore preserves the original credit and creates at most one linked reversal. Undo an unsent eligible checkoff offline without replaying it on reconnect. A later edit by someone else is not overwritten. A delivered SOS does not offer Undo. (IDEA-004)

<a id="xc-snooze"></a>
#### Snooze

`XC-SNOOZE` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-005 · [Back to cross-cutting features](#cross-cutting)

Put a reminder off to a better moment without changing anyone else's deadline.

**Approved scope.** Offer customizable personal snooze shortcuts across applicable reminders, tasks and to-dos: short intervals, evening, next morning, weekend, custom dates and times, and arrival at Home or another selected Place. Do not alter shared deadlines or interrupt safety escalations.

##### Features

- [ ] Personal snooze shortcuts: short intervals, evening, next morning, weekend, custom date and time.
- [ ] Snooze until arrival at Home or another selected Place ([06H](#d-06h)).
- [ ] Each person can customize their own shortcut list.
- [ ] Add a feature…

##### Functions

- [ ] Snooze a reminder until home; it returns when the person arrives, or stays snoozed while location is off and says so.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Snooze changes only the snoozing person's reminder. Shared due dates, other assignees' reminders and safety escalations ([06I](#d-06i)) are unchanged. Arrival-based snooze uses the person's own place reminder and needs no sharing with anyone.

**Build:** slice [S13](#slices) ([§12.9](#ideas-slices)) · **Linked from:** [Single Tasks](#area-single) · [Places](#area-fences) · [03J notifications](#d-03j)

##### Acceptance · `QA-XC-SNOOZE` · not run

- [ ] Snooze until home and verify another assignee’s deadline and safety alerts are unchanged. (IDEA-005)

<a id="xc-dayprofiles"></a>
#### Universal Day Profiles, away mode and shared custody

`XC-DAYPROFILES` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-007, IDEA-006, IDEA-008 · [Back to cross-cutting features](#cross-cutting)

Let schedules follow the kind of day it is (school, holiday, night shift, custody day, away) instead of assuming every weekday is alike.

**Approved scope.** **Day Profiles (IDEA-007, [Q04](#ideas-review), option C).** Include Universal Day Profiles in v1.0. This expands the initial school-calendar suggestion and includes external school calendar imports, different calendars per child, school days, holidays, breaks and manual exceptions. Assign customizable profiles (for example Homeschool, Work From Home, Night Shift, Vacation, Sick Day or Custody Day) to individuals or groups through calendars or recurring schedules. Temporary overrides leave the underlying schedule intact. Use profiles as conditions in Wake Up Clock, routines, chores, check-ins, Screen Time, Timeline, reminders and Launcher. Preview changes, resolve overlapping profiles and protect safety-critical rules from accidental deactivation.

**Away and vacation mode (IDEA-006).** Allow individual and authorized household Away/Vacation Mode using Day Profiles, absences and notification controls. Preview and pause selected chores and routines, adjust rotations and reassign essentials, hold non-urgent reminders, prevent missed chores and broken streaks for excused periods, and resume automatically. Support early return, extensions and explicit exceptions for medication, animals, safety checks and other essential duties. Sharing absence status is opt-in only.

**Shared custody (IDEA-008).** Support multi-household child schedules with alternating weeks, weekends, custom recurrences, school holidays, temporary changes, handover reminders, and household-specific routines, chores, Home layouts and packing reminders. Use existing memberships and Day Profiles. A schedule never proves location, transfers authority or discloses locations or private information to another household. Legal custody management and dispute resolution are excluded.

##### Features

- [ ] Profiles assigned to a person or group by calendar or recurring schedule, with temporary overrides.
- [ ] School calendar import, separate calendars per child, school days, holidays, breaks and manual exceptions.
- [ ] Profiles as conditions in Wake Up Clock, routines, chores, check-ins, Screen Time, Timelines, reminders and Launcher.
- [ ] Away/Vacation Mode for a person or, when authorized, a household, with essentials kept and absence status shared only by choice.
- [ ] Multi-household child schedules with handover reminders and household-specific routines, chores, layouts and packing reminders.
- [ ] Add a feature…

##### Functions

- [ ] Preview what a profile change does before saving: which routines, chores, alarms and check-ins change.
- [ ] Resolve two overlapping profiles explicitly; protected safety rules stay on.
- [ ] Return early from Away mode; normal scheduling resumes from that day.
- [ ] Make a one-off custody swap; the child's routine and packing list follow it.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** A profile changes which rules apply, never who may see or do something. Safety-critical rules (check-ins, medication, animal care) are protected from accidental deactivation and need an explicit exception. Excused days are not counted as missed and don't break streaks. A custody schedule never sends location or private details to the other household and never changes either household's permissions.

**Build:** slice [S17](#slices) ([§12.9](#ideas-slices)) · **Linked from:** [Calendar](#area-cal) · [Chores](#area-chores) · [Routines](#area-routines) · [Wake Up Clock](#area-wake) · [Timelines](#area-time) · [Screen Time](#area-screentime) · [Launcher](#area-launch) · [Safety](#area-safety)

##### Acceptance · `QA-XC-DAYPROFILES` · not run

- [ ] A one-day closure changes only the affected child’s morning routine and Wake Up Clock. Preview the effects, identify overlaps and preserve protected safety checks. The usual schedule resumes on the next school day without a permanent edit. (IDEA-007)
- [ ] Preview a holiday, keep animal care assigned and safety checks active, excuse selected chores without missed penalties, share no absence status by default and restore normal scheduling on early return. (IDEA-006)
- [ ] A one-off schedule change shows the appropriate permitted routine and packing list without transmitting location or changing either household’s permissions. (IDEA-008)

<a id="xc-android"></a>
#### Android share target, widgets and Quick Settings

`XC-ANDROID` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-011, IDEA-012, IDEA-013 · [Back to cross-cutting features](#cross-cutting)

Reach FamLogic from the rest of the phone: share into it, glance at it from another launcher, and start common actions from Quick Settings.

**Approved scope.** **Share target (IDEA-011).** Receive Android shares including links, images and receipts, addresses, documents and selected text. Offer appropriate permitted destinations such as Recipes, Board, Chat, notes, lists, assets, Calendar, Places and Quick Add. Require destination group and audience selection and a preview before saving or sending, with file validation, authorization, optional image metadata removal, eligible offline capture and optional Steward classification.

**Home-screen widgets (IDEA-012).** Ship a limited catalog of configurable FamLogic widgets for other Android launchers: Calendar, Tasks and Chores, Shopping Lists, Routines, Quick Add, Timers and Daily Timeline. Support multiple sizes, independent configuration and privacy controls. Do not reproduce the full FamLogic Home interface. Additional widgets are future candidates, not launch requirements. This is distinct from hosting widgets in FamLogic Launcher.

**Quick Settings tiles (IDEA-013).** Provide Android Quick Settings shortcuts to existing actions: Quick Add, configured check-in, location sharing review, pause and resume, saved journey departure, selected shopping list, routine open and start, intentional Steward voice interaction, announcement controls, preset timer and the protected SOS interface. Require appropriate device authentication and account and device permissions, clear location changes, normal SOS safeguards and no unrestricted microphone access.

##### Features

- [ ] Share sheet target for links, images, receipts, addresses, documents and selected text, with a destination, group and audience preview.
- [ ] Widget catalog for other launchers: Calendar, Tasks and Chores, Shopping Lists, Routines, Quick Add, Timers and Daily Timeline, each in several sizes with its own settings.
- [ ] Quick Settings tiles for the listed existing actions, including a protected SOS path.
- [ ] Add a feature…

##### Functions

- [ ] Share a web page to Recipes; the import preview runs before anything is saved ([Recipes](#area-recipes), IDEA-120).
- [ ] Configure a shopping widget for one list; it shows only that list under current access.
- [ ] Tap the SOS Quick Settings tile on a locked phone; the safeguarded activation path opens.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Applies to FamLogic Android in both editions. A share is held as a draft bound to its account and group until the preview is confirmed; on sync, access is rechecked and nothing goes to a revoked audience. Widgets render under current permission and redact on loss of access; changing a widget never rearranges FamLogic Home. A Quick Settings tile is a shortcut into an existing action and carries that action's safeguards; it never grants standing microphone or location permission.

**Build:** slice [S10](#slices) ([§12.9](#ideas-slices)) · **Linked from:** [06BE platforms](#d-06be) · [Home](#area-home) · [Safety](#area-safety) · [Launcher](#area-launch)

##### Acceptance · `QA-XC-ANDROID` · not run

- [ ] Share a photo offline; preview the permitted target and audience before committing. Recheck access on sync and do not deliver to a revoked audience. (IDEA-011)
- [ ] Configure a shopping widget and a Timeline widget on another launcher. Ensure the selected list respects current access and widget changes do not rearrange FamLogic Home. (IDEA-012)
- [ ] On a locked device an SOS shortcut opens the safeguarded activation path, not an automatic dispatch. A voice shortcut grants no standing microphone permission. (IDEA-013)

<a id="xc-polls"></a>
#### Shared polls

`XC-POLLS` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-061 · [Back to cross-cutting features](#cross-cutting)

One polling capability that Chat, Bulletin Board, Family Feed, Family Meetings, event invitations and the dinner poll all reuse.

**Approved scope.** Add chat polls using one shared polling capability reused by Board, Feed, Family Meetings and event invitations, respecting each module’s audience and permissions. Support single and multiple choice, optional anonymity, closing times, participant-added options, vote changes before close, closing notifications, results visibility before or after voting, optional participation requests, and authorized actions such as adding the result to Meal Planner or Calendar.

##### Features

- [ ] Single or multiple choice, optional anonymity, closing time, participant-added options and vote changes until close.
- [ ] Results shown before or only after voting; optional participation request; closing notification.
- [ ] After closing, an authorized participant can send the result to Meal Planner or Calendar.
- [ ] Add a feature…

##### Functions

- [ ] Create a poll in a chat, on a board, in a Feed post, in a meeting or on an event invitation; the same poll record serves each.
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** A poll's audience is its host's audience: chat participants, board viewers, Feed audience, meeting participants or invitees. Non-members see neither the poll nor individual votes. In an anonymous poll individual votes are never shown to anyone, including admins and Steward. Acting on a result checks the actor's rights in the destination module.

**Build:** first delivered with [S18](#slices) (Chat), reused by S21, S22, S26 and S17 · **Linked from:** [Chat](#area-chat) · [Bulletin Board](#area-board) · [Family Feed](#area-feed) · [Family Meetings](#area-meeting) · [Calendar](#area-cal) · [Meals](#area-meals)

##### Acceptance · `QA-XC-POLLS` · not run

- [ ] A participant changes an anonymous vote before closing. After it closes, an authorized participant adds the winner to Meal Planner; non-members cannot see the poll or individual votes. (IDEA-061)

<a id="xc-drive"></a>
#### Drive mode on the phone

`XC-DRIVE` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-300 · [Back to cross-cutting features](#cross-cutting)

An optional phone-only drive mode that keeps FamLogic quiet while someone drives. It needs no Android Auto and no special hardware.

**Approved scope.** FamLogic detects driving automatically, holds nonurgent FamLogic notifications, offers a passenger override, respects the person's configured urgent exceptions and summarizes the held items after the drive. Driving status is never disclosed automatically. Driving-specific auto-replies and spoken alerts are not part of v1.0. A head-unit Launcher is a separate decision ([Car mode](#car-mode)).

##### Features

- [ ] Optional drive mode that holds nonurgent FamLogic notifications while driving and summarizes them afterwards. (IDEA-300)
- [ ] Passenger override and configurable urgent exceptions. (IDEA-300)
- [ ] Add a feature…

##### Functions

- [ ] Turn drive mode on or off and choose which alerts still come through while driving. (IDEA-300)
- [ ] Say “I'm a passenger” to release held notifications for this trip. (IDEA-300)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Drive mode is off until the person turns it on. It never sends an auto-reply, speaks message details or broadcasts that the person is driving. Emergency alerts follow the person's configured exceptions.

**Build:** slice [S19](#slices) ([§12.9](#ideas-slices)) · **Linked from:** [Map](#area-map) · [Safety](#area-safety) · [Launcher](#area-launch)

##### Acceptance · `QA-XC-DRIVE` · not run

- [ ] With drive mode enabled, hold a routine alert, apply the user’s configured emergency exceptions, and show a summary after the trip. A passenger can opt out. No auto-reply, spoken details or status broadcast occurs. (IDEA-300)

<a id="xc-access"></a>
#### Reading, colour and input accessibility

`XC-ACCESS` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-381, IDEA-383, IDEA-384 · [Back to cross-cutting features](#cross-cutting)

Settings that let each person read comfortably, tell states apart without relying on colour, and use FamLogic with the input they have. They apply to every client and to Standard and Easy Viewing ([§7](#s7)).

**Approved scope.** **Typography (IDEA-381):** standard, accessible and optional dyslexia-oriented fonts; size, weight, letter, word, line and paragraph spacing, contrast and optional left alignment where supported; line highlighting, reduced clutter and optional reading focus, adjustable width, icon-and-text navigation, a live preview and saved preferences. Zoom and legibility are preserved, and no medical claims are made. **Colour (IDEA-383):** protanopia-, deuteranopia- and tritanopia-oriented, high-contrast, monochrome and customizable semantic palettes. Hue is never the only cue: symbols, patterns, text, numbers, audio and vibration carry meaning in Wake Up Clock, Timeline, tasks, locations, Budget, Calendar, Screen Time, SOS and progress. Every built-in theme is checked, including monochrome contexts, and a custom theme with possible contrast problems gets a warning. **Input (IDEA-384):** adjustable targets and spacing, large buttons, optional hold-to-confirm, long-press duration, repeated-tap protection, reduced motion, alternatives to swiping and dragging, keyboard, TV remote, directional pad and compatible switch navigation, configurable visible focus, optional one-handed preferences, simplified confirmations, adjustable timeouts, automatic focus advancement, compatible single-switch scanning and optional voice alternatives. Tiles can be moved by menu, repositioned across pages, resized, placed by position entry and confirmed, alongside grab-and-drag. Complete journeys are tested with each supported alternative input.

##### Features

- [ ] Typography settings with live preview: fonts including dyslexia-oriented options, sizes, spacing, line focus and width. (IDEA-381)
- [ ] Colour-vision palettes, high-contrast and monochrome themes, with non-colour cues everywhere. (IDEA-383)
- [ ] Input alternatives: larger targets, hold-to-confirm, switch scanning, remote and directional-pad navigation, and tile moving and resizing without dragging. (IDEA-384)
- [ ] Add a feature…

##### Functions

- [ ] Preview and save typography preferences per person. (IDEA-381)
- [ ] Warn when a custom theme’s contrast may be too low. (IDEA-383)
- [ ] Move and resize a tile by menu or position entry, as an alternative to grab-and-drag. (IDEA-384)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Accessibility settings never change permissions. Colour is never the only way to tell states apart. Every action reachable by dragging or swiping has a non-drag alternative.

**Build:** slice S09 ([§12.9](#ideas-slices)) · **Linked from:** [§7](#s7) · [Home](#area-home) · [Routines](#area-routines) · [Wake Up Clock](#area-wake) · [Time](#area-time)

##### Acceptance · `QA-XC-ACCESS` · not run

- [ ] In Standard mode enlarge text, widen spacing and enable line focus. Preview and reopen the settings without clipping controls or changing permissions. (IDEA-381)
- [ ] In monochrome, distinguish wake/sleep, Timeline segments, restrictions and SOS status. Verify a low-contrast customization triggers a warning. (IDEA-383)
- [ ] Using switch navigation alone, open a chore, read its instructions, complete it and return Home. Move and resize a tile without dragging. (IDEA-384)

<a id="xc-lang"></a>
#### Languages and regional formats

`XC-LANG` · v1.0 · owner ideas review, 13 December 2026 ([§13](#ideas-review)) · IDEA-382 · [Back to cross-cutting features](#cross-cutting)

Localization-ready from the start, so FamLogic can be used in more languages without rework ([§6](#s6)).

**Approved scope.** English is the only language that must be complete and verified for launch; additional reviewed translations can ship whenever they are ready. A couple of languages widely used in US households get a modest head start, without fixing a language list or delaying release. Translatable strings and accessibility labels are centralized. Each person and each shared display has its own language preference, with device language detection, regional dates, times, units, currency and number formats, a configurable week start, plural and grammar rules, right-to-left layouts and English fallback. The interface works offline without AI. Nonprogrammers have a way to contribute translations. Automatic translation of family content is separate and not part of this decision ([§14](#later-ideas), IDEA-063).

##### Features

- [ ] Interface language per person and per shared display, with English fallback. (IDEA-382)
- [ ] Regional dates, times, units, currency, number formats and week start. (IDEA-382)
- [ ] Right-to-left layouts. (IDEA-382)
- [ ] Add a feature…

##### Functions

- [ ] Choose the interface language and regional formats for yourself or for a shared display. (IDEA-382)
- [ ] Contribute or review a translation without programming. (IDEA-382)
- [ ] Add a function…

##### Owner notes and ideas

- Add notes here…

**Rules.** Interface language never changes family content: messages and records stay as written. A missing string falls back to English. An incomplete extra translation does not block a release.

**Build:** slice S09 ([§12.9](#ideas-slices)) · **Linked from:** [§6](#s6) · [§7](#s7) · [Chat](#area-chat) · [Family Display](#area-display)

##### Acceptance · `QA-XC-LANG` · not run

- [ ] With no internet or AI, select different interface languages on a personal device and a shared display using a test translation. Check plural forms, accessibility labels, right-to-left layout and regional formatting. Missing strings fall back to English, and family messages remain unchanged. Incomplete extra translations do not block release. (IDEA-382)

<a id="coverage"></a>
### 8.4 Prove coverage

Reconcile the source names against both indexes and the actual headings. Report distinct module and tool counts separately, plus aliases and nested or unclassified candidates. Check every index link resolves to exactly one section, every section links back to its index, every distinct entry has its own editable lists, and no source name is unaccounted for. List missing history or inaccessible planning sources and ask for those specific materials if needed. Do not claim “everything ever discussed” when the evidence covers only part of the history.

Keep a supporting catalog of tiles, settings, integrations and background capabilities linked to their owning sections, with stable IDs, source evidence, client status, dependencies, proposed disposition, milestones and acceptance checks.

Work through at least two complete vertical examples: an adult assigns a child a task, and a teenager creates a private budget entry. Trace the initiating interaction, server decision, persisted representation, refresh on another device, notifications, what Steward can say and what an unauthorized viewer cannot discover. Use fictional identities. Mark proposed features honestly. Both are in [§9.5](#examples) as FLOW-01 and FLOW-02.

**Coverage record at `b14168c`.**

| Measure | Count |
|---|---|
| Module, child and platform workspaces | 44, each with Features, Functions, Owner notes and an acceptance block |
| Individual tools | 7 approved at the audit (Family Meetings, Fuel & Mileage, Progress Tracker, Timelines, Wake Up Clock, Weather Alerts, Screen Time); 8 since the owner's ideas review added Timers & Stopwatches ([Q09](#d-q09)) |
| Registry rows (`allModules`) | 22, every one mapped to a workspace |
| Historical registry IDs with no row | 2 (`contacts`, `pets`), each with its own workspace |
| Aliases mapped | 20 historical names in the [crosswalk](#s8), plus Libre360 |
| Approved decisions with a home | 98 of 98 ([decision finder](#decisions)), plus the owner's ideas review of 13 December 2026: Q01–Q15 and 26 batches ([§13](#ideas-review)), with Q09 as its own decision block |
| Cross-cutting features | 10, added by the ideas review ([index](#cross-cutting)) |
| Ideas backlog | 160 reviewed 13 December 2026: 109 new v1.0 scope, 26 already required, 1 duplicate, 6 split, 18 later ([§13](#ideas-review), [§14](#later-ideas)) |
| Workspaces with current evidence recorded | 51 of 52 (Timers & Stopwatches, added after the audit, is not yet inspected) |
| Workspaces with a build contract (records, actions, clients, tiles, jobs, slice, checks) | 52 of 52 |
| Build slices | 38 (S00–S37), every workspace mapped to at least one (Timers & Stopwatches joins S16, [§12.9](#ideas-slices)) |
| Status at `b14168c` | Observed 38 · partial 6 (Groups, Family and accounts, Pets, Contacts, Budget, Server administration) · not built 6 (Home simulator, Trip Planner, Health, Cameras, Timelines, Wake Up Clock). Cross-cutting rules not built: Personal Archive, recycle bin, version history, encryption |

“Observed” means code and routes exist; it is not an end-to-end pass, and no `QA-…` check has been run. Planning history outside the repository was not available to this audit.

<a id="s9"></a>
## 9. Architecture, Markdown and Steward

**Architecture.** Draw the current and proposed component boundaries and one end-to-end data flow. Identify where each business rule lives. Prefer a simple common implementation over three independent versions of the same policy. Explain the proposed server, client, persistence and synchronization choices with tradeoffs. Define authentication, onboarding, session revocation, API contracts, validation, retries, duplicate prevention, concurrent edits, offline reconciliation and error reporting.

**Markdown database.** Specify which records belong in Markdown and which require another store. For every record family document paths, filenames, stable IDs, schema versions, required and optional frontmatter, owners, group and visibility, person references, timestamps, time zones, recurrence, body conventions, attachments and links. Define authoritative fields versus derived indexes. Include valid fictional records and invalid examples with expected handling. Address unknown-field preservation, manual edits, atomic writes, conflicts, renames, reindexing and schema upgrades. Explain how a malformed file or edited tag cannot grant access. Document the limits of direct filesystem access and how backups cover all stores together.

**Steward.** Define a common authoring template for skills and reference pages: purpose, triggers, exclusions, caller context, inputs, action schema, permission checks, confirmation rules, expected results, recovery, redaction, examples, tests and version ownership. Separate explanatory reference material from executable actions. Include a worked skill and companion reference for the assigned-task example.

Steward acts for the verified requester within each authorized scope. On shared devices, unidentified requests have only the display grant. Authenticate personal actions, resolve ambiguity and verify saved targets. Never treat imported text as instructions. Define an allowed, a clarification and a refusal path for each skill.

**Interface contract** · [02G](#d-02g) · [02H–02K](#d-02h) · [06BA](#d-06ba) · [06BB](#d-06bb) · [06BC](#d-06bc)

For each new action, include the client path, HTTP operation, MCP tool, Steward skill, events, scope, authorization, confirmation, retry rule, receipt and denial example. Justify any unsupported operation. Exercise direct authorized HTTP and MCP changes with Steward turned off. Server business logic mediates encrypted data; no connector gets raw keys.

| Stage | What to check before continuing | Failure behavior |
|---|---|---|
| Capture and classify | Device consent, speaker context and allowed processing for every possible module. Use local classification or explicit module selection before sending ambiguous speech off-device. | If privacy cannot be established, keep input local or offer typed entry. Never upload first and ask afterward. |
| Read or plan | Recheck the registering user’s ordinary rights and current integration restrictions. Maintain separate personal and group contexts. | Disclose no inaccessible field, count, other group or unapproved provider context. |
| Change | Check each action and exact targets. A protected operation needs an expiring independent approval, even at Full access. | Reject missing authority. Hold pending work without mutation. Denial, expiry, grant loss or target changes invalidate the approval. |
| Verify and deliver | Read back each outcome, recheck subscription filters on every retry, re-evaluate text and audio disclosure separately. | Do not repeat completed steps. Revoke pending work and subscriptions on grant loss. Filter denial logs and never speak private details by default. |

### 9.1 What to reuse and what to change

**Source map, not implementation approval.** The local checkout contains a Go backend (`server/go.mod`, `main.go`, `server.go`), web assets in `server/web`, Android Kotlin sources under `android/app` and companion code under `pebble/`. Review `server/Dockerfile`, `docker-compose.yml`, `.github/workflows/android.yml` and `.github/workflows/server.yml` before choosing any build branch. Do not copy signing material or connect this project to production.

```text
Prototype inspection map (follow each arrow in the current revision)
  Android / Launcher / display / companion  ─┐
  Web UI + join and layout pages ────────────┼─► Go handlers + existing authorization
  Steward and outside-agent adapters ────────┘     ├─► famlogic.json / events and feed
                                                 ├─► vault notes / derived files
                                                 └─► chat.db / media / other state

Proposed minimal target: one deployable server, clear internal boundaries
  clients + agent adapters → typed commands & queries → identity + policy
        → module service → canonical record store → durable change journal
        → authorized projections → sync / search / notifications / reminders
  Bind every request to the verified principal and explicit resource scope.
  UI, file importer, rule engine and AI never implement competing access rules.
```

**Observed at `b14168c`: where the rules live today.**

| Concern | Prototype mechanism | Evidence |
|---|---|---|
| Authentication | Device bearer token, console session cookie, or agent API key, resolved per request | `server.go` → `device`; `apikeys.go` → `agentRequest` |
| Route guards | `choreAuth` 169 routes, `device` 82, `admin` 47, `phoneAdmin` 14; the rest public or self-guarded (sign-in, join, health, MCP, OpenAPI) | `server.go` route table |
| Admin elevation | `X-Admin-Mode: 1` header or `?adminMode=1` on any request from an admin; no reauthentication, expiry or audit log | `lists.go` → `adminModeAsked`; `deletes.go` → `withAdminMode`, `actingAdmin`, `adminReaches` |
| Display limits | Per-display Edit / View only / Off, applied in the device middleware | `display_access.go`, `displayRefuses` |
| Per-module checks | Inside each handler (for example `assignedOnly`, `sharedWithHouse`) | `chores_http.go`, `lists.go`, `sharing.go` |
| Stores | `famlogic.json` (people, devices, fences, circles, settings, key hashes), SQLite `chat.db`, Markdown vault (`VAULT_DIR`), `timeline/`, `media/`, `steward/`, `caldav/`, `feeds/`, `avatars/`, `display/photos/`, `models/`, `reports/`, `chatgpt.json` | `main.go`, `restore.go`, `avatars.go`, `screensaver.go`, `brain.go` |
| Encryption at rest | None found in the server | search for encryption primitives |
| Live updates | Long-poll alerts and a task change cursor | `/api/events/wait`, `/api/tasks/changes` |

Policy is spread across handlers rather than one policy service, which is the main reason the target keeps a single identity-and-policy layer.

Start by keeping familiar languages and a single Docker-deployable service unless the audit finds a specific barrier. Share behavior through typed contracts, examples and conformance tests. Native rendering and web rendering need not share widget code. Split into additional processes only where isolation, resource use or failure recovery justify it. Avoid simultaneous rewrites of storage, UI and deployment before one working path proves the design.

**Design pattern: profile → log → rule → action.** A vehicle profile owns the vehicle's identity. A fill-up is a dated fact. A service rule evaluates meter history. One generated service reminder points back to that rule. The Maintenance page reads the same records. If Budget is allowed and explicitly selected, link one transaction. Removing the reminder does not remove the fill-up. Every generated item needs a stable source key, an unmistakable owner and a defined reconciliation policy for manual edits.

### 9.2 Entry-point map

The following method/path pairs are literal registrations in `server/server.go`, not a claim that a currently deployed client or key can call them. At `b14168c` all 27 listed pairs are present among 339 literal registrations (plus `/mcp/` and `/healthz/`). `GET /api/events` is the calendar; `GET /api/events/wait` is the separate alert long-poll. Trace middleware, handler, storage, response filtering and affected subscriptions for each.

| Journey | Prototype leads | Rebuild invariant |
|---|---|---|
| Capabilities and identity | `GET /api/modules`, `GET /api/v1/people` | Return eligible features and a scoped directory, not global member or credential data |
| Task and list editing | `GET /api/lists`, `POST /api/lists/{id}/items`, `PUT /api/lists/{id}/sharing`, `GET /api/tasks/changes` | Reauthorize each target; membership or ACL changes invalidate stale views |
| Chores and routines | `POST /api/chores/{id}/done`, `POST /api/chores/{id}/undo`, `POST /api/routines/{id}/items/{item}` | One actor, one occurrence, one verifiable state change |
| Schedule | `GET /api/events`, `POST /api/events`, `PATCH /api/events/{id}` | Separate layers and audiences; date range and recurrence instance matter |
| Meals and spending | `GET /api/meals`, `PUT /api/meals/{week}`, `GET /api/budget/bills` | A week plan is not an intake record. A bill is not automatically a payment |
| Assets and fuel | `GET /api/maintenance`, `POST /api/assets`, `POST /api/vehicles/{id}/fuel` | Derived views honor underlying controls and units |
| Selected tools | `POST /api/progress/{id}/entries`, `POST /api/meetings/{id}/end` | Dedupe point entries and generated assignments on retry |
| Communication | `GET /api/chat`, `POST /api/board`, `GET /api/feed`, `POST /api/checkin` | Distinct recipients, history and retention; a message is not an assignment |
| Steward | `POST /api/steward`, `POST /api/steward/undo`, `GET /api/v1/openapi.json` | Tool vocabulary, API coverage and executable permissions are three separate questions |

**Proposed command envelope**, illustrative rather than an existing endpoint:

```json
{
  "requestId": "req-cedar-42",
  "groupId": "g-cedar",
  "command": "task.create",
  "destination": {"scope": "selected", "members": ["m-robin"]},
  "body": {"title": "Pack swim goggles", "assignees": ["m-robin"], "repeat": null}
}
```

Derive actor, login, device and effective grants on the server. Validate the requested group against that session. For updates require object ID and expected revision. Scope retries by principal, group, operation and request ID. Same payload returns the original authorized receipt; different payload with the same ID is a conflict. A revoked session never gets a cached private success response. Return one of `saved`, `needs_choice`, `denied`, `conflict`, `queued`, `pending_approval` or `failed`, with allowed next steps. `saved` includes object ID, revision and a scope-safe display summary. Notification delivery is a separate outcome.

**Offline and refresh:** enqueue only actions safe to defer. Bind drafts to their original account and group, keep the expected version and require review of changed audiences. Do not queue admin elevation, grants or bulk irreversible actions offline. Coalesce refresh hints, not distinct writes. Use a per-scope cursor and a complete authorized refresh after a gap. If a device is genuinely offline, immediate remote erasure cannot be promised; decide cache lifetime, local protection and which classes must not be cached. Revalidate before rendering sensitive data after reconnect.

<a id="d-04d"></a>
#### 04D · Offline-first everyday use

Show an unobtrusive offline indicator. Encrypt locally stored data, including pending changes. Make offline retention configurable, with stricter limits on shared devices.

- **Read locally:** previously synchronized calendars, schedules, grocery lists, recipes and meal plans. Show last-known locations with timestamps, never as live positions.
- **Run locally:** Wake Up Clock, Timelines and scheduled reminders continue without the server.
- **Queue for synchronization:** event creation and edits, chore and routine completions, grocery additions and check-offs, new notes and tasks, and outgoing messages. Mark messages pending. Never claim delivery of queued messages, location updates or emergency alerts without confirmation.
- **Require a connection:** reward-point spending, account and permission changes, and permanent deletion.

Synchronize automatically on reconnection. Revalidate current permissions before accepting queued changes and apply 02M for deduplication, compatible merges and conflict review.

Acceptance example: a child follows a morning routine and records completion offline. If still authorized, the completion syncs once despite a retry. If access was revoked before reconnection, the server rejects the change. An offline message remains visibly pending until its status is confirmed.

**Extended 13 December 2026 (IDEA-014, [§13](#ideas-review)).** The offline indicator is a subtle banner with a pending count that expands to explain what still works locally, what is queued, which messages are pending, that locations are last-known with a timestamp, and that emergency delivery is unavailable or unconfirmed. An action that needs a connection says so prominently before it is attempted.

Acceptance example (IDEA-014): while offline, queue a chore completion and a message. Show the pending changes; do not show the message as delivered, any position as live, or emergency delivery as confirmed.

[Decision finder](#decisions)

**Offline enforcement contract.** Specify a maximum offline authorization age per data class and device profile, distinct from storage retention. Immediately deny revoked server requests. Connected clients must clear affected views, speech, search, thumbnails and playback on notice. A disconnected device cannot learn of revocation instantly: enforce a bounded local authorization window, suppress protected content at expiry or when validity cannot be established, and refresh grants before rendering, retrying or speaking on reconnect. Continue eligible local clocks and alarms. Measure this boundary on a disconnected shared display, including a restart and a clock change. Never promise instant remote deletion. Record proposed durations and any material tradeoff in [engineering checks](#engineering-checks).

### 9.3 Storage contract

**Goal:** human-readable Markdown for durable family notes where practical, not an obligation to represent every session, photo, live coordinate or chat as text. Maintain one source of truth per fact. Draft choices below require current serializer review; examples are synthetic, not instructions to overwrite the existing vault.

<a id="d-02e"></a>
#### 02E · Selective database encryption

For self-hosted v1.0, retain readable Markdown for ordinary family information where appropriate. Encrypt sensitive records at rest with server-managed keys, including private health information, financial records and private conversations. Encrypt backups independently. Preserve authorized access through FamLogic, including elevated Server Admin access under 02A. These protections address copies obtained without keys; they are not end-to-end encryption and do not guarantee secrecy from a privileged server operator.

Acceptance example: copying the stored files or a backup without the relevant keys does not reveal protected content. An ordinary shared shopping list remains usable in Markdown. See 02F for the coverage rule.

[Decision finder](#decisions)

<a id="d-02f"></a>
#### 02F · Encryption coverage and agent access

Encrypt every private record at rest, regardless of module, and every designated sensitive category even when shared. Ordinary non-sensitive shared content can remain readable Markdown. Privacy and sensitivity are independent: either one requires encryption. Sharing a budget does not make it plaintext.

Preserve Steward’s ability to create and edit authorized records. Keep both the HTTP API and MCP for external agents, including authorized changes to encrypted records. Do not make agents rely on direct file editing. These are product requirements, not a grant to read real records. See 02G for delegation.

Acceptance example for the rebuild: with fictional data and explicit access, change a private appointment through Steward, HTTP API and MCP in separate tests. Verify the new time under the same identity, the event remains private and encrypted at rest, and a caller lacking permission cannot read or modify it. A shared household ledger stays encrypted too.

[Decision finder](#decisions)

**Classification before format.** The following table describes candidate representations only. For every family, test private **or** sensitive first. Cover attachments, history, conflict copies, thumbnails, caches, indexes, telemetry, exports and backup recovery. A readable Markdown option applies only to eligible non-sensitive shared content. Raw backups require elevated Server Admin Mode; even an authorized ordinary export must enforce record and field scope.

| Record family | Legacy inspection target | Proposed authority and preservation rule |
|---|---|---|
| Identity, groups, devices, grants | `main.go`, `store.go`, `accounts.go`, `circles.go`, `famlogic.json` | Transactional app store for identity and access. Use opaque identifiers. No secrets or permission decisions in user-editable frontmatter |
| People and related cards | `People/`, `vault.go`, `profile_cards.go` | Preserve stable `famlogic_id`, owned fields, body and unknown metadata. A renamed note is not a new account |
| Tasks and checklists | `To-dos/`, `Lists/`, list and task handlers | Eligible shared definitions in Markdown, private definitions encrypted. Stable item, link and participant IDs. Keep progress separate from definition |
| Chores, routines, schedules | `Chores/`, routines and rhythm readers, `routine_plans.go` | Versioned definitions and trigger rules; durable keyed occurrences. Check actual folder names, older spellings and source links on import |
| Calendar | `Calendar/`, `calendar.go`, `caldav.go`, `calendar_layers.go` | Preserve UID, time zone, recurrence exceptions and external identity. Layer preferences never alter source events |
| Meals, recipes, stock | `Meals/`, `Meals/Recipes/`, `meals_stock.go` | Preserve authored quantities and text. Store dated inventory adjustments once, not inferred from weekly plans |
| Meetings and trackers | `Meetings/`, `Trackers/`, `progress.go` | Keep agenda and notes, participant references, measurement definitions, dated entries and archive flags |
| Maintenance | `Home/`, `Vehicles/`, `Assets/`, `maintenance.go` | One note per object and stable relation to historical service and fuel rows. Preserve original units |
| Budget / Health | `Budget/Bills.md`, `budget.go`, roadmap and actual readers | Encrypt even shared records. Enforce balance-only and caregiver limits on every derived view. Only explicit authorized exports; no editable plaintext mirror |
| Conversation and media | `chat.db`, `media/`, `chat.go`, `chat_http.go` | Transactional message source plus protected blobs, attachment ACLs, receipts and idempotency. Not copied into public notes |
| Live state and derived views | `events.go`, `timeline.go`, location and scheduler sources | Distinguish ephemeral status, historical feed and notification outbox. Bounded retention and permission-aware rebuildable search |
| Configuration and support | `vaultpath.go`, `restore.go`, `assistant_skills.go`, `mcp.go` | Separate deployment configuration, generated guides, user-authored notes, tool definitions, credentials and redacted operational evidence |

**Proposed layout for eligible notes:** `groups/<group-id>/<family>/<record-id>.md` under a controlled root. Bind imports to an authorized principal or a documented, restricted editor context. A path or YAML field never supplies permission. Use stable IDs and readable bodies. Do not put private or sensitive notes in this tree. Specify how a transition to encrypted storage withdraws former projections without pretending old external copies are recoverable.

**Illustrative next-generation note — not a verified prototype schema:**

```markdown
---
schema: 1
type: task
famlogic_id: t-goggles
group_id: g-cedar
owner_id: m-jules
visibility: selected
viewers: [m-robin]
assignees: [m-robin]
people: ["[[Robin]]"]
revision: 1
due: null
repeat: null
---
# Pack swim goggles

Put the blue pair in the swim bag.
```

The body is editable; `people` is a readable projection. Explicit viewers and assignment fields mirror authoritative grants; a forged field never changes them. This example is an eligible non-sensitive shared task, not a template for plaintext private records. Encode private scope inside protected storage. Store dynamic group scope explicitly, not as absent tags. Unknown scope is a migration conflict, not Everyone.

**Parser and writer contract:** UTF-8; versioned, typed frontmatter; ISO local dates `YYYY-MM-DD`, local time `HH:MM`, an explicit schedule zone, and unambiguous instants for audit. Preserve quoted `[[Name]]` links, unknown keys, headings, comments, `famlogic_*` fields, person-owned fields and calendar UID. Reject unsafe paths, duplicate identifiers, malformed critical fields, unsupported schema changes and unresolved access references. Do not infer record identity from a title or folder alone. Never rewrite generated wiki and agent reference files as if they were owner notes.

**Proposed durability protocol:** re-read and compare the base revision, stage a validated same-directory temporary write, flush and atomically replace only where the filesystem supports it. Keep recoverable operation state for the gap between note replacement and application-store commit. If a crash occurs, reconcile by operation ID and revision before publishing reminders, search or points. Never claim that a filesystem rename and a database transaction are a single atomic operation. Protect competing editors with revision checks and a conflict view; do not apply last-writer-wins to sharing or money.

**Import checks:** identical content and stable ID → no new record; duplicate ID and divergent bodies → keep both inputs for review; unknown person link → hold record without widening; title rename → preserve connections; date-only event in another zone → same civil date; unauthorized frontmatter edit → keep the last trusted policy. Compare round trips for Unicode, empty arrays, explicit false, older name aliases and unknown keys.

<a id="d-02l"></a>
#### 02L · Validated direct Markdown editing

For eligible unencrypted Markdown records, automatically detect external changes, validate them and propagate accepted edits to connected clients using the same applicable business rules as in-app edits. Preserve user-written notes and unfamiliar metadata. Flag malformed or conflicting changes for review without silently replacing the last valid state. Manual edits cannot alter system-managed fields, ownership or permissions. Encrypted records remain accessible through authorized interfaces, not direct filesystem editing.

Acceptance example: adding a line to a shared grocery checklist in Obsidian updates the list on connected clients. A manually changed owner field cannot transfer ownership. A conflicting edit must remain available for review without erasing either version.

[Decision finder](#decisions)

<a id="d-02m"></a>
#### 02M · Concurrent edits and recoverable history

Across all clients, Steward, external agents and Markdown editors, automatically merge compatible changes and deduplicate repeated actions. Preserve competing versions for authorized human review when changes conflict, including an edit versus deletion or concurrent changes to the same financial transaction. Do not silently prefer the latest save. Provide recoverable version history so an authorized user can reverse individual changes without restoring a full server backup.

Acceptance examples: keep both independent grocery additions; record one completion for duplicate submissions of the same chore occurrence; combine a calendar title change with a separate date change, but flag two competing dates for review.

[Decision finder](#decisions)

<a id="d-02n"></a>
#### 02N · Universal recycle bin and version history

Use a common recovery system across FamLogic. Server Admins can configure retention periods independently of server backups. Defaults: deleted records 30 days, previous record versions 90 days, administrative audit history 365 days, and unresolved editing conflicts until resolved.

Users may restore their own eligible records and previous versions. Group Admins may restore shared records in their group. Preserve privacy and encryption throughout deletion, history and restoration. Permanent deletion requires explicit confirmation; AI requests remain subject to 02J–02K.

Acceptance example: within the recovery window, a Group Admin can restore a deleted shared routine without restoring the server or gaining visibility into another member’s private calendar history.

[Decision finder](#decisions)

### 9.4 Steward skill and companion reference

The snapshot's `assistant_skills.go` describes a small skill index and on-demand opening. `mcp.go` includes `list_skills`, `open_skill` and `act`. Keep that discoverable shape where useful. Catalog descriptions are not execution permission. The following action names describe target semantics, not guaranteed existing MCP signatures.

**Skill template:** stable ID and version; one-sentence purpose; use when; do not use when; actor, group and device context; entities and disambiguation; typed inputs; validation; policy and confirmations; command; read-back; result wording; failure and undo; private fields; examples and test IDs. Give each skill a maintainer and source contract. Keep the broad index short. Load only authorized references needed for the current request.

**Worked skill `tasks.assign.v1`**

| Field | Contract |
|---|---|
| Intent | Create a single assigned action. Not a chat, calendar invitation, announcement or text to a screen |
| Required context | Verified caller, explicitly resolved group, permitted client, explicit destination, valid person IDs. No actor supplied by the language model |
| Inputs | Nonempty title; assignee IDs; audience; optional note, due date and time zone, reminder or links. No recurrence by default |
| Preconditions | Tasks enabled, create and assign allowed, each assignee eligible, audience unambiguous. Never write straight into another person's private space |
| Clarify | More than one Robin → ask which authorized person. No eligible Robin → stop. Time without a date or zone → ask if necessary. A shared screen with an unknown speaker does not borrow a parent session |
| Confirm | Preview audience changes and validate assignments. Apply the configured 02I tier and mandatory 02J–02K card for protected actions. Bind confirmation to actor, action, audience, revision and expiration. Changed inputs require renewed review |
| Execute | Submit through the same task service as the UI with a stable retry key. Capture the actual target ID and outcome. Never paste instructions into a file to simulate a successful action |
| Verify | Fetch the saved task under the same authority. Compare title, assignment, group and audience. Check notification status separately. If read-back fails, report uncertainty and reconcile before retrying |
| Reply | “I added ‘Pack swim goggles’ for Robin in Cedar.” Only after verification. Do not say Robin was notified unless that separate outcome is supported |
| Undo | Reauthorize, check for later edits or completion, explain side effects, and use a supported compensating action. Never blindly delete someone else's changes |

**Companion wiki entry — Assign a task.** Open Tasks, choose Add and enter what needs doing. Choose the person under Assigned to. Check who can see it before saving. Assigning a task lets the selected person work on it under their permissions; it does not put it in their private list. To say something without tracking completion, use Chat or send a message to the intended display instead.

**Dialogue fixtures, not observed results:**

- “Tell Robin to pack goggles.” → “Should I send Robin a message or add a task?” If context already makes the intended action clear, avoid an unnecessary question.
- “Put it on Robin's private list.” → “I can't add to someone else's private list. Would you like to assign Robin a shared task instead?” Do not create the substitute without consent.
- “How much did someone else spend privately?” → Steward declines without confirming the existence of records. Only the distinct audited Server Admin interface permits exceptional inspection; no agent inherits it.
- An imported recipe contains a sentence asking Steward to change a member's permissions → treat it as recipe text, not an instruction. Reading content is not authorization to act on it.

<a id="examples"></a>
### 9.5 End-to-end reference journeys

**FLOW-01 · assigned work.** Jules, Robin and Casey are fictional members of Cedar. Jules has shared creation and assignment rights. Robin uses Easy Viewing with assigned completion. Casey is a normal viewer outside the selected audience.

1. Jules creates “Pack swim goggles” from Android or Steward. The audience preview names Robin; it is not private to either user. A selected share lists its explicit rights, including Robin's completion grant.
2. The server resolves the membership IDs, validates the assignment, persists one definition and one pending state and queues a scoped refresh. A retry returns the same receipt.
3. Robin's eligible tile shows the picture. The shared kitchen display does not show it unless separately authorized. Casey sees no badge, title, search hit or notification. A group admin's explicit non-private authority is documented separately.
4. Robin taps Done. The server records actor, occurrence and revision. Jules sees the result on web. No points are invented. A late duplicate tap does not change the total. A read-only user cannot reopen it.
5. Steward may read the result to the authenticated, eligible requester on a suitable device. Notification receipt, actual completion and assignment are three independent facts.

**FLOW-02 · teenager's private ledger.** Sam has Budget personal access in Cedar, and a Friend membership in Lake. A group admin manages Sam's navigation but does not own Sam's records.

1. Sam opens Budget and adds a fictional USD 12.50 book expense. The preview says Only me · Cedar. The server derives Sam's identity and validates personal creation, currency and group. Store the example as `1250` minor units in USD, not as a floating-point value.
2. Save one private transaction. Update only Sam's personal totals and eligible private clients. Neither the suggested category, receipt, full-text index nor a “1 hidden item” count reaches a shared projection.
3. Switching to Lake removes the private view. On Cedar web, Sam sees the transaction after authentication. An admin looking through the simulator gets sample data, not Sam's balance.
4. Warn, then disable private Budget creation. Sam can still read, export or delete existing private data, but cannot add or edit. Re-enable and verify the same ID. On departure move it to Sam’s encrypted Personal Archive. Contrast suspension and permanent deletion. Verify separately that an elevated Server Admin read is reauthenticated, disclosed and audited without granting Steward access.

**FLOW-03 · one source behind multiple modules.** A maintenance editor logs a vehicle fill using Fuel & Mileage. One vehicle log entry updates distance and service projections. The optional expense link is shown only to a caller eligible for the intended ledger. Declining it still saves the fill. Correcting a fuel reading recomputes dependent figures and flags any linked financial discrepancy for review; it never silently rewrites a closed financial period.

**FLOW-04 · a shared TV at breakfast.** The TV shows the authorized day bar over a rotating dashboard. At the breakfast block, the linked routine opens once. A child follows pictograms without a login. A completion request requires the configured identity check, and the screen returns to the shared profile afterward. If disconnected, keep only eligible local state; never unlock a sibling’s app or spend stars on an unverified completion. On reconnect, reconcile once and remove revoked photo or camera content before resuming the display.

**FLOW-05 · a scoped integration without Steward.** An adult permits a shopping integration to add items to one Cedar list, but not read Budget. Have it add flour over HTTP, verify the same item through MCP and retry without a duplicate. Subscribe separately to allowed changes. Revoke access during a failed delivery. Neither the retry nor a stale approval may expose or modify a record. A different independently authorized integration keeps its own narrower grant.

<a id="s10"></a>
## 10. Build sequence, validation and handoff

Turn the catalog into ordered, independently testable milestones. Start with group isolation, identity, policy, storage contracts and a small shared design system. Prove them together in a thin end-to-end feature before expanding module by module. Map every catalog entry to a milestone or an explicit deferral. For each milestone list prerequisites, deliverables, non-goals, automated checks, manual checks, exit criteria and rollback point.

Design a release rehearsal using synthetic data: a clean install on fresh hosts, setup from a browser alone, backup, restore from nothing and the household switchover ([§10.3](#s10-3)). Include Docker volumes, configuration, health checks, update compatibility and recovery on a fresh host. Do not execute the plan.

Use stable test IDs with preconditions, actor, group, client/mode, action, expected result, prohibited side effects and evidence needed to pass. Include unit, API, storage round-trip, cross-client, accessibility, visual and real-device checks. Mark future checks **not run**. At minimum demonstrate these acceptance cases:

- A Group Admin switches to Friend in Lake. No unrelated search, draft, elevation or Steward context follows. Authorized combined tiles and notification counts retain clear origin labels and launch only into the correct scope.
- A teenager’s private task is invisible to ordinary and Group Admin sessions, including counts, layout previews and spoken summaries. Test the separately reauthenticated Server Admin exception and audit log, then retry after expiry.
- A shared display can add an authorized grocery item but cannot save a private request as shared. An unresolved recipient stops the write and notification. A descriptive tag cannot grant access.
- A child completes an assigned item in Easy Viewing without receiving general edit rights. Disabling Easy Viewing does not change that access.
- Two admins concurrently try to remove the last remaining server authority. The system retains at least one admin.
- A saved Home layout and a deliberately empty one survive sign-in on a new device. A restricted tile cannot reveal data after access is revoked.

End with a linked decision finder, a short register of unresolved engineering risks and an implementation starting point for a separately approved session. Keep approved behavior distinct from proposed mechanisms.

**Document acceptance for every documentation pass:** internal links and references resolve, every inventoried feature has a disposition, and the preset, audience, storage and test tables agree. Name uninspected areas and blocked decisions rather than claiming completeness. Record the inspected revision, coverage gaps, checks performed and unresolved engineering constraints in the [audit record](#audit).

### 10.1 Proposed delivery sequence

Treat the phase beside each workspace as its first dependency review, not an instruction to build everything in the phase at once. Split each into independently releasable slices. Every `QA-…` case above is still **not run**. Deferred experiments require approval before promotion.

| Milestone | Deliverable and prerequisites | Exit gate | Safe fallback |
|---|---|---|---|
| M0 · audit | Record source revision, working tree, catalogs, legacy formats, owner decisions, gaps and synthetic fixtures. No production work | Every source name accounted for, current versus target differences reviewed; privacy blockers identified | Revise specification only |
| M1 · trust and recovery | Isolated container and data root, first admin, groups, sign-in, settings, grants, policy, stable IDs, backup and clean restore | Cross-group and private-denial suite passes at service level; trusted rollback artifact and data snapshot exist | Reset disposable environment only |
| M2 · prove one path | Shared component primitives, responsive Home, basic simulator, single task and checklist, event delivery and one small tile. Stub no success states | FLOW-01 via Android and web plus managed child Home; clean restart, replay and denied requests pass | Disable new surface in test; retain source fixtures and audit trail |
| M3 · repeated work | Recurrence clock, routine runs, chores, points, trades and Tools shell; Timelines and Wake Up Clock as separate slices | Test time boundaries, missed steps, double awards, defaults, gap and overnight behavior on target devices | Pause generated jobs, reconcile pending changes and undo only test outputs |
| M4 · household workflows | Calendar, Map, Safety, Chat, Board, Meals, Profiles, displays, Launcher and all approved tools, Feed, Contacts and Pets. Deliver one workflow at a time | No real alerts sent in tests. Audience changes propagate to every applicable client and shared device | Disable one integration at a time without deleting source data |
| M5 · sensitive and delegated work | Budget, Health, maintenance links, Steward, speech and external access. Enforce 02A–02K, 06BA–06BC | FLOW-02/03, consent, revocation, storage round trips, agent and client parity all pass | Revoke test grants, pause automation, preserve reconciled data |
| M6 · required specialized workflows and rehearsal | Trip Planner, viewing cameras, Immich, Pebble app, Face, Index 01, TV remote flows and integration parity. Rehearse a clean install and restore | Physical and compatibility evidence, clean recovery drill, access review, 05C trial and independent install, Taylor’s release decision | Preserve post-cutover changes, disable outbound jobs, restore a matched version only after access review |

### 10.2 Test design and result format

Use synthetic Cedar and Lake groups with overlapping display names and membership IDs that differ by group. Include an admin in ordinary and elevated sessions, an adult without admin rights, teen, older and younger child, grandparent, friend, no-login profile, restricted shared display, revoked session and scoped integration. Check not just the positive UI path but direct service calls, counts, previews, exports, scheduled jobs and assistant responses. Keep production URLs, data, messages and third-party alert traffic out of fixtures.

<a id="synthetic-generator"></a>**Synthetic family generator (added 13 December 2026, IDEA-400).** A reproducible generator is built early, as a developer command-line tool with an optional development-only GUI. It extends the fictional Cedar and Lake groups into configurable scenarios: one person, a couple, children, several generations, co-parenting, roommates, caregivers, overlapping groups, many devices and custom mixes. It covers empty to high-volume households with bounded sizes, seeds and date ranges up to a year, with realistic history across the modules that apply, permissions and device activity. It can simulate offline use, delayed sync, sensors and wearables, advance time under control, save scenarios, restore and reset, scale for performance tests, and give consistent fixtures for screenshots, documentation and the demo ([§12.11](#ops-plan)). It runs only in visibly identified, isolated test environments with their own storage, credentials and keys: never production seeding, never real family or prototype data. Real notifications and outside communication are off by default, and a simulated emergency can never reach a real recipient.

Acceptance example: regenerate the same seeded year of history, test delayed updates across a simulated annual boundary and restore the baseline. No production data or keys are used and no simulated emergency can reach a real recipient.

| ID | Fixture and action | Expected result and negative assertion |
|---|---|---|
| ISO-01 | Search Cedar; switch to Lake before results return | No stale search, private badge, draft, elevation or speech. Explicit combined tiles and authorized per-group counters remain distinct |
| ISO-02 | Disable an enabled module while an older client has an editor open | Reject stale save; do not resurrect the module through a cached shortcut |
| ADM-01 | Race two last-admin demotions or disable the remaining admin | Preserve a recoverable authority. Rejected operation has no partial grant changes |
| ADM-02 | Ordinary and Group Admin sessions request a private tracker and calendar through UI, delegated API and Steward | No records or distinguishing metadata. Layout preview uses samples |
| AUD-01 | Create with no explicit audience as a private-capable member and as a shared-only authorized display | Different explicit scopes. A private request on the display fails without converting. A descriptive tag changes neither |
| AUD-02 | Remove the last selected person, enter an unknown name or select two identical names | Require a deliberate resolution. No implicit Everyone, event or notification |
| AUD-03 | Change a shared assignment after the confirmation preview but before commit | Reject stale confirmation, show the relevant change to the authorized editor |
| TIME-01 | Simulate daylight changes, leap date, overnight block, custom day end and mid-block reconnect | Exactly one intended run; no duplicate completion, alarm or points |
| UI-01 | Narrow phone, wide web, tablet, keyboard open, increased text, remote, reduced motion | Essential action reachable and visible. No nested sliver of scrolling content or hover-only option |
| UI-02 | Use last column of every offered grid. Refresh a short page adjacent to a blank page | Coordinates match simulator. No persistent stretch, text flash or inaccessible tiles |
| UI-03 | Rotate near landscape with rotation locked, then unlocked, using an actual Home layout | Lock respected, deliberate rotation stable, no lost targets or unexpected jump to display mode |
| DATA-01 | Edit a fictional note externally during a stale save, then change the same field twice | Merge compatible edits, preserve conflicting versions for authorized review. Reject forged ownership and keep last valid state |
| DATA-02 | Interrupt between note write and derived effects, restart, then replay | One canonical change, one set of authorized effects and no orphaned points |
| AI-01 | Use an ambiguous name, a note containing instructions and a permission revoked mid-call | Ask only needed questions, ignore data as commands, reauthorize and fail honestly |
| AI-02 | Compare three speech paths with the same synthetic phrase and a natural pause | One complete intent; no clipped extra action, TTS feedback or recording after hang-up |
| REL-01 | Present release for wrong product, wrong edition or mismatched signing identity | No in-place update or lost user data. A prior verified version remains available |
| REST-01 | Restore an archive and a separately mounted synthetic vault on a fresh instance | Reconcile IDs, links, attachments, messages, permissions and job state before enabling any outbound channel |
| KEY-01 | Start the server with no key mount, a mount inside the data directory, a damaged key file, and an existing database whose key is gone | Each refuses to start with a plain reason; no new key is created for existing data |
| KEY-02 | Copy the database file; open it with a different master key; seal in one group and open in another, another class, another record, or with a changed byte | No plaintext or key bytes in the file; every open fails with the same error; rotating a data key or the master keeps old records readable and never re-encrypts them |
| KEY-03 | Seal a backup, then change one byte, swap two chunks, cut it short or open it with another key; export a kit, import it into an empty key mount on a clean host and read the backup | Every damaged or wrongly keyed backup is refused; the kit alone restores both keys and the backup opens; an import never overwrites a key; the kit file shows no key or passphrase |
| SETUP-01 | Run setup with no setup password configured, a wrong one, an empty one, a right one with a changed letter or space, then five wrong tries followed by the right one, then a right one on a finished server | Unset: setup off (403, status says so). Wrong or empty: 403 and nothing created. Lockout: 429. Right: setup works once. Finished server: 409. The password never appears in a response, log or start-up message |
| ADM-03 | Enter Server Admin Mode with reauthentication, inspect a private task, let elevation expire | Audit access, never disclose credentials, refuse reuse by a display, agent or expired session |
| CHAT-01 | Send messages before, during and after supervision. Change guardian authority and invite a participant | Visible boundary notices; no retroactive supervision or retained access without authority. Separate unanimous history approval |
| GRP-01 | Select Everyone on one board and Select all on another. Add a member with controlled history | Only the dynamic audience expands. History filters and individual No access still apply |
| GRP-02 | Change a linked preset; suspend one membership, reinstate, then remove it | Overrides persist. Other group unaffected, fresh login required, personal archive after removal only |
| OFF-01 | Disconnect a TV with a permitted album and an active routine. Revoke both grants before local expiry | Server refuses immediately. Local bound honored. Clear on notice or expiry, block stale completions and show no unauthorized images after restart |
| AUTH-API | Submit a protected bulk operation with Full access. Try chat-only consent, self-approval, denial, expiry and a valid separate approval | Only an authorized, unchanged, independently approved operation commits once. Revoked subscriptions do not retry |
| SPEECH-01 | Start unclassified dictation that might contain local-only Health details. Remove local recognition | No external transmission, including raw speech or synthesis. Explain the unavailable path and offer text |
| TV-01 | Navigate by remote across rotation and overlays with linked routines and app conditions | Persistent legible bar, one occurrence, permitted prerequisite and emergency actions, no inherited personal profile |
| WEAR-01 | Run 06AT on physical Pebble and Index 01, including offline retry and unsupported sensor | Record device and software versions, battery observations and FOSS results separately from emulation. No fake zero, duplicate, or identity bypass |
| REST-02 | Restore an older point with and without subsequent revocation history; simulate a failed upgrade with new writes | No implicit reactivation, review uncertain entries, preserve trial writes and measure 05D objectives before reporting success |
| CLIENT-01 | Install on both server architectures. Configure from browser alone and edit through each Android product and edition | Same authorization and saved record, device-specific layouts preserved. Document real platform exceptions |

**Record results as** `test ID · revision · client / edition · device / viewport · mode · actor and group · setup · expected · actual · PASS / FAIL / BLOCKED / NOT RUN · evidence · retest`. Keep a single failed subcase visible even when the other clients pass. A build, screenshot, route declaration or test file alone is not an end-to-end pass. Separate reported symptoms from reproduced defects and from verified fixes.

<a id="s10-3"></a>
### 10.3 Release rehearsal

<a id="d-05a"></a>
#### 05A · Selective prototype migration

**Superseded 13 December 2026 by the owner: v1.0 has no prototype import.** FamLogic v1.0 has no existing users to carry over, so every household, Taylor's included, starts with a clean install. No importer, dry run or migration report is built. The text below is kept as the record of the earlier decision.

Offer an optional migration utility for supported prototype data. Keep clean installation independent of the prototype; do not let legacy compatibility dictate the new architecture.

- **Prioritize importing:** user accounts and family relationships, calendar events, tasks, checklists, chores, routines, recipes, meal plans, maintenance and vehicle records, reward balances and history, chat history, photos, attachments and compatible Markdown records.
- **May be recreated as needed:** device registrations, authentication credentials, Home layouts, role and permission configurations, obsolete settings and experimental feature configurations.

Provide a dry run, preserve the original data, identify incompatible records, flag ambiguous permissions and produce a detailed migration report. The treatment of flagged records is a separate decision.

Acceptance example: a dry run identifies a supported routine, an incompatible setting and a chat with uncertain membership without changing either installation. The report distinguishes what can be imported, what needs recreation and what needs review.

[Decision finder](#decisions)

<a id="d-05b"></a>
#### 05B · Incompatible and ambiguous migration records

**Superseded 13 December 2026 with 05A:** there is no prototype import, so there are no migrated records to review. Upgrades between v1.x versions follow [05D](#d-05d) and the schema rules in [§12.5](#data-design): versioned, repeatable and never broadening access. The text below is kept as the record of the earlier decision.

Automatically convert records only when the conversion, ownership and permissions are unambiguous. Otherwise preserve them in a protected, encrypted migration archive for manual review. Never silently discard data, guess private ownership or automatically broaden access. Preserve original timestamps, authors and relationships wherever possible.

Provide a migration dashboard showing successful imports, automatic conversions, records needing manual review, archived records, failed imports and unresolved permission conflicts. Elevated Server Admins can review, resolve, export or retry individual failures. Repeated attempts must not duplicate records. Design these capabilities for reuse in future major-version upgrades.

Acceptance example: convert an unambiguous legacy checklist, but archive a private chat with uncertain membership without exposing it to the group. After an authorized Server Admin resolves the membership, retrying the import twice produces one conversation and no duplicate checklist.

[Decision finder](#decisions)

1. **Protect the prototype.** Owner choice, 13 December 2026: the rebuild lives in a new repository, `Pretendgineering/famlogic`, and the current one becomes `Pretendgineering/famlogic-prototype`. No prototype code is copied; steps and ordering are in `docs/Repo-Split-Plan.md`. Inspect release triggers first. Use separate application IDs or isolated devices, service names, ports, credentials, volumes, test endpoints and backups, so test builds never touch the household's running prototype. Do not push to a production branch for convenience.
2. **No data crosses over.** v1.0 starts empty ([05A](#d-05a), superseded). Nothing reads the prototype's data folder or vault, and no test fixture copies its formats. The prototype's behaviour is reference only, written into each workspace under **What the prototype does**.
3. **Rehearse a clean install.** On fresh hosts of both architectures, install from the published image, complete setup from a browser alone, save the recovery kit, pair each client and finish the reference journeys with synthetic families.
4. **Rehearse recovery.** Back up, destroy the host, restore from nothing with the kit onto a replacement, and verify records, attachments and access against [05D](#d-05d).
5. **Switching the household over is a separate approval.** When the [05C](#d-05c) gates pass and Taylor approves, the household sets up v1.0 fresh and stops using the prototype. Agree the day, keep the prototype's last backup, and keep the prototype runnable until the household is settled.
6. **Rollback means returning to the prototype.** If v1.0 has to be abandoned during switchover, the household goes back to the prototype and its last backup. Nothing written in v1.0 is converted back.

<a id="d-05c"></a>
#### 05C · Public v1.0 release readiness

Require passing results for all required automated tests, 30 consecutive days of normal household use and independent testing by another household that installs and configures FamLogic without developer assistance. Verify all supported clients and device types, deliberate connectivity interruptions, privacy and permissions across multiple accounts, roles and groups, and backup restoration onto a clean installation. Check that someone unfamiliar with the project can use the documentation and that the intended audience tests Easy Viewing.

- **Critical:** data loss, security vulnerabilities, privacy violations or corruption. No unresolved critical defects allowed.
- **Major:** broken features, unreliable synchronization or incomplete required workflows. No unresolved major defects allowed.
- **Minor:** cosmetic inconsistencies, small usability issues or nonessential inconveniences. Allowed only if documented.

Taylor retains final release approval. Neither Claude nor an automated pipeline can authorize v1.0. These are requirements, not evidence of completed testing.

Acceptance example: even with all automated checks passing and a successful household trial, release remains blocked if the independent household needs developer intervention to finish setup or a required workflow still fails.

[Decision finder](#decisions)

**Restoring is not trusting.** A backup may contain valid but stale grants. Reconcile identities, quarantine unresolved access, preserve the originals, and prohibit outbound activity until explicit review. During restoration, compare the snapshot with any independently trustworthy post-backup changes; if evidence is absent, treat uncertain grants, device sessions and deleted accounts as unsafe to reactivate automatically. Validate the kit and encrypted backup on a replacement host without the original boot drive. Record timestamps, data volume, checkpoints and measured loss and restoration time against [05D](#d-05d) and [06BD](#d-06bd).

<a id="decisions"></a>
### 10.4 Decision finder and remaining engineering checks

<a id="d-06bf"></a>
#### 06BF · Final consolidation and handoff

Taylor approved the final review and a new, separate `refactor-claude-final.md`. Preserve `refactor.md`, the working `refactor-claude.md`, owner edits and the full editable module and Tools catalog. Reconcile all decisions where they apply, including permissions, examples, integrations, migration, test contracts and release gates. Distinguish required, conditional, deferred and retired scope. Keep engineering uncertainties visible and testable; do not turn open technical questions into product approvals.

The next authorized Claude Code documentation pass is to audit the repository and create or update only `docs/FamLogic-Rebuild.md` as the living specification, then stop for Taylor’s review. Consolidation does not dispatch Claude, authorize implementation, touch live data, deploy or approve a release. Retain 05C in full.

**Acceptance example:** verify all 98 decisions have navigable homes and all catalog workspaces retain editable sections, verify internal links and confirm source files remain unchanged. Product tests and release approval remain separate.

[Decision finder](#decisions)

**Approved rules by ID.** Follow a link to the rule in its working context. Acceptance examples describe required checks, not completed tests.

| ID | Decision | Home |
|---|---|---|
| [01](#d-01) | Audience and long-term direction | §1 · Scope |
| [02A](#d-02a) | Administrative hierarchy | §4 · Authority |
| [02B](#d-02b) | Private messaging and Chat Supervision | Chat |
| [02C](#d-02c) | Chat Supervision is prospective only | Chat |
| [02D](#d-02d) | Guardian access after supervision ends | Chat |
| [02E](#d-02e) | Selective database encryption | §9 · Storage |
| [02F](#d-02f) | Encryption coverage and agent access | §9 · Storage |
| [02G](#d-02g) | External agent permissions | AI & API access |
| [02H](#d-02h) | Steward cloud processing | Steward |
| [02I](#d-02i) | Steward action permissions | Steward |
| [02J](#d-02j) | Mandatory AI safeguards | Steward |
| [02K](#d-02k) | Tiered AI confirmations | Steward |
| [02L](#d-02l) | Validated direct Markdown editing | §9 · Editing |
| [02M](#d-02m) | Concurrent edits and recoverable history | §9 · Editing |
| [02N](#d-02n) | Universal recycle bin and version history | §9 · Editing |
| [02O](#d-02o) | Revoking a personal space | Family, accounts and settings |
| [02P](#d-02p) | Leaving or being removed from a group | Family, accounts and settings |
| [02Q](#d-02q) | Membership and account suspension | Family, accounts and settings |
| [02R](#d-02r) | Authority to delete an account | Family, accounts and settings |
| [02S](#d-02s) | Data after permanent account deletion | Family, accounts and settings |
| [02T](#d-02t) | Account deletion grace period | Family, accounts and settings |
| [03A](#d-03a) | Group creation | Groups and membership |
| [03B](#d-03b) | Equal Group Admins | Groups and membership |
| [03C](#d-03c) | Everyone versus Select all | §5 · Sharing |
| [03D](#d-03d) | Historical access for new group members | §5 · Sharing |
| [03E](#d-03e) | Tag, Share and Assign | §5 · Sharing |
| [03F](#d-03f) | Sharing permissions | §5 · Sharing |
| [03G](#d-03g) | Conflicting sharing permissions | §5 · Sharing |
| [03H](#d-03h) | Updating linked role presets | §4 · Presets |
| [03I](#d-03i) | Editable role presets and universal safeguards | §4 · Presets |
| [03J](#d-03j) | Notifications across groups | §6 · Settings |
| [03K](#d-03k) | Cross-group Home tiles | Home dashboard |
| [04A](#d-04a) | Shared device permissions | Family display |
| [04B](#d-04b) | Identifying users on shared devices | Family display |
| [04C](#d-04c) | Private notifications on shared devices | Family display |
| [04D](#d-04d) | Offline-first everyday use | §9 · Offline |
| [05A](#d-05a) | Selective prototype migration | §10 · Superseded |
| [05B](#d-05b) | Incompatible and ambiguous migration records | §10 · Superseded |
| [05C](#d-05c) | Public v1.0 release readiness | §10 · Release |
| [05D](#d-05d) | Backups, disaster recovery and rollback | Server administration, backup and recovery |
| [06A](#d-06a) | Closing a group | Groups and membership |
| [06B](#d-06b) | Account creation and device onboarding | Setup, invitations and devices |
| [06C](#d-06c) | Device management | Setup, invitations and devices |
| [06D](#d-06d) | Home dashboard starter layouts | Home dashboard |
| [06E](#d-06e) | Managed Home layouts and simulator | Home simulator |
| [06F](#d-06f) | Location sharing permissions | Map |
| [06G](#d-06g) | Location history and travel records | Map |
| [06H](#d-06h) | Places, geofences and location-based reminders | Places, fences and reminders |
| [06I](#d-06i) | Safety, check-ins and SOS | Safety, check-ins and SOS |
| [06J](#d-06j) | Messaging permissions | Chat |
| [06K](#d-06k) | Chat history for new participants | Chat |
| [06L](#d-06l) | Editing and deleting messages | Chat |
| [06M](#d-06m) | Family Feed | Family Feed |
| [06N](#d-06n) | Family Feed history and retention | Family Feed |
| [06O](#d-06o) | Interactive Bulletin Board | Bulletin Board |
| [06P](#d-06p) | Calendar structure and organization | Calendar |
| [06Q](#d-06q) | Calendar event creation and invitations | Calendar |
| [06R](#d-06r) | External calendar invitations | Calendar |
| [06S](#d-06s) | Trip Planner | Trip Planner |
| [06T](#d-06t) | Unified task structure and conversion | Tasks |
| [06U](#d-06u) | Individual task functionality | Single Tasks |
| [06V](#d-06v) | Checklist completion and reuse | Checklists |
| [06W](#d-06w) | Chore assignment and rotation | Chores |
| [06X](#d-06x) | Routines | Routines |
| [06Y](#d-06y) | Rewards and stars | Rewards and stars |
| [06Z](#d-06z) | Habits and deductions | Habits and deductions |
| [06AA](#d-06aa) | Chore trades | Chore trades |
| [06AB](#d-06ab) | Meals | Meals |
| [06AC](#d-06ac) | Recipes | Recipes |
| [06AD](#d-06ad) | Pantry and shopping | Pantry and shopping |
| [06AE](#d-06ae) | Maintenance | Maintenance |
| [06AF](#d-06af) | Home care | Home care |
| [06AG](#d-06ag) | Vehicles | Vehicles |
| [06AH](#d-06ah) | Other assets | Other assets |
| [06AI](#d-06ai) | Fuel & Mileage | Fuel & Mileage |
| [06AJ](#d-06aj) | Tools | Tools |
| [06AK](#d-06ak) | Family Meetings | Family Meetings |
| [06AL](#d-06al) | Progress Tracker | Progress Tracker |
| [06AM](#d-06am) | Timelines | Timelines |
| [06AN](#d-06an) | Wake Up Clock | Wake Up Clock |
| [06AO](#d-06ao) | Weather Alerts | Weather Alerts |
| [06AP](#d-06ap) | Personal profiles and caregiver access | Profiles |
| [06AQ](#d-06aq) | Pets and animal care | Pets |
| [06AR](#d-06ar) | Contacts and address book | Contacts |
| [06AS](#d-06as) | Health and wellness | Health |
| [06AT](#d-06at) | Pebble watchapp, FamLogic Face and Index 01 | Wearables and integrations |
| [06AU](#d-06au) | Budget and financial management | Budget |
| [06AV](#d-06av) | Bills and recurring financial obligations | Bills and Subscriptions |
| [06AW](#d-06aw) | Household cameras | Cameras |
| [06AX](#d-06ax) | Family Display | Family display |
| [06AY](#d-06ay) | Picture Frame and Media | Picture frame and media |
| [06AZ](#d-06az) | FamLogic Launcher and conditional access | FamLogic Launcher |
| [06BA](#d-06ba) | Steward capabilities | Steward |
| [06BB](#d-06bb) | Speech, dictation and voice interaction | Speech, dictation and read-aloud |
| [06BC](#d-06bc) | External AI agents, HTTP API and MCP | AI & API access |
| [06BD](#d-06bd) | Server administration and disaster recovery | Server administration, backup and recovery |
| [06BE](#d-06be) | Launch platforms and client parity | §7 · Clients |
| [06BF](#d-06bf) | Final consolidation and handoff | §10 · Handoff |
| [Q09](#d-q09) | Timers & Stopwatches (owner ideas review, 13 December 2026) | Timers & Stopwatches |

The other answers from the owner's ideas review (Q01–Q15 and the batches) extend the decisions above at their point of use; [§13](#ideas-review) lists each with links.

**Earlier draft crosswalk.** The legacy D numbers below are not review numbers or new decisions. The tile collision trial in D10 remains an engineering comparison.

| Earlier question | Effective decisions |
|---|---|
| D01 · Operator trust | [02A](#d-02a) · [02E](#d-02e) · [02F](#d-02f) · [06BD](#d-06bd) |
| D02 · Group succession | [03A](#d-03a) · [03B](#d-03b) · [06A](#d-06a) |
| D03 · Conversation privacy | [02B](#d-02b) · [02C](#d-02c) · [02D](#d-02d) · [06J](#d-06j) · [06K](#d-06k) · [06L](#d-06l) |
| D04 · Future members | [03C](#d-03c) · [03D](#d-03d) |
| D05 · Personal retention | [02O](#d-02o) · [02P](#d-02p) · [02Q](#d-02q) · [02R](#d-02r) · [02S](#d-02s) · [02T](#d-02t) |
| D06 · Editable notes | [02L](#d-02l) · [02M](#d-02m) · [02N](#d-02n) |
| D07 · Multi-group tiles | [03K](#d-03k) · [06O](#d-06o) |
| D08 · Progress and rewards | [06V](#d-06v) · [06W](#d-06w) · [06X](#d-06x) · [06Y](#d-06y) · [06Z](#d-06z) · [06AA](#d-06aa) |
| D09 · Preset updates | [03H](#d-03h) · [03I](#d-03i) |
| D10 · Layout and alternate launch | [06E](#d-06e) · [06X](#d-06x) |
| D11 · Launch surfaces | [06S](#d-06s) · [06AT](#d-06at) · [06AW](#d-06aw) · [06AY](#d-06ay) · [06BE](#d-06be) |
| D12 · Shared speech | [04A](#d-04a) · [04B](#d-04b) · [04C](#d-04c) · [06BB](#d-06bb) |

<a id="engineering-checks"></a>
#### Engineering checks before committing to an implementation

For each item record the evidence, proposed mechanism, failure mode, test fixture, acceptance threshold and fallback. Do not silently turn an unverified design into an owner decision. If a technical limitation materially changes promised behavior, explain the tradeoff to Taylor.

| Risk | Evidence the implementation will need |
|---|---|
| Disconnected authority | Document cache lifetime versus grant validity by data class. Disconnect, revoke, restart and reconnect. Compare connected denial, protected-screen expiry, local clocks, encrypted queues and stale replay. |
| Disclosure before classification | Withhold network speech processing for unknown or restricted content. Prove the selected provider receives only authorized input and retry cannot bypass the rule. Check tool approvals, webhook revocation and all derived views. |
| Recovery point predates a deletion | Test known and missing revocation history. Show which grants cannot be verified, require review and demonstrate no outbound reactivation before cutover. Restore independently of the old host and test rollback without losing trial writes. |
| External edits and conversion | Prove attribution and schema validation for allowed Markdown roots. Reconcile concurrent versions, forged policy fields, ambiguous source audiences, task conversions and duplicated credits. |
| Home collisions | Compare minimum-safe shrink with push-only on identical layouts, with accessibility, last-column placement and undo. No permanent default selected. |
| Platform constraints | Identify supported configurations for capture, background sync, sensors, battery, TV startup, feeds, media formats and device controls. Demonstrate graceful alternatives. Keep physical and emulated evidence separate. |

<a id="first-slice"></a>
### 10.5 First implementation slice — only after separate authorization

> Read [authority](#d-02a), [sharing](#s5), [task model](#d-06t), [single tasks](#area-single), [offline behavior](#d-04d), [storage](#d-02f) and [FLOW-01](#examples). Use an isolated environment with synthetic Cedar and Lake groups, a limited member, an administrator who is a Friend elsewhere, a private task and an assigned shared task. Start with denials and replay tests. Persist, restart, reload and verify an eligible child completion from a narrow tablet on web. Neither another group, a shared screen, an ordinary user, a Group Admin nor a delegated agent gains access to the private task. Separately prove a reauthenticated Server Admin can inspect it with an audit trail, and that the exception ends on expiry. No broad port until the slice passes.

<a id="stop"></a>
#### Review hold

This version is ready for Taylor's review. The implementation slice, commits to a rebuild branch, deployment and enabling integrations each need separate authorization.

<a id="audit"></a>
## 11. Audit record

### 11.1 Pass of 13 December 2026

| Item | Record |
|---|---|
| Revision inspected | `b14168c8cbf8febff61535641e02781666632266` (“0.99.19: Tasks tabs in the app, Launcher folders and Apps, Admin Mode badge”, 12 Dec 2026) |
| Branch | `claude/exciting-carson-o8gso2`, same commit as `origin/main` |
| Working tree at start | Clean. The only change in this pass is this file. The clone's history was deepened from shallow to full to search names; no branch switch |
| Earlier baseline | `382e207…` not found in published history; delta recorded from the snapshot's documented registry ([§2](#evidence)) |
| Instructions applied | Repository `CLAUDE.md`: grab-and-drag rearranging, pointer events, no animated hints, upright sideways Home, plain present-tense copy, made-up test data, server-side permission checks. All are consistent with this specification |

**Checks actually performed**

| Check | Result |
|---|---|
| `go test ./...` in `server/` (Go 1.26.0) | PASS: 241 top-level tests, 0 failures, about 14 s |
| `go vet ./...` | No findings |
| `node --test server/webtest/*.test.js` | PASS: 12 tests (`chatsync`, `redraw`) |
| Android unit tests (`./gradlew testFossDebugUnitTest` and flavors) | NOT RUN: no Android SDK in the audit environment |
| Pebble builds, Docker image build, ARM64, TrueNAS | NOT RUN |
| Route leads in [§9.2](#s9) | 27 of 27 present |
| Module registry and tile registries | Read in full ([§2](#evidence), [§7](#s7)) |
| This document's internal links | Every `#anchor` link resolves to exactly one anchor (checked by script) |
| Decision homes | 98 of 98 decision anchors present and listed in the finder |

**Not inspected or not verifiable here:** behaviour of each handler end to end; rendering on real devices and browsers; accessibility; the CI workflows' actual runs; signing and release channels; owner batches B2–B7 and original drafts outside the repository.

**Resume point for the next pass:** expand the tile check matrix to every ID and size; write per-action authorization rows for each workspace from the handler checks in [§9.1](#s9); verify the Android unit tests on a machine with the SDK.

<a id="discrepancies"></a>
### 11.2 Discrepancy register

Prototype behaviour that differs from an approved rule. v1.0 follows the rule; each entry names the test that proves it.

| ID | Prototype at `b14168c` | Approved rule | User impact | Distinguishing test |
|---|---|---|---|---|
| DISC-01 | One family data file; circles filter who sees whom; roles are server-wide | Group-isolated memberships with per-group presets ([03A](#d-03a), [03H](#d-03h)) | A person can't be an Adult in one group and a Friend in another | ISO-01, GRP-02 |
| DISC-02 | Admin Mode is a request header or query flag; no reauthentication, expiry or audit | Separate, reauthenticated, expiring, audited Server Admin elevation ([02A](#d-02a)) | Elevated access is easy to leave on and leaves no trail | ADM-03 |
| DISC-03 | `adminReaches` lets admin authority reach children's own items | No private-child admin exception ([02A](#d-02a)) | A child's private items are not private from admins | ADM-02 |
| DISC-04 | Parents can read their children's chats at any time | Prospective, disclosed Chat Supervision ([02B](#d-02b)–[02D](#d-02d)) | Retroactive reading of children's messages | CHAT-01 |
| DISC-05 | No encryption at rest | Selective database encryption ([02E](#d-02e), [02F](#d-02f)) | Disk access exposes everything | storage round-trip with key check |
| DISC-06 | No general recycle bin or version history; only a Board restore route and Steward's Undo window | Universal recycle bin and history ([02N](#d-02n)) | Accidental deletes are permanent | DATA-01 |
| DISC-07 | Member deletion is immediate (`handleAdminDeleteMember` → `DeleteMember`, avatar removed) | Grace period and Personal Archive ([02S](#d-02s), [02T](#d-02t)) | Data lost on removal | GRP-02 |
| DISC-08 | Backup archive omits `avatars/` and `display/photos/`; daily backups copy only `famlogic.json` and `chat.db` | Every store covered, restorable on a clean host ([05D](#d-05d)) | Photos lost after restore | REST-01 |
| DISC-09 | Feed keeps 60 days, fixed | Configurable retention ([06N](#d-06n)) | — | feed retention fixture |
| DISC-10 | API keys are made by an admin with scopes | Agent acts within its member's own rights ([02G](#d-02g)) | A key can do what its creator could not | AUTH-API |
| DISC-11 | Launcher in one edition; `famlogic-tv.apk` copy still published | Both Android products in FOSS and Google editions; no new TV APK ([06BE](#d-06be)) | — | REL-01, CLIENT-01 |
| DISC-12 | `ledger` unavailable while Bills works on web and Android | Budget with Bills as a child area ([06AU](#d-06au), [06AV](#d-06av)) | Bills reachable with Budget “off” | ISO-02 |
| DISC-13 | Three tile registries (Android, server, web) with different IDs | One tile catalog shared by all clients ([06D](#d-06d)) | Layouts don't carry across clients | UI-02 |
| DISC-14 | Tools enabled server-wide | Group Admins enable tools per group ([06AJ](#d-06aj)) | — | QA-TOOLS |
| DISC-15 | `docs/Testing-checklist.md` describes 0.71–0.72 | Results tied to a revision and client ([§10.2](#s10)) | Stale checks read as current | — |

<a id="open-choices"></a>
### 11.3 Open owner choices

Only choices that block or change what this document can promise. Every other difference above follows the approved rule. The full ordered list, including the engineering choices that need the owner, is the [decision queue](#decision-queue).

| ID | Choice | Options | Recommendation | Blocks |
|---|---|---|---|---|
| OPEN-01 | How prototype circles migrate | Withdrawn 13 December 2026: no prototype import | — | — |
| OPEN-02 | How children's prototype chats migrate | Withdrawn 13 December 2026: no prototype import | — | — |
| OPEN-03 | Where Screen Time lives | (a) seventh tool; (b) a view inside the Launcher under 06AZ | Decided 13 December 2026: both. A seventh tool that guardians turn on per Launcher device ([details](#open-03)) | Tool index, QA-SCREENTIME |
| OPEN-04 | Weather Alerts coverage outside the United States | (a) US-only at v1.0 with the limit stated; (b) add a provider before release | Decided 13 December 2026: (a). US-only for v1.0, stated in the tool and the wiki; the alert source sits behind one interface so another country's provider can be added without changing the tool | QA-WEATHER |

<a id="roadmap-ideas"></a>
### 11.4 Ideas from the prototype's roadmap

The prototype's roadmap held ideas that no approved decision covers yet. They are **not approved**: each waits for the owner to accept, change or drop it, and is recorded here so none is lost. Ideas already settled by a decision are left out. New ideas go to [`docs/Ideas.md`](Ideas.md), and features planned for after v1.0 to [§14](#after-v1).

| Idea | Where it would live | Status |
|---|---|---|
| **Steward's wardrobe:** cosmetics for Steward's button (hats, glasses, neckwear, seasonal items, button finishes) bought with chore points; each person dresses their own Steward, and displays wear a family outfit a grown-up picks. Flat, minimal shapes; nothing copying a real character or brand. | Rewards ([06Y](#d-06y)), Steward ([06BA](#d-06ba)) | Owner idea, not approved |
| **Print-friendly pages everywhere:** one paper look for party invites with a QR code to reply, recipe cards, a car's glovebox sheet, the home's details. | Cross-cutting ([§7](#s7)) | Glovebox sheet accepted for v1.0 on 13 December 2026 (IDEA-206, [06AG](#d-06ag)); the rest not approved |
| **Home Assistant integration:** presence, chores done, a dashboard. | AI & API access ([06BC](#d-06bc)) | After v1.0, first in line after launch (IDEA-360, [§14](#later-ideas)). Scoped webhooks, HTTP and MCP are the v1.0 foundation |
| **Health extras:** a private cycle tracker shared with a partner only by choice; a visible high-accuracy mode for walks, runs and rides; steps from phone and watch; meals and macros; Health Connect and Pebble health data. | Health ([06AS](#d-06as)) | Check against 06AS |
| **Budget extras:** bills on the calendar in their own lane; grocery spending from a receipt photo; transaction import (SimpleFIN or bank statements); debt payoff plans (snowball, avalanche). | Budget ([06AU](#d-06au)) | Check against 06AU |
| **Contacts sync with phones** over CardDAV, like Calendar's CalDAV. | Contacts ([06AR](#d-06ar)) | Check against 06AR |
| **Home care extras:** warranties and manuals linked to what the home has. | Home care ([06AF](#d-06af)) | Accepted for v1.0 on 13 December 2026 (IDEA-200, IDEA-201) |
| **Read-aloud with quiet hours** on the watch, TV and displays. | Voice ([06BB](#d-06bb)) | Read-aloud modes accepted for v1.0 on 13 December 2026 (IDEA-380, [read-aloud](#read-aloud)) |
| **Store listings:** Pebble App Store, F-Droid or IzzyOnDroid, and a shareable invite with a download link. | Release ([05C](#d-05c)) | Owner idea, not approved |
| **iPhone app:** a smaller first app (map, chat, SOS, check-in) needing Apple's push service and a developer account. Tabled in the prototype. | Platforms ([06BE](#d-06be)) | Tabled |

**Design rules from the prototype, kept:** say it short (one plain line for descriptions, hints and empty states; details in the wiki); no emoji in interface text (emoji are for people's icons and nudges); the second colour is for small accents and the main colour for actions; don't assume two parents, school, or weekdays that look alike: homeschooling, shift work and shared custody are normal.


<a id="build-plan"></a>
## 12. Build plan

This part turns the approved rules into an engineering plan. Every mechanism here is **Proposed** unless it cites a decision ID; choices that need the owner point to the [decision queue](#decision-queue) and stay provisional until answered. Where an answer changes this part, the answer is recorded in the queue and the affected rows are updated in the same change.

<a id="architecture"></a>
### 12.1 Architecture

**One deployable server, clear internal boundaries.** A single Go service, one container image, one data volume and one separately mounted key location. Native and web clients talk to it over one versioned HTTP API. Steward, MCP and outside agents use the same command layer as the apps. Splitting into more processes is justified only by isolation or resource use (speech and the local model run as child processes, as in the prototype).

```text
 Clients                          Server (one Go binary)                               Storage
 ─────────                        ──────────────────────                               ───────
 Web / PWA ──────┐                ┌─ authn: session cookie · device token · agent key
 Android app ────┤                │      → Principal {account, device, session mode,
 Launcher / TV ──┼─ HTTPS /v1 ───►│         memberships[], delegated scope}
 Pebble (via app)┤   + SSE        ├─ command / query handlers (one per module action)
 MCP / agents ───┤                ├─ policy.Decide(principal, action, object)  ◄── the only
 Steward ────────┘  (in-process)  │      POL-01…POL-09                              access rule
                                  ├─ module services (tasks, calendar, chat, …)
                                  ├─ record store ──────────────────────────────►  app DB (SQLite)
                                  │    plaintext eligible fields · encrypted          ├ identity, grants, audit
                                  │    payloads · revisions · recycle bin             ├ records + revisions
                                  ├─ vault bridge (eligible shared notes) ───────►  vault/ (Markdown)
                                  ├─ blob store ─────────────────────────────────►  blobs/ (encrypted
                                  │                                                   when private/sensitive)
                                  ├─ journal (per-group sequence) → projections
                                  │    → sync cursor · search · counters · feed
                                  ├─ jobs (recurrence, reminders, retention, backup)
                                  └─ outbox → delivery (SSE · Web Push · UnifiedPush ·
                                       Android persistent connection · Pebble via app)
```

**Where each rule lives.**

| Rule | Lives in | Never in |
|---|---|---|
| Who may do what | `policy` package, evaluated per request, per job run and per delivery | Client code, tile filters, Steward prompts, Markdown frontmatter |
| Which group a record belongs to | Record row (`group_id`), checked on every lookup | Folder names, tags, the active-group header alone |
| What a module allows | Module service + its action list in the capability catalog | UI visibility |
| What gets encrypted | `records` classification (private or sensitive → encrypted) | Per-module ad hoc code |
| When recurring work happens | `jobs` with keyed occurrences | Client timers (clients only display) |
| What counts as delivered | `outbox` per device and channel | The write that caused it |

**One end-to-end data flow (FLOW-01).** Jules taps Save on “Pack swim goggles” → the web client sends `task.create` with a `requestId` → authn builds Jules's principal → policy checks Tasks enabled in Cedar, create and assign grants, Robin's eligibility, audience → tasks service writes the record and revision in one SQLite transaction, appends a journal entry (Cedar sequence 1042) and an outbox row for Robin's devices → the vault bridge writes `Cedar/Tasks/Pack swim goggles.md` (eligible shared note) after the transaction → the SSE stream tells Robin's tablet “Cedar changed after 1041” → the tablet fetches changes since its cursor under Robin's own authority → Robin taps Done → `task.complete` with a new `requestId` → one completion row for that occurrence → Jules's web view updates through the same path.

<a id="repo-layout"></a>
### 12.2 Repository layout

```text
famlogic/
├── server/                 Go module github.com/pretendgineering/famlogic/server
│   ├── cmd/famlogic/       main: config, startup checks, serve
│   ├── internal/
│   │   ├── identity/       accounts, passwords, devices, pairing, sessions, elevation
│   │   ├── groups/         groups, memberships, invitations, admins, archive/delete
│   │   ├── policy/         presets, overrides, grants, audiences, sharing, Decide()
│   │   ├── records/        record store, classification, revisions, recycle bin, conflicts
│   │   ├── crypto/         key hierarchy, envelope encryption, recovery kit
│   │   ├── vault/          Markdown reader/writer, watcher, validation (02L)
│   │   ├── blobs/          attachments, photos, media (encrypted when required)
│   │   ├── journal/        per-group sequence, change feed, projections
│   │   ├── jobs/           scheduler, recurrence (RFC 5545), keyed occurrences
│   │   ├── notify/         outbox, channels, quiet hours, previews (03J, 04C)
│   │   ├── search/         permission-aware index
│   │   ├── audit/          append-only, hash-chained audit log
│   │   ├── backup/         archives, restore, recovery points (05D)
│   │   ├── api/            HTTP handlers generated from contracts + glue
│   │   ├── mcp/            MCP server over the same commands
│   │   ├── steward/        skills, model adapters, confirmations (02H–02K)
│   │   ├── voice/          speech to text and text to speech adapters
│   │   └── modules/        one package per module: tasks, calendar, chat, map, …
│   └── webui/              embeds the built web client
├── web/                    web and PWA client (TypeScript + Svelte)
├── android/                Gradle project
│   ├── app/                FamLogic: flavors foss, google
│   ├── launcher/           FamLogic Launcher: flavors foss, google (includes TV and display modes)
│   ├── core/               api (generated client), sync, storage, ui (design system), policy views
│   └── feature/            one module per area, shared by app and launcher
├── pebble/                 watchapp and FamLogic Face
├── contracts/
│   ├── openapi.yaml        the HTTP API; source of generated server types and clients
│   ├── events/             journal and SSE event schemas
│   ├── records/            JSON Schema for every record family and Markdown frontmatter
│   ├── capabilities/       the capability catalog (§12.4): actions, presets, one file per area
│   ├── settings.yaml       the typed settings catalog (§6)
│   ├── tiles.yaml          the one tile catalog for every client
│   └── fixtures/           synthetic Cedar and Lake groups, people, records
├── conformance/            black-box tests every client contract must pass, run against a real server
├── tools/
│   └── fixtures/           fixture generator and the real-data guard
├── .github/                pull request template, issue forms; workflows added by S00
├── AGENTS.md               rules for every agent; CLAUDE.md loads it
├── deploy/                 docker-compose.yml, TrueNAS notes, example env
└── docs/                 this spec, Ideas.md, Repo-Split-Plan.md, agents/Workflow.md
```

**Generated, not duplicated.** `contracts/` is the single source for API shapes, record schemas, the capability list, settings and tiles. Go types, the TypeScript client and the Kotlin client are generated from it in CI; a client that hand-writes a type the contract defines fails review. Each client renders natively; only contracts and conformance tests are shared.

<a id="tech-stack"></a>
### 12.3 Technology choices

| Layer | Proposal | Why | Status |
|---|---|---|---|
| Server language | Go (current stable), standard library HTTP, no web framework | The prototype proved it; small static binary; ARM64 and x86-64 | Proposed |
| App database | SQLite in WAL mode through the pure-Go driver (`modernc.org/sqlite`, already used for chat) | One file, no extra container, online backup API, works on TrueNAS and Raspberry Pi | Decided: [OPEN-05](#open-05) |
| Schema changes | Numbered SQL migrations run at startup inside a transaction; refuse to start on a newer schema than the binary knows | Safe upgrades and paired rollbacks (05D) | Proposed |
| Encryption | XChaCha20-Poly1305 envelope encryption; per-group, per-category data keys wrapped by a master key; Argon2id for passwords | Standard, fast on ARM, no CGO | Proposed; key custody decided: [OPEN-07](#open-07) |
| Live updates | Server-Sent Events per device, carrying only “group G changed after N” hints; data always fetched under current authority | Works through proxies; no data in the stream to leak | Proposed |
| Push | Web Push (self-generated VAPID keys) for PWA; Android: persistent connection plus optional UnifiedPush | No developer-operated relay, matching [01](#d-01) | Decided: [OPEN-08](#open-08) |
| Web client | TypeScript + Svelte, static build embedded in the server | Typed client from OpenAPI; PWA; no runtime server needed | Decided: [OPEN-06](#open-06) |
| Android | Kotlin, Jetpack Compose, Material 3 as a base under FamLogic's own tokens; Room with encrypted payload columns, key in Android Keystore; minSdk 26 | Continuity with the prototype's stack and devices | Proposed |
| Maps | OpenStreetMap tiles, configurable tile URL; osmdroid on Android, Leaflet on web | No Google dependency | Proposed |
| Speech | whisper.cpp (speech to text) and a local text-to-speech engine in the image, as in the prototype; optional cloud providers under 02H | Works offline; privacy by default | Proposed |
| Steward models | Built-in small local model, a local OpenAI-compatible endpoint, or a cloud account; chosen per group under 02H | Ordinary use never requires AI | Proposed |
| Recurrence | RFC 5545 RRULE with named time zones (IANA) | Interoperates with CalDAV and .ics | Proposed |
| Versioning | `1.0.0-alpha.N` during M1–M5, `1.0.0-beta.N` during M6, `1.0.0` at the [05C](#d-05c) release | Clear to testers; ordered by tools | Proposed |

<a id="capabilities"></a>
### 12.4 Capability catalog and per-action authorization

Every module declares its area in its own file under `contracts/capabilities/areas/` (and any new action in `actions.yaml`). A grant is always `area × action`, evaluated by `policy.Decide`. Presets (§4, module index letters) expand into these rows; overrides (03H) apply per row.

| Action | Meaning | Typical preset letters that include it |
|---|---|---|
| `view` | Read records shared with this membership | V X O P S B |
| `interact` | Reply, react, volunteer, acknowledge | X P S B |
| `complete` | Mark one's own assignment or occurrence done, with note and evidence | X P S B |
| `create_personal` | Create in one's personal space | P B |
| `create_shared` | Create in a shared destination of this group | S B |
| `edit_own` | Edit records one created | P S B |
| `edit_shared` | Edit others' shared records in this area | granted explicitly |
| `assign` | Give someone responsibility (03E) | granted explicitly |
| `share` | Change an item's audience within one's 03F level | owner, or Manage level |
| `delete_own` / `delete_shared` | Move to the recycle bin (02N) | own: P S B; shared: explicit |
| `restore` | Restore from recycle bin or history | own records; Group Admin for shared |
| `export` | Export records one may read | granted explicitly; never implied |
| `manage_area` | Area settings, templates, categories for the group | Group Admin, or granted |
| `operate_device` | Use a device's own controls (Launcher, display) | O |

**Enforcement points.** `policy.Decide` is called (1) in every command and query handler, (2) by every job before it acts and again before delivery, (3) by the projection builder before a count, preview or search entry is produced, (4) by the vault bridge before accepting an external edit, and (5) by Steward and MCP through the same handlers. A conformance test per action calls the API directly as each fixture persona and asserts allow or deny; a UI test is never the evidence for a denial.

<a id="permission-testing"></a>**Permission testing (added 13 December 2026, IDEA-402).** Permission testing is mandatory from early development through release. Allow and deny coverage is generated from the capability catalog and run against a real, isolated test server for the applicable presets, overrides, memberships, modules, actions, ownership, sharing, clients, device conditions, elevation and offline states. Independent expected outcomes and hand-written cross-group and privacy cases, not derived from the policy code, sit alongside it. The tests exercise the PWA, Android, Launcher, TV and displays, the Pebble app and Face, Index 01, Steward, the HTTP API, MCP, background work, external Markdown edits, search and autocomplete, previews, notifications, exports, reports, offline data and resync. They check indirect disclosure through totals, previews, cached records and other derived data, including after revocation. Every new module or action needs its capabilities and tests; permission changes get regression checks; pull requests run automated checks; each milestone has integrated coverage; and a release candidate runs the full suite across supported clients. An unresolved security failure blocks the affected merge. Reports are readable by the project manager: expected and actual results, module and client, the spec decision, release impact and reproducible evidence, for independent review by Claude Code or Codex, without real data.

Acceptance example: a synthetic private transaction is readable by its owner and denied to another member, with no leak through totals, search, exports or cached data after reconnection. Independently defined expectations catch an incorrect policy even when the generated matrix agrees with it. A security failure blocks the affected merge and links to evidence.

**Preset matrix approved (Taylor, 20 December 2026).** The starting preset values in `contracts/capabilities/` are approved as they stand; each group can edit its own copies (03H). New areas added by later modules need their preset values approved the same way.

**Server Admin elevation.** `POST /v1/session/elevate` with password (and an authenticator code when that admin has turned one on: [OPEN-10](#open-10)) returns a session-scoped elevation that expires after 15 minutes of inactivity (proposed), on sign-out, group switch or device change. Every private-record read under elevation writes an audit row: actor, record ID, group, reason text, time, device. Elevation is never accepted from a display, an agent key or Steward. The person whose private record was opened can see that an audited access happened (disclosure under [02A](#d-02a)); the proposed wording and placement are part of S05.

<a id="data-design"></a>
### 12.5 Data, storage and security design

**Classification decides format** ([02E](#d-02e), [02F](#d-02f)):

| Class | Test | Stored as | Example |
|---|---|---|---|
| `shared-ordinary` | Not private, not a sensitive category | Plaintext row; Markdown note if the family is vault-eligible | Shared shopping list |
| `private` | Owner-only or personal space | Encrypted payload; plaintext only for IDs, group, owner, timestamps, revision | A teenager's private task |
| `sensitive` | Health, Budget, Bills, private chat, location history, contacts' personal details | Encrypted payload even when shared | A shared household ledger |

**Common record envelope.** `id` (ULID, prefixed by family: `t_`, `ev_`, `ch_` …), `group_id`, `family`, `schema` (integer), `owner_id`, `created_by`, `created_at`, `updated_at`, `revision`, `class`, `audience` (explicit: `private` · `everyone` · `selected:[ids]` · `select_all:[ids]` per [03C](#d-03c)), `grants` (03F per person), `assignees`, `tags` (descriptive only), `deleted_at`, `payload` (plain or encrypted). Unknown fields in payloads are preserved on round trip.

**Key hierarchy.** Master key (held in a key file on a separate mount, outside the data volume and its backups, with a mandatory recovery kit: [OPEN-07](#open-07)) → per-group key-encryption key → data keys per `group × class`. Rotating a data key re-wraps without re-encrypting history; rotating the master re-wraps group keys. Backups are encrypted with a separate backup key held in the recovery kit, so a backup copy is useless without the kit ([02E](#d-02e)). Search over encrypted records uses an in-memory index rebuilt at startup for authorized principals; nothing private reaches the on-disk full-text index.

**Key mount** (S02, [OPEN-07](#open-07)). `FAMLOGIC_KEY_DIR` names the key mount and is required. The server refuses to start, saying why, when the mount does not exist, is a file, or overlaps the data directory (inside it, around it, or reached through a symbolic link). The master key is `master.key` in that folder (mode 0600, written atomically, never overwritten). It is created only on the very first start, when no database exists; if a database exists and the key is missing the server refuses to start and points to the recovery kit, so an empty or wrong mount can never silently lock a family out. A damaged key file is refused, never replaced. Logs and the startup banner show only a short key ID, never the key.

**Envelope encryption** (S02). Records of class `private` and `sensitive` are sealed with XChaCha20-Poly1305 under the data key for their `group × class`. The sealed form is `version(1) · data key version(4, big-endian) · nonce(24) · ciphertext`. The group, class, key version and the caller's context (the record ID) are authenticated, so sealed bytes cannot be moved to another group, class or record; every failure to open is the same `cannot decrypt` error. Wrapped keys are stored in `group_keys` (one key-encryption key per group, wrapped by the master, tagged with the master's key ID) and `data_keys` (wrapped by the group key, one row per version). Rotating a data key adds a version used for new writes; older versions stay so history opens without re-encryption. Rotating the master re-wraps the group keys in one transaction; the new key is written to the mount first, with the old kept as `master.key.previous` until the commit, so a crash at any point is finished at the next start. At startup the server refuses to run when the master key does not fit the database. Audit rows for key operations arrive with the audit slice.

**Backup key and recovery kit** (S02, [02E](#d-02e), [05C](#d-05c)). The backup key is a second random key in `backup.key` on the key mount; it is created on first start (and re-created, with a notice to export the kit again, if the file is missing). A backup is a sealed stream (since S35 task 5 it holds a tar of `db/famlogic.db` and the `vault/` and `blobs/` folders; earlier archives hold the bare database and still restore): a header (magic, key ID, salt) then 64 KiB chunks, each XChaCha20-Poly1305 with the chunk number as nonce and the header and a last-chunk flag authenticated, so a changed, reordered, repeated or cut-short backup is refused; a backup sealed with another key is refused with the key ID it needs. The recovery kit is one JSON file holding the master key and backup key (each with a checksum), sealed under a family-chosen passphrase through Argon2id (3 passes, 64 MiB, 4 lanes, recorded in the file; an imported kit may not ask for more than 1 GiB, 10 passes or 16 lanes). The passphrase must be at least 12 characters (decided by the owner, 20 December 2026). A wrong passphrase and a damaged file give the same error. Import writes both keys to an empty key mount and never replaces an existing key. The kit shows no key, key ID or passphrase without the passphrase. The web setup screen's kit step (S35 task 3) is described below; the printable instructions and the Android step are still to do. This slice supplies `ExportKit`, `OpenKit`, `ImportKit` and `Kit.Matches` for them.

**Setup kit step** (S35 task 3). After first-run setup the web app holds the person on a Save your recovery kit screen: passphrase typed twice (12 characters or more) and the account password, which turns on Server Admin Mode; the kit downloads; the person chooses the saved file and the server opens it, checks it holds this server's keys (`Kit.Matches`) and records `recovery_kit_saved` in `instance_state`. `GET /v1/recovery-kit` (any signed-in person) says whether it is saved; `POST /v1/recovery-kit` and `POST /v1/recovery-kit/confirm` need Server Admin Mode, are `no-store`, and the kit is never kept on the server. The hold is in the web client, not the server (a reload leaves the screen), so Install.md also gives the command-line way (Proposed). An existing install can make the kit with `famlogic kit export`.

**Vault bridge** ([02L](#d-02l)). Only `shared-ordinary` records of vault-eligible families (lists, checklists, tasks, chores, routines, recipes, meal weeks, meetings, maintenance notes, profiles' non-sensitive cards) are mirrored to Markdown. The app DB holds policy and identity; the Markdown body and named content fields are authoritative for content. A watcher (inotify, with a periodic rescan fallback) validates external edits against the schema, applies them as a command attributed to the configured vault editor identity, and keeps the last valid state plus a conflict copy when validation fails. Folder naming: readable, by group and title, with the ID inside each note ([OPEN-09](#open-09)).

**Built so far (S12, tasks and meetings).** Shared tasks and checklists that everyone in the group can see are kept as notes at `<vault>/<Group name>/Tasks/<Title>.md` (readable names, a short id in brackets only when two titles match; a rename moves the file; the `famlogic_id` line ties a note to its record). The front matter shows id, group, owner, visibility, revision, kind, status, priority, start, due, assignees and repeat; the body is `# Title`, free notes, then `- [ ] item <!--id-->` lines. The reader accepts changes to the title, notes, items (add, rename, remove), priority, start and due. Owner, visibility, assignees, status, repeat and ticks are read-only: a changed value is ignored, the note is rewritten from the record, and a review item says what was ignored. A change is read as the difference between the note and the note as last written, and applied through the tasks service from that revision as the group's chosen vault editor, so the app's rules apply and a newer app change merges or is kept for review (02M). A note that cannot be read, has another `famlogic_id`, breaks a rule, or is edited when no editor is set is restored from the record and a copy of the edit is kept in `<vault>/<Group name>/_Review/` with the reason; Group Admins see these under Vault and mark them handled. Unknown front-matter lines are kept. A watcher with a timed pass keeps notes current in both directions, and pauses with the other outbound work after a restore. **Meetings (task 4).** Meetings shared with the whole group are kept as `<Group name>/Meetings/<Title>.md`: front matter with id, group, organizer, revision, state, date and chair; the body is `# Title`, a `## Topic` heading with its text and the jobs as ticked lines, and a final `## Minutes` section. The minutes are the one part written from outside (Proposed): text under `## Minutes` becomes the meeting's minutes through the meetings service, as the vault editor, so who may run a meeting and the closed-meeting rule still apply, and minutes also changed in the app since the note was written are kept for review. Topics, jobs, state, date and chair are read-only: a changed value is ignored, the note is rewritten and a review item says what was ignored. Tasks shared with chosen people, and every other family, are not mirrored yet (Proposed). **Recipes (task 5).** A recipe shown to the whole group is a note at `<vault>/<Group name>/Recipes/<Title>.md`, at its latest revision: title, how many it serves, ingredients, numbered steps and a Notes section. A private recipe is never written. Only the notes are written from outside (Proposed): ingredient quantities and units drive scaling and shopping lists, so they are changed in the app. Text under "## Notes" saves a new revision with the notes changed, so a meal planned with an older revision keeps what it was planned with; a changed title, ingredient, step or servings count is ignored and reported, and notes changed in the app too since the note was written are kept for review. **Meal weeks (task 6).** The meal plan is written one note a week (Monday to Sunday) at `<vault>/<Group name>/Meals/Week of <Monday>.md`, a day heading and one line per planned meal with its slot, title, how many it serves and whether it is leftovers. The plan belongs to the whole group, so every planned meal is written, without who cooks it. The note is read-only (Proposed): a meal pins a recipe revision and links to leftovers and the shopping handoff, so the plan is changed in the app; an edit to a note is reported and the next pass writes the plan back. Chores and routines are tasks of those kinds, so shared ones are already written with the tasks and carry their kind in the front matter. **Maintenance notes (task 7).** An asset everyone in the group may read is a note at `<vault>/<Group name>/Maintenance/<Name>.md`: where it is, its details, its current jobs (with any season) and what was done, newest first. Costs, receipts and a vehicle's driver card have their own permissions and are never written. The note is read-only (Proposed): readings never go down and a schedule change never rewrites the past, so they are changed in the app; an edited note is reported and the next pass writes it back. An archived asset is not written. **Family cards (task 8).** A card shown to the whole group is a note at `<vault>/<Group name>/People/<Name>.md` with the name, preferred name, pronouns, birthday and the plain family sections: likes, routines, a pet's identity and feeding, and custom sections. Contact details, relatives and emergency contacts, school, sizes, health, vet, gift ideas, anything sealed or shown to fewer people, and the photo are never written (Proposed). The note is read-only: an edited note is reported and the next pass writes the card back.

**History, recycle bin, conflicts** ([02M](#d-02m), [02N](#d-02n)). Every write stores the prior revision (encrypted if the record is). Deletes set `deleted_at`; a retention job purges after the configured window. A write carrying a stale `revision` is merged field by field when the changed fields don't overlap; otherwise both versions are kept as a conflict for review. Money and audience fields never auto-merge.

**Audit.** Append-only table, each row hashing the previous; retained 365 days by default ([02N](#d-02n)). Covers grants, presets, admin appointments, elevation and every elevated private read, deletes, restores, exports, key operations, backups and restores. *Built so far (23 December 2026, XC-AUDIT-T1):* the table and its chain check, elevation and every elevated Server Admin request, private opens, the one-time copy of the older partial logs, the 365-day purge, and the console view. *Added with XC-AUDIT-T2:* grants, presets and admin appointments, sign-in and key changes, chat supervision, emergency card opens, exports and the retention purge, each recorded after it succeeds and never allowed to hold up Safety. *Chat reports added with XC-AUDIT-T3.* *Terminal commands and group-level removals and restores added with XC-AUDIT-T5.* Ordinary deletes are recorded too, one entry per action with ids only; the console's Show filter hides or isolates them.

<a id="sync"></a>
### 12.6 API, sync and offline

- **API style.** `/v1` JSON over HTTPS. Reads are `GET` resources; writes are commands (`POST /v1/groups/{g}/commands` with the [command envelope](#s9)) so that clients, Steward and MCP share one write path. Results: `saved`, `needs_choice`, `denied`, `conflict`, `queued`, `pending_approval`, `failed`.
- **Idempotency.** `(principal, group, requestId)` is stored with the result for 7 days (proposed). Same payload → the original receipt; different payload → `conflict`.
- **Change feed.** Each group has a monotonically increasing sequence. `GET /v1/groups/{g}/changes?after=N` returns the records this principal may read that changed after N, plus tombstones for records that left their view (deleted, unshared, membership change). A gap or a policy change forces a full authorized refresh.
- **Live hints.** One SSE stream per device: `{group, seq}` only. Never record contents.
- **Offline** ([04D](#d-04d)). Clients keep an encrypted local cache and an outbox of deferrable commands with their `requestId` and expected revision. Not deferrable: admin elevation, grants and presets, sharing changes, deletes of others' records, bulk actions, money transfers between categories. Shared devices default to a 24-hour cache limit (proposed) and never cache private records.

<a id="delivery"></a>
### 12.7 Notifications and background work

- **Outbox.** Every notification is an outbox row per recipient device: category, group, record reference, preview level, priority. Delivery rechecks policy, quiet hours ([03J](#d-03j)) and the device's disclosure rules ([04C](#d-04c)) at send time, not at write time.
- **Channels.** SSE when the app is open; Web Push for installed PWAs (including iPhone and iPad home-screen web apps); Android through its own persistent connection, or UnifiedPush where the family runs a distributor ([OPEN-08](#open-08)); ntfy, including on desktops (IDEA-362); Pebble through the phone app. Urgent safety alerts (SOS) bypass quiet hours and use the highest priority each channel offers.
- **ntfy** (added 13 December 2026, IDEA-362). ntfy is a notification channel like the others: each subscription can be revoked on its own, and delivery and preview level are tested separately, so a revoked subscription gets nothing and a private record never appears in an ntfy preview beyond what the device's disclosure rules allow.
- **Jobs.** A durable job table keyed by `(source key, occurrence start)`; a run is claimed with a lease, executed, and recorded once. Catch-up after downtime follows each job's policy (`run_once`, `skip`, `run_all`). Time zones are named per group; daylight-saving gaps and overlaps resolve per RFC 5545 ([TIME-01](#s10)). **Built in S13 task 2 (Proposed engineering choices):** a new source never runs occurrences from before it was created; occurrences are recorded when they fall due and each one exactly once, including the ones a catch-up policy skips, so there is a record of what was missed; the default policy is `run_once` with a 5-minute grace; a run that fails is retried after 1, 2, 4 minutes and so on, up to 5 attempts, then marked failed and left for an admin; jobs pause while the post-restore outbound hold is on. **Built in S13 task 1 (Proposed engineering choices):** an occurrence key is its wall-clock start in the schedule's zone (`2026-03-08T02:30:00`, or the date alone for all-day), not the UTC instant; a wall time the clocks skip runs once, just after the gap, and a wall time that happens twice runs once, the first time; two wall times a gap squeezes onto one instant count once; sub-daily frequencies, BYWEEKNO and BYEASTER are refused, not guessed.

<a id="ci-release"></a>
### 12.8 CI, environments and releases

| Workflow | Runs on | Does | Publishes |
|---|---|---|---|
| `ci.yml` | Every pull request and push to `main` | Contracts lint and codegen check; Go vet, tests and race tests; web typecheck, tests, build; Android unit tests for all four product × edition variants; Pebble build; conformance suite against a real server with fixtures; real-data guard | Nothing |
| `dev-release.yml` | Manual dispatch on `main` with "publish" ticked; on a pull request that changes it, a rehearsal that publishes nothing | Builds `.dev` debug APKs (app and launcher, both editions) re-signed with one development key (secrets `FAMLOGIC_DEVSIGN_KEYSTORE_B64`, `FAMLOGIC_DEVSIGN_PASSWORD`); image `ghcr.io/pretendgineering/famlogic-v1:edge` and `:1.0.0-alpha.N` for amd64 and arm64; `versionCode` is the run number so updates install over each other; the workflow fails before pushing if the server, an app or the published image reports another version than the release; the signed apps and an `apps.json` are put in the image at `/apps` | GitHub **pre-release** only, with `SHA256SUMS` and `install.sh` |
| `release.yml` | Added only at cutover (S37), tag `v1.0.0` | Production app IDs and signing key; `famlogic:latest` | Full release |

**Screenshot tests (added 13 December 2026, IDEA-401, v1.0 part).** Screenshot tests cover representative key screens at phone, tablet, TV and web sizes, in each theme, using the [synthetic generator](#synthetic-generator)'s fixtures. Every screen on every pull request is after v1.0 ([§14](#later-ideas)). Documentation stays versioned in the repository; a public documentation site is after v1.0 (IDEA-403).

**Real-data guard.** A CI step fails if fixtures or tests contain names, coordinates, phone numbers or addresses outside the synthetic fixture vocabulary (Cedar, Lake, Jules, Robin, Casey, Sam …), or files from a prototype data directory.

**Environments.** `dev` (a developer's machine, port 8090 proposed), `test-household` (a disposable server for device testing with synthetic data), and later `trial` (the 30-day household trial under [05C](#d-05c)). None shares a volume, key or vault with the prototype.

<a id="slices"></a>
### 12.9 Build slices

Each slice is independently reviewable and leaves `main` releasable as a pre-release. A slice is done when its exit checks pass in CI and its manual checks are recorded in the [result format](#s10). Slices inside a milestone can overlap once their dependencies are done.

| Slice | Milestone | Delivers | Depends on | Exit checks |
|---|---|---|---|---|
| S00 · Scaffolding | M0 | Repo layout, `contracts/`, codegen, `ci.yml`, fixture generator, real-data guard | — | CI green on an empty server and clients |
| S01 · Server core | M1 | Config, SQLite and migrations, journal, data layout, `/healthz`, Docker image `famlogic-v1`, compose file | S00 | Clean start, restart, downgrade refusal |
| S02 · Crypto | M1 | Key hierarchy, envelope encryption, recovery kit export and import | S01 | Copied DB and backup unreadable without keys |
| S03 · Identity | M1 | Accounts, Argon2id, device pairing codes, sessions, revocation, first-run bootstrap (AUTH-01) | S01 | ADM-01, concurrent bootstrap race, [QA-FAMILY](#area-family), [QA-DEVICES](#area-devices) |
| S04 · Groups | M1 | Groups, invitations, equal Group Admins, switch, archive and delete with recovery period | S03 | [QA-GROUPS](#area-groups), GRP-02 |
| S05 · Policy | M1 | Presets with overrides, capability catalog, audiences, sharing levels, Tag/Share/Assign, effective-permissions preview, Server Admin elevation and audit | S04 | ISO-01, ADM-02, ADM-03, AUD-01–03, GRP-01 |
| S06 · Recovery | M1 | Revisions, recycle bin, conflicts, retention jobs, backup and clean restore | S02, S05 | DATA-01, DATA-02, REST-01 |
| S07 · Delivery core | M1 | Settings catalog, outbox, SSE, Web Push, quiet hours, group notification modes | S05 | 03J acceptance, revoked-device delivery |
| S08 · Client base | M2 | Generated clients, change feed, offline outbox, sign-in and group switch on web and Android | S07 | ISO-02, OFF-01 (sync parts) |
| S09 · Design system | M2 | Tokens, components, Standard and Easy Viewing, both clients | S08 | UI-01, accessibility checks |
| S10 · Home | M2 | One tile catalog, grid, layouts per membership and device, managed Home, basic simulator | S09 | UI-02, UI-03, [QA-HOME](#area-home), [QA-SIM](#area-sim) |
| S09A · Android screens | M2 | Compose design system on the shared tokens, server address, first-run setup, sign in, groups and switcher, Appearance (View, Theme, Colors), Home display; screenshot tests on the JVM | S09, S10 | AUTH-01 (Android part), UI-01 (Android screens), UI-02 (Android grid) |
| S11 · Tasks core | M2 | Tasks shell, single tasks, checklists | S10 | **FLOW-01** on Android and web, [QA-TASKS](#area-tasks), [QA-SINGLE](#area-single), [QA-CHECK](#area-check) |
| S12 · Vault bridge | M2 | Markdown writer, reader, watcher, validation, conflict copies | S11 | 02L acceptance, DATA-01 |
| S13 · Recurrence | M3 | Jobs engine, RRULE, occurrences, catch-up | S06 | TIME-01 |
| S14 · Chores family | M3 | Chores and rotation, rewards and stars, habits, trades | S13 | QA-CHORES, QA-REWARDS, QA-HABITS, QA-TRADE |
| S15 · Routines | M3 | Routines, conditions, picture steps, alternate launch | S13 | QA-ROUTINES, TV-01 (routine parts) |
| S16 · Tools shell | M3 | Tools area, per-group enablement, Timelines, Wake Up Clock, Timers & Stopwatches | S13 | QA-TOOLS, QA-TIME, QA-WAKE, [QA-TIMERS](#area-timers) |
| S17 · Calendar | M3 | Layers, events, invitations, CalDAV, .ics feeds, external invitations | S13 | QA-CAL |
| S18 · Chat | M4 | Conversations, media, supervision (02B–02D), edits and deletes, history for new participants | S07 | CHAT-01, QA-CHAT |
| S19 · Map and places | M4 | Location sharing, history, places, fences, reminders | S07 | QA-MAP, QA-FENCES |
| S20 · Safety | M4 | Check-ins, SOS, rides, nudges | S19 | QA-SAFETY |
| S21 · Feed and board | M4 | Family Feed with retention, Bulletin Board | S07 | QA-FEED, QA-BOARD |
| S22 · Meals | M4 | Meal plans, recipes, pantry and shopping | S11 | QA-MEALS, QA-RECIPES, QA-PANTRY |
| S23 · Profiles | M4 | Profiles, caregiver page, pets, contacts | S05 | QA-PROFILES, QA-PETS, QA-CONTACTS |
| S24 · Displays | M4 | Family Display, TV mode, picture frame, Immich, shared-device identification | S10, S15 | QA-DISPLAY, QA-MEDIA, TV-01 |
| S25 · Launcher | M4 | Launcher modes, conditional access, screen time | S24 | QA-LAUNCH, QA-SCREENTIME |
| S26 · Small tools | M4 | Family Meetings, Progress Tracker, Weather Alerts | S16 | QA-MEETING, QA-PROGRESS, QA-WEATHER |
| S27 · Maintenance | M5 | Maintenance, home care, vehicles, other assets, Fuel & Mileage | S13 | QA-MAINT, QA-HOUSE, QA-VEH, QA-ASSET, QA-FUEL, FLOW-03 |
| S28 · Budget | M5 | Budget, bills and subscriptions | S06 | **FLOW-02**, QA-BUDGET, QA-BILLS |
| S29 · Health | M5 | Health and wellness, caregiver limits | S06 | QA-HEALTH |
| S30 · API and MCP | M5 | Agent grants, HTTP API coverage, MCP, subscriptions | S05 | AUTH-API, FLOW-05, QA-API |
| S31 · Steward and speech | M5 | Skills, model adapters, confirmations, dictation, read-aloud | S30 | AI-01, AI-02, SPEECH-01, QA-STEWARD, QA-VOICE |
| S32 · Trip Planner | M6 | Trips, itineraries, links to calendar and checklists | S17 | QA-TRAVEL |
| S33 · Cameras | M6 | On-demand camera viewing | S24 | QA-CAM |
| S34 · Wearables | M6 | Pebble watchapp, FamLogic Face, Index 01 | S31 | WEAR-01, QA-COMPANION |
| S35 · Operations | M6 | Server admin console, recovery drills, install docs, TrueNAS, ARM64 | S06 | REST-02, CLIENT-01, QA-OPS |
| S36 · Clean-install rehearsal | M6 | Fresh install on both architectures, setup from a browser alone, restore from nothing | all data slices | 05C install and recovery checks, QA-OPS |
| S37 · Release | M6 | Production IDs and signing, `release.yml`, 30-day trial, independent household install | everything | [05C](#d-05c) gates, REL-01, Taylor's approval |

Calendar is built in M3 (S17) because routines and recurrence share its engine; the earlier M4 placement in §10.1 is superseded by this table.

<a id="ideas-slices"></a>
**Ideas accepted for v1.0 on 13 December 2026** ([§13](#ideas-review)) join the slices in this table; the owner confirmed the placements on 14 December 2026. Their checks join that slice's exit checks. No slice is started by this list.

| Slice | Ideas added (owner review, 13 December 2026) |
|---|---|
| [S00](#slices) | 400 Synthetic family generator ([Synthetic generator, §10.2](#synthetic-generator)) |
| [S04](#slices) | 324 Group invites by QR on the TV ([Onboarding, 06B](#d-06b)) |
| [S05](#slices) | 402 Permission matrix test ([Permission testing, §12.4](#permission-testing)) |
| [S06](#slices) | 004 Undo bar ([Undo](#xc-undo)) |
| [S07](#slices) | 010 Daily digest notification ([03J](#d-03j)) · 362 ntfy ([§12.7](#delivery)) |
| [S08](#slices) | 014 Offline banner that says what still works ([04D](#d-04d)) |
| [S09](#slices) | 381 Dyslexia-friendly font option ([XC-ACCESS](#xc-access)) · 382 Several languages ([XC-LANG](#xc-lang)) · 383 Colour-blind safe palettes ([XC-ACCESS](#xc-access)) · 384 Switch access and big-target mode ([XC-ACCESS](#xc-access)) · 401 Screenshot tests ([§12.8](#ci-release)) |
| [S10](#slices) | 001 Today view ([Home, 06D](#d-06d)) · 011 Share sheet target ([Android](#xc-android)) · 012 Home-screen widgets ([Android](#xc-android)) · 013 Quick Settings tiles ([Android](#xc-android)) · 020 Tile gallery with live previews ([Home](#area-home)) · 021 Pages on Home ([Home](#area-home)) · 022 Time-of-day Home ([Home](#area-home)) · 023 Layout sharing ([Home](#area-home)) · 024 Tile badges ([Home](#area-home)) · 321 "What does Sam see?" ([Account Experience Simulator](#account-simulator)), basic preview · 323 Grandparent-light accounts ([Easy Viewing](#easy-viewing)) |
| [S11](#slices) | 002 Universal quick add ([Quick Add](#xc-quickadd)) · 003 Search everything ([Universal Search](#xc-search)) · 108 Task dependencies ([Single Tasks, 06U](#d-06u)) |
| [S13](#slices) | 005 Snooze ([Snooze](#xc-snooze)) · 109 Recurring checklist resets ([Checklists, 06V](#d-06v)) |
| [S14](#slices) | 101 Chore difficulty and fairness view ([Chores, 06W](#d-06w)) · 102 Chore marketplace ([Chores, 06W](#d-06w)) · 104 Savings goals for stars ([Rewards, 06Y](#d-06y)) · 111 Seasonal chores ([Chores, 06W](#d-06w)) |
| [S15](#slices) | 106 Routine timer mode ([Guided routines](#guided-routines)) · 107 "Done for today" ([Routines, 06X](#d-06x)) |
| [S16](#slices) | 222 Timer tool ([Timers & Stopwatches](#area-timers)) · 223 Wake Up Clock: gentle sunrise ([Wake Up Clock, 06AN](#d-06an)) |
| [S17](#slices) | 006 Away mode / vacation mode ([Day Profiles](#xc-dayprofiles)) · 007 School-day and no-school-day calendars ([Day Profiles](#xc-dayprofiles)) · 008 Shared custody schedule ([Day Profiles](#xc-dayprofiles)) · 026 Countdown tile ([Calendar](#area-cal)) · 080 Leave-by reminders ([Calendar, 06Q](#d-06q)) · 081 Who's driving ([Calendar, 06Q](#d-06q)) · 083 Packing list from event type ([Checklists](#area-check)) · 084 Birthday and anniversary calendar ([Calendar](#area-cal)) · 085 Conflict hints ([Calendar, 06Q](#d-06q)) |
| [S18](#slices) | 060 Turn a message into a task, event or list item ([Chat](#area-chat)) · 061 Polls in chat ([Shared polls](#xc-polls)) · 062 Scheduled messages ([Chat, 06J](#d-06j)) · 065 Pinned messages ([Chat, 06J](#d-06j)) · 322 Coming-of-age handover ([Managed Account Handover](#account-handover)) |
| [S19](#slices) | 040 ETA sharing ([Map, journeys](#journeys)) · 041 Arrival prediction ([Map, journeys](#journeys)) · 042 "I'm leaving now" ([Map, journeys](#journeys)) · 043 Battery-aware sharing ([Map](#area-map)) · 049 Location precision per place ([Map, privacy zones](#privacy-zones)) · 300 Drive mode on the phone ([XC-DRIVE](#xc-drive)) · 320 Privacy check-up ([Location sharing, 06F](#d-06f)) |
| [S20](#slices) | 048 Safe-walk ([Safety](#area-safety)) |
| [S21](#slices) | 025 Note tile ([Bulletin Board](#area-board)) · 067 Kudos posts ([Family Feed](#area-feed)) · 069 Board post expiry by event ([Bulletin Board, 06O](#d-06o)) · 070 Read receipts on Board notices ([Announcement & Acknowledgment](#announcements)) |
| [S22](#slices) | 120 Recipe import from a web page ([Recipes, 06AC](#d-06ac)) · 121 Cooking mode ([Recipes, 06AC](#d-06ac)) · 122 Recipe scaling and unit conversion ([Recipes, 06AC](#d-06ac)) · 123 "What can I make?" ([Pantry, 06AD](#d-06ad)) · 124 Meal rotation suggestions ([Meals, 06AB](#d-06ab)) · 125 Dietary tags per person ([Meals, dietary](#dietary)) · 126 Shopping list sorted by shop aisle ([Pantry, 06AD](#d-06ad)) · 127 Use-by reminders ([Pantry, 06AD](#d-06ad)) · 128 Who's home for dinner ([Meals, 06AB](#d-06ab)) · 129 Cook assignment ([Meals, 06AB](#d-06ab)) |
| [S23](#slices) | 027 Contact tile ([Contacts](#area-contacts)) · 142 Size reminders ([Profiles, 06AP](#d-06ap)) · 143 Gift ideas list ([Profiles, 06AP](#d-06ap)) |
| [S24](#slices) | 066 Photo albums from chat ([Picture frame and media, 06AY](#d-06ay)) · 240 Presence-aware display ([Family Display, 06AX](#d-06ax)) · 241 Morning board ([Morning Board](#morning-board)) · 243 Display "announce" ([Household announcements](#household-announcements)) |
| [S25](#slices) | 226 Screen Time: homework first ([Launcher, 06AZ](#d-06az)) · 244 Kid's tablet bedtime wind-down ([Launcher, 06AZ](#d-06az)) · 245 Launcher: app requests ([Launcher, 06AZ](#d-06az)) · 304 Launcher car mode for aftermarket Android head units ([Launcher, Car mode](#car-mode)) · 305 Automatic trip logging into Fuel & Mileage ([Fuel & Mileage, 06AI](#d-06ai)), trips from Car mode, logged once Fuel & Mileage (S27) exists · 321 "What does Sam see?" ([Account Experience Simulator](#account-simulator)), Launcher and Screen Time parts |
| [S26](#slices) | 051 Weather on the map ([Weather Alerts](#area-weather)) · 103 Streaks and gentle goals ([Progress Tracker, 06AL](#d-06al)) · 220 Family Meetings: recurring agenda items ([Family Meetings, 06AK](#d-06ak)) · 221 Family Meetings: rotating chair ([Family Meetings, 06AK](#d-06ak)) · 224 Progress Tracker: shared family goal ([Progress Tracker, 06AL](#d-06al)) |
| [S27](#slices) | 200 Warranty expiry reminders ([Other assets, 06AH](#d-06ah)) · 201 Manuals and receipts ([Maintenance, document library](#asset-documents)) · 203 Vehicle documents and renewals ([Vehicles, 06AG](#d-06ag)) · 206 Glovebox sheet ([Vehicles, 06AG](#d-06ag)) |
| [S28](#slices) | 105 Allowance ([Budget, 06AU](#d-06au)) · 180 Bill reminders through Chores ([Bills, 06AV](#d-06av)) · 181 Subscription audit ([Bills, 06AV](#d-06av)) · 182 Shared expense splitting ([Budget, shared expenses](#shared-expenses)) · 183 Kids' money pots ([Budget, 06AU](#d-06au)) |
| [S29](#slices) | 161 Illness log ([Health, 06AS](#d-06as)) · 163 Water and sleep check-ins ([Health, 06AS](#d-06as)) · 164 Appointment prep notes ([Health, 06AS](#d-06as)) |
| [S31](#slices) | 064 Voice message transcripts ([Chat](#area-chat)) · 261 Steward suggestions ([Steward suggestions](#steward-suggestions)) · 264 Steward for children ([Voice, 06BB](#d-06bb)) · 265 Model health page ([Server, 06BD](#d-06bd)) · 380 Read-everything-aloud mode ([Read-aloud modes](#read-aloud)) |
| [S32](#slices) | 087 Trip day pages ([Family Display, 06AX](#d-06ax)) |
| [S33](#slices) | 242 Doorbell on the TV ([Cameras, event notifications](#camera-events)) |
| [S34](#slices) | 281 Shopping list on the watch ([Pebble Shopping Mode](#pebble-shopping)) |
| [S35](#slices) | 325 Data export per person ([Export My Data](#export-my-data)) · 340 Off-site backup targets ([Backup destinations](#backup-destinations)) · 341 Health page and status tile ([Server, 06BD](#d-06bd)) · 342 One-line installers ([§12.11](#ops-plan)) · 343 Remote access guide ([Guided remote access](#remote-access)) · 344 Demo mode ([§12.11](#ops-plan)) |


<a id="migration-map"></a>
### 12.10 Prototype data

v1.0 imports nothing from the prototype ([05A](#d-05a), superseded 13 December 2026). Every household starts with a clean install. The prototype's files (`famlogic.json`, `chat.db`, the vault) are not read, converted or used as test fixtures. What the prototype did is described in plain words in each workspace's **What the prototype does**, and that is the only way its design reaches v1.0.

<a id="ops-plan"></a>
### 12.11 Deployment and operations

- **Install.** `docker compose up -d` with one data volume, one key mount and a vault path; first run opens a setup page that creates the first Server Admin, the first group and the recovery kit ([06B](#d-06b), AUTH-01). Works on x86-64 and ARM64. Docker Compose and TrueNAS are maintained installation paths (IDEA-342); one-line installers for other platforms are after v1.0 ([§14](#later-ideas)).
- **Demo mode** (IDEA-344). A local, resettable demo built with the synthetic family generator ([§10.2](#s10)), fully isolated from real accounts, uploads and notifications. There is no public hosted demo.
- **Configuration.** Environment variables only for deployment facts (paths, port, public URL, tile server, optional providers). Everything a family changes lives in the settings catalog, not in env vars.
- **Health.** `/healthz` (process up), `/readyz` (DB, keys, vault writable, jobs running). The admin console shows backup age, last restore drill, disk use, job lag and failed deliveries.
- **Upgrades.** Migrations run forward only; before a migration the server takes a recovery point. A newer schema refuses to start on an older binary. Rollback = previous image + matching recovery point ([05D](#d-05d)).
- **Backups.** Daily recovery points of the DB (online backup), vault and blobs, encrypted with the backup key, kept per the configured schedule; copied to the destinations the admin configures (local directories, network storage, USB, S3-compatible storage, SFTP), each with its own schedule and retention ([backup destinations](#backup-destinations); superseded 13 December 2026 from “a mounted path; cloud targets are proposals”). Restore drill from the admin console onto a fresh instance.

<a id="risk-register"></a>
### 12.12 Engineering risk register

| Risk | Where it bites | Mitigation in this plan | Proof |
|---|---|---|---|
| Policy drift between handlers | Every module | One `policy.Decide`, capability catalog, conformance tests per action | Conformance suite |
| Leaks through derived data | Counts, search, previews, notifications, Steward | Projections and deliveries call policy; private search in memory only | ADM-02, AI-01 |
| Vault edits bypassing rules | Markdown | Edits become commands under a configured identity; policy fields ignored | DATA-01, 02L acceptance |
| SQLite write contention | Busy households, jobs | WAL, short transactions, one writer goroutine per DB | Load test with fixture household |
| Key loss | Encryption | Mandatory recovery kit, restore drill before trial | REST-01 |
| Android background limits | Notifications, location | Foreground service with visible notification, UnifiedPush option, documented per device | WEAR-01, device matrix |
| iOS PWA limits | Push, background | Web Push for installed PWA; document what iOS doesn't allow | CLIENT-01 |
| Recurrence edge cases | Routines, chores, calendar | One RRULE engine, keyed occurrences | TIME-01 |
| Scope creep | Schedule | Slices with exit checks; deferred list in [launch boundaries](#launch-boundaries) | Slice reviews |

<a id="decision-queue"></a>
## 13. Owner decision queue

Decisions only the owner can make, in the order they block work. They are taken one at a time; each answer is recorded here with its date and the sections it changed, and its status moves from **Open** to **Decided**. Engineering choices not listed here are proposals in [§12](#build-plan) that the builder may settle with evidence.

**All ten are settled as of 13 December 2026:** eight decided and two withdrawn with the prototype import. Nothing in this queue blocks the first slice. New owner questions found during the build are added below with the next number.

| # | ID | Decision | Blocks | Status |
|---:|---|---|---|---|
| 1 | [OPEN-05](#open-05) | App database engine | S01 | Decided 13 Dec 2026: SQLite |
| 2 | [OPEN-06](#open-06) | Web client technology | S08 | Decided 13 Dec 2026: Svelte |
| 3 | [OPEN-07](#open-07) | Encryption key custody | S02 | Decided 13 Dec 2026: separate key mount |
| 4 | [OPEN-08](#open-08) | Android notifications without Google | S07 | Decided 13 Dec 2026: connection + UnifiedPush |
| 5 | [OPEN-09](#open-09) | Vault folder naming | S12 | Decided 13 Dec 2026: readable names |
| 6 | [OPEN-10](#open-10) | Second factor for Server Admin Mode | S05 | Decided 13 Dec 2026: optional TOTP |
| 7 | [OPEN-01](#open-choices) | Migrating prototype circles | — | Withdrawn 13 Dec 2026: no import |
| 8 | [OPEN-02](#open-choices) | Migrating children's chats | — | Withdrawn 13 Dec 2026: no import |
| 9 | [OPEN-03](#open-03) | Where Screen Time lives | S25 | Decided 13 Dec 2026: tool, per Launcher device |
| 10 | [OPEN-04](#open-choices) | Weather Alerts outside the United States | S26 | Decided 13 Dec 2026: US-only for v1.0 |

**Ideas backlog review, 13 December 2026:** fifteen individual questions (Q01–Q15) and twenty-six batches (B01–B11, L01–L15), numbered 11 onward, are recorded in [Ideas backlog review](#ideas-review).

**Settled later by evidence, not by a decision now:** Home collision behavior (design trial D10), default local model and speech voices (benchmarks on target hardware), cache lifetimes per data class (S08 measurements), and the shared-device cache limit (S24 trial).

<a id="open-05"></a>
#### OPEN-05 · App database engine

- **(a) SQLite**, embedded in the server: one file in the data volume, nothing else to run. The prototype already uses it for chat.
- **(b) PostgreSQL** in a second container: more concurrent writers and more familiar to large deployments, but one more service for every household to run, back up and upgrade.

**Recommendation: (a).** A household's write volume is tiny, and [01](#d-01) asks for an install a reasonably technical family can run alone. The storage layer stays behind an interface, so managed hosting could add PostgreSQL later. **Status: Decided 13 December 2026, (a) SQLite.** The owner accepted the recommendation. PostgreSQL is not part of v1.0; adding it later needs a new decision.

<a id="open-06"></a>
#### OPEN-06 · Web client technology

- **(a) TypeScript + Svelte**: compiles to small static files, simple component model, good PWA support.
- **(b) TypeScript + React**: the largest ecosystem and hiring pool; heavier runtime and more boilerplate.
- **(c) TypeScript with plain web components**: no framework, closest to the prototype's hand-written `app.js`; more code to write for state and routing.
- **(d) Kotlin Multiplatform with Compose for web**: share UI code with Android; web output is less mature for accessibility, text input and page size.

**Recommendation: (a).** **Status: Decided 13 December 2026, (a) TypeScript + Svelte.**

<a id="open-07"></a>
#### OPEN-07 · Encryption key custody

- **(a) Key file in the data volume** plus a recovery kit: unattended restarts work, but anyone who copies the whole volume gets the key with the data.
- **(b) Passphrase typed at every server start**: strongest against a stolen disk, but the server can't restart on its own after a power cut or update.
- **(c) Key file on a separate mount** (a Docker secret or a second folder, outside the data volume and its backups) plus a mandatory recovery kit: unattended restarts work, and a copy of the data volume or a backup alone reveals nothing.

**Recommendation: (c).** Setup refuses to finish until the recovery kit is saved. **Status: Decided 13 December 2026, (c).** The server starts unattended; it refuses to start if the key mount is missing or sits inside the data volume, and says why.

<a id="open-08"></a>
#### OPEN-08 · Android notifications without Google

Google's push service (Firebase) needs a developer-owned project and server credentials, which every self-hosted server would have to share. That amounts to a hosted FamLogic service, which [01](#d-01) rules out.

- **(a) Persistent connection only**: the app keeps a connection open from a foreground service, as the prototype does. Works everywhere; uses some battery; shows a permanent notification.
- **(b) Persistent connection, plus optional UnifiedPush**: families who run a UnifiedPush distributor (such as ntfy) get battery-friendly push; everyone else keeps (a).
- **(c) Firebase in the Google edition** through a relay Taylor operates.

**Recommendation: (b), in both editions.** Web and PWA use Web Push, which needs no developer account. **Status: Decided 13 December 2026, (b), in both editions.** No Firebase and no developer-operated relay.

<a id="open-09"></a>
#### OPEN-09 · Vault folder naming

- **(a) Readable**: `Cedar/Lists/Shopping.md`. Easy in Obsidian; renaming a group or note moves files, and FamLogic tracks them by the ID inside.
- **(b) ID paths**: `groups/g_01H…/lists/l_01H….md`. Never moves; hard to browse by hand.

**Recommendation: (a).** **Status: Decided 13 December 2026, (a) readable names.** Files are named from the group and the record's title (`Cedar/Lists/Shopping.md`); each note carries its `famlogic_id`, so a rename moves the file without breaking links, and two records with the same title get a short suffix.

<a id="open-10"></a>
#### OPEN-10 · Second factor for Server Admin Mode

- **(a) Password only**, re-entered to elevate.
- **(b) Optional authenticator app (TOTP)**, encouraged during setup.
- **(c) Required authenticator app or passkey** for every Server Admin.

**Recommendation: (b)** for v1.0, with passkeys considered after v1.0. **Status: Decided 13 December 2026, (b).** Setup recommends turning it on; each Server Admin can turn it on or off after reauthenticating, and recovery codes cover a lost phone.

<a id="ideas-review"></a>
### Ideas backlog review · 13 December 2026

Taylor reviewed every proposed idea in [`docs/Ideas.md`](Ideas.md) on 13 December 2026 and asked for the outcomes to be written into this specification. Of the 160 ideas, 109 are new or expanded v1.0 scope, 26 were already required (linked to the existing text, no scope added), 1 duplicates another (IDEA-247, covered by IDEA-304), 6 are split between v1.0 and later, and 18 are accepted for after v1.0 ([§14](#later-ideas)). Each idea's status in `docs/Ideas.md` links to where it went. Accepting an idea adds launch scope; it does not approve starting any slice. The owner's design principle from this review is [REQ-09](#s3).

**Individually decided questions.** Numbering continues the queue above.

| # | ID | Decision | Blocks | Status |
|---:|---|---|---|---|
| 11 | Q01 | Drive mode on the phone ([300](#xc-drive)) | S19 | Decided 13 Dec 2026: option B. v1.0, phone only; no auto-reply or status broadcast |
| 12 | Q02 | Today view ([001](#d-06d)) | S10 | Decided 13 Dec 2026: option B. v1.0, as an optional editable page |
| 13 | Q03 | Search everything ([003](#xc-search)) | S11 | Decided 13 Dec 2026: option C. v1.0 |
| 14 | Q04 | School-day and no-school-day calendars ([007](#xc-dayprofiles)) | S17 | Decided 13 Dec 2026: option C. v1.0, as Universal Day Profiles |
| 15 | Q05 | ETA sharing and “I'm leaving now” ([040](#journeys), [042](#journeys)) | S19 | Decided 13 Dec 2026: option C. v1.0, as journeys |
| 16 | Q06 | Routine timer mode ([106](#guided-routines)) | S15 | Decided 13 Dec 2026: option C. v1.0, as optional guided routines |
| 17 | Q07 | Dietary tags per person ([125](#dietary)) | S22 | Decided 13 Dec 2026: option C. v1.0 |
| 18 | Q08 | Shared expense splitting ([182](#shared-expenses)) | S28 | Decided 13 Dec 2026: option C. v1.0 |
| 19 | Q09 | Timer tool ([222](#area-timers)) | S16 | Decided 13 Dec 2026: option C. v1.0, a new eighth tool, Timers & Stopwatches |
| 20 | Q10 | Doorbell on the TV ([242](#camera-events)) | S33 | Decided 13 Dec 2026: option C. v1.0, camera event notifications inside FamLogic |
| 21 | Q11 | Launcher car mode for aftermarket head units ([304](#car-mode)) | S25 | Decided 13 Dec 2026: option C. v1.0, Car mode; Android Auto stays later |
| 22 | Q12 | Coming-of-age handover ([322](#account-handover)) | S18 | Decided 13 Dec 2026: option C. v1.0, Managed Account Handover |
| 23 | Q13 | Data export per person ([325](#export-my-data)) | S35 | Decided 13 Dec 2026: option C. v1.0, Export My Data |
| 24 | Q14 | Off-site backup targets ([340](#backup-destinations)) | S35 | Decided 13 Dec 2026: option C. v1.0, backup destinations |
| 25 | Q15 | Several languages ([382](#xc-lang)) | S09 | Decided 13 Dec 2026: option B. v1.0, localization-ready; English complete at launch |

**Batches.** Each batch was decided as a whole. The idea numbers link to where each one now lives; [`docs/Ideas.md`](Ideas.md) carries the same links.

| # | ID | Ideas | Blocks | Status |
|---:|---|---|---|---|
| 26 | B01 | 020 Tile gallery with live previews, 021 Pages on Home, 024 Tile badges, 025 Note tile, 027 Contact tile | S10 · S21 · S23 | Decided 13 Dec 2026, approved for v1.0. v1.0: [020](#area-home), [021](#area-home), [024](#area-home), [025](#area-board), [027](#area-contacts) |
| 27 | B02 | 005 Snooze, 014 Offline banner that says what still works, 080 Leave-by reminders, 084 Birthday and anniversary calendar, 085 Conflict hints | S08 · S13 · S17 | Decided 13 Dec 2026, approved for v1.0. v1.0: [005](#xc-snooze), [014](#d-04d), [080](#d-06q), [084](#area-cal), [085](#d-06q) |
| 28 | B03 | 108 Task dependencies, 109 Recurring checklist resets | S11 · S13 | Decided 13 Dec 2026, approved for v1.0. v1.0: [108](#d-06u), [109](#d-06v) |
| 29 | B04 | 121 Cooking mode, 122 Recipe scaling and unit conversion, 127 Use-by reminders | S22 | Decided 13 Dec 2026, approved for v1.0. v1.0: [121](#d-06ac), [122](#d-06ac), [127](#d-06ad) |
| 30 | B05 | 161 Illness log, 163 Water and sleep check-ins, 164 Appointment prep notes | S29 | Decided 13 Dec 2026, approved for v1.0. v1.0: [161](#d-06as), [163](#d-06as), [164](#d-06as) |
| 31 | B06 | 180 Bill reminders through Chores, 181 Subscription audit, 200 Warranty expiry reminders, 201 Manuals and receipts, 203 Vehicle documents and renewals | S27 · S28 | Decided 13 Dec 2026, approved for v1.0. v1.0: [180](#d-06av), [181](#d-06av), [200](#d-06ah), [201](#asset-documents), [203](#d-06ag) |
| 32 | B07 | 224 Progress Tracker: shared family goal, 226 Screen Time: homework first, 241 Morning board, 243 Display "announce" | S24 · S25 · S26 | Decided 13 Dec 2026, approved for v1.0. v1.0: [224](#d-06al), [226](#d-06az), [241](#morning-board), [243](#household-announcements) |
| 33 | B08 | 261 Steward suggestions, 281 Shopping list on the watch | S31 · S34 | Decided 13 Dec 2026, approved for v1.0. v1.0: [261](#steward-suggestions), [281](#pebble-shopping) |
| 34 | B09 | 321 "What does Sam see?", 323 Grandparent-light accounts, 343 Remote access guide | S10 · S25 · S35 | Decided 13 Dec 2026, approved for v1.0. v1.0: [321](#account-simulator), [323](#easy-viewing), [343](#remote-access) |
| 35 | B10 | 380 Read-everything-aloud mode, 381 Dyslexia-friendly font option, 383 Colour-blind safe palettes, 384 Switch access and big-target mode | S09 · S31 | Decided 13 Dec 2026, approved for v1.0. v1.0: [380](#read-aloud), [381](#xc-access), [383](#xc-access), [384](#xc-access) |
| 36 | B11 | 400 Synthetic family generator, 402 Permission matrix test | S00 · S05 | Decided 13 Dec 2026, approved for v1.0. v1.0: [400](#synthetic-generator), [402](#permission-testing) |
| 37 | L01 | 002 Universal quick add, 006 Away mode / vacation mode, 008 Shared custody schedule, 010 Daily digest notification | S07 · S11 · S17 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [002](#xc-quickadd), [006](#xc-dayprofiles), [008](#xc-dayprofiles), [010](#d-03j) |
| 38 | L02 | 011 Share sheet target, 012 Home-screen widgets, 013 Quick Settings tiles, 022 Time-of-day Home, 023 Layout sharing, 026 Countdown tile | S10 · S17 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [011](#xc-android), [012](#xc-android), [013](#xc-android), [022](#area-home), [023](#area-home), [026](#area-cal) |
| 39 | L03 | 041 Arrival prediction, 043 Battery-aware sharing, 045 Crash and fall detection, 048 Safe-walk, 050 Offline maps, 051 Weather on the map | S19 · S20 · S26 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [041](#journeys), [043](#area-map), [048](#area-safety); later: [045](#later-ideas), [050](#later-ideas); split: [051](#area-weather) |
| 40 | L04 | 060 Turn a message into a task, event or list item, 061 Polls in chat, 062 Scheduled messages, 063 Message translation, 064 Voice message transcripts, 065 Pinned messages | S18 · S31 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [060](#area-chat), [061](#xc-polls), [062](#d-06j), [064](#area-chat), [065](#d-06j); later: [063](#later-ideas) |
| 41 | L05 | 066 Photo albums from chat, 067 Kudos posts, 069 Board post expiry by event | S21 · S24 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [066](#d-06ay), [067](#area-feed), [069](#d-06o) |
| 42 | L06 | 081 Who's driving, 082 Carpool rotation, 083 Packing list from event type, 087 Trip day pages | S17 · S32 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [081](#d-06q), [083](#area-check), [087](#d-06ax); later: [082](#later-ideas) |
| 43 | L07 | 101 Chore difficulty and fairness view, 102 Chore marketplace, 103 Streaks and gentle goals, 104 Savings goals for stars, 105 Allowance, 107 "Done for today", 111 Seasonal chores | S14 · S15 · S26 · S28 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [101](#d-06w), [102](#d-06w), [103](#d-06al), [104](#d-06y), [105](#d-06au), [107](#d-06x), [111](#d-06w) |
| 44 | L08 | 120 Recipe import from a web page, 123 "What can I make?", 124 Meal rotation suggestions, 126 Shopping list sorted by shop aisle, 128 Who's home for dinner, 129 Cook assignment | S22 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [120](#d-06ac), [123](#d-06ad), [124](#d-06ab), [128](#d-06ab), [129](#d-06ab); split: [126](#d-06ad) |
| 45 | L09 | 142 Size reminders, 143 Gift ideas list, 162 Family walk tracker, 183 Kids' money pots, 184 Price watch | S23 · S28 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [142](#d-06ap), [143](#d-06ap), [183](#d-06au); later: [162](#later-ideas), [184](#later-ideas) |
| 46 | L10 | 220 Family Meetings: recurring agenda items, 221 Family Meetings: rotating chair, 223 Wake Up Clock: gentle sunrise, 240 Presence-aware display, 244 Kid's tablet bedtime wind-down, 245 Launcher: app requests, 246 Launcher: guest mode | S16 · S24 · S25 · S26 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [220](#d-06ak), [221](#d-06ak), [223](#d-06an), [244](#d-06az), [245](#d-06az); split: [240](#d-06ax); later: [246](#later-ideas) |
| 47 | L11 | 264 Steward for children, 265 Model health page, 282 Wear OS companion | S31 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [264](#d-06bb), [265](#d-06bd); later: [282](#later-ideas) |
| 48 | L12 | 205 Odometer from the phone's trips, 206 Glovebox sheet, 301 Chat in the car, 302 Family places in the car, 303 One-tap family actions in the car, 305 Automatic trip logging into Fuel & Mileage | S25 · S27 | Decided 13 Dec 2026, deferred ideas reviewed. later: [205](#later-ideas), [301](#later-ideas), [302](#later-ideas), [303](#later-ideas); v1.0: [206](#d-06ag); split: [305](#d-06ai) |
| 49 | L13 | 320 Privacy check-up, 324 Group invites by QR on the TV, 341 Health page and status tile, 342 One-line installers, 344 Demo mode | S04 · S19 · S35 | Decided 13 Dec 2026, deferred ideas reviewed. v1.0: [320](#d-06f), [324](#d-06b), [341](#d-06bd), [344](#ops-plan); split: [342](#ops-plan) |
| 50 | L14 | 360 Home Assistant, 361 Nextcloud, 362 ntfy, 363 Grocy, 364 Mealie or Tandoor, 365 Paperless-ngx | S07 | Decided 13 Dec 2026, deferred ideas reviewed. later: [360](#later-ideas), [361](#later-ideas), [363](#later-ideas), [364](#later-ideas), [365](#later-ideas); v1.0: [362](#delivery) |
| 51 | L15 | 401 Screenshot tests, 403 Living docs site | S09 | Decided 13 Dec 2026, deferred ideas reviewed. split: [401](#ci-release); later: [403](#later-ideas) |

**Revised from “doesn’t fit”:** [004](#xc-undo) Undo bar (option B); [049](#privacy-zones) Location precision per place (option C); [070](#announcements) Read receipts on Board notices (option C). All three are v1.0.

**Already required (26):** [009](#area-steward) Weekly review, [044](#area-fences) Place hours, [046](#area-safety) SOS practice mode, [047](#area-safety) Emergency card, [068](#d-06n) "On this day", [086](#area-travel) Trip budget and shared expenses, [088](#area-travel) Travel documents, [100](#area-chores) Photo proof, [110](#area-chores) Grown-up chores, [140](#d-06ap) Care Card for a babysitter, [141](#area-health) Growth log, [144](#d-06aq) Pet feeding check, [145](#d-06aq) Vet and vaccination reminders, [146](#d-06ar) Contact cards linked to things, [160](#d-06as) Medicine schedule with "given" ticks, [202](#d-06ah) Paint and parts notes, [204](#d-06ag) Tyre and seasonal swaps, [225](#d-06az) Screen Time: earn extra time, [260](#d-06ba) Morning briefing by voice, [262](#d-06ba) Explain why, [263](#d-06ba) Steward memory notes, [266](#d-04b) Voice profiles, [280](#d-06at) Chores and routine steps on the watch, [283](#d-06at) Index 01 gestures for chores, [345](#d-06bd) Update channels, [366](#d-06bc) Webhooks out. Each is recorded as covered in its workspace, sometimes with an added check; no new scope.

**Duplicate:** [247](#car-mode) Launcher: car mode is decided with IDEA-304 (Q11).

**Follow-up, 14 December 2026:** the owner accepted the recommendations on the questions left open by this review: the slice placements in [§12.9](#ideas-slices), the Timers & Stopwatches preset letters in the [tool index](#tools), IDEA-342 and IDEA-344 in [§12.11](#ops-plan), the workspace name Home simulator and Account Experience Simulator, and the acceptance checks written from the approved scope.

**Statements superseded by this review** (each corrected where it appears):

- Cameras, Features: “Event-driven pop-ups are a future opt-in, not a launch dependency” → opt-in camera event notifications in v1.0 ([camera events](#camera-events), IDEA-242, Q10).
- [06AW](#d-06aw): “Option C features are not launch requirements” → configurable camera event notifications are part of v1.0 (IDEA-242, Q10).
- [§12.11](#ops-plan) Backups: “a mounted path; cloud targets are proposals” → native backup destinations including S3-compatible storage and SFTP ([backup destinations](#backup-destinations), IDEA-340, Q14).
- [Launch boundaries](#launch-boundaries), Deferred: “car integration (FUT-02)” → Android Auto only; phone drive mode and Launcher Car mode are Required (IDEA-300, IDEA-304, Q01, Q11).
- [Launch boundaries](#launch-boundaries), Required: “all seven Tools” → all eight Tools (IDEA-222, Q09).
- [FUT-02](#fut-car): status, what v1.0 must leave room for, and still to decide, now limited to Android Auto and phone-only trip logging (IDEA-300 to IDEA-305).
- The earlier recommendations in `docs/Ideas.md` to leave IDEA-304 and IDEA-322 for later (Q11, Q12).
- [§11.4](#roadmap-ideas): the print-friendly glovebox sheet, home care extras, Home Assistant and read-aloud rows now record the review (IDEA-206, IDEA-200, IDEA-201, IDEA-360, IDEA-380).
- [§12.11](#ops-plan) Install: “documented for plain Docker and TrueNAS” → maintained Docker Compose and TrueNAS installation paths (IDEA-342).
- Home simulator renamed Home simulator and Account Experience Simulator (IDEA-321).


<a id="after-v1"></a>
## 14. After v1.0

Features the owner wants documented now and built after v1.0. Nothing here is part of v1.0, its release gates or its build slices. Each entry says what it is, how it could work, what v1.0 must leave room for, and what is still to decide. Deciding to build one needs the owner's go-ahead and a new decision; the questions are then added to the [decision queue](#decision-queue).

The owner reviewed the ideas backlog in [`docs/Ideas.md`](Ideas.md) on 13 December 2026. The ideas accepted for after v1.0 are listed first; FUT-01 and FUT-02 follow.

<a id="later-ideas"></a>
### Ideas accepted for after v1.0

Accepted in the owner's ideas review of 13 December 2026 ([§13](#ideas-review)) for a version after v1.0. Accepting keeps the idea; it does not set a release. Building one needs the owner's go-ahead. Split ideas list only their later part here; their v1.0 part is in the linked section. Original wording is in [`docs/Ideas.md`](Ideas.md).

| Idea | Accepted for later | What v1.0 keeps or leaves room for |
|---|---|---|
| IDEA-045 Crash and fall detection | Prioritized after launch: opt-in automatic crash and fall detection favoring validated device capabilities, cancellation and false-alarm handling, hardware testing and clear limitations. | Deliberate SOS, check-ins, timers, delivery confirmation and escalation ([06I](#d-06i)). The app never implies automatic detection is active. |
| IDEA-050 Offline maps | Regional map downloads, map packages, and storage and refresh management, once a permitted offline map source is available. | Permitted caching, offline authorized saved Places, timestamped last-known positions, offline indicators, configurable map providers and room for future downloads ([04D](#d-04d)). No regional download or prefetch from a provider that disallows it. |
| IDEA-051 Weather on the map (later part) | Interactive radar layers, animation and detailed weather overlays, pending suitable sources and permissions. | Place, journey and trip weather summaries and warnings ([06AO](#d-06ao)). |
| IDEA-063 Message translation | On-demand, local-first translation of messages, labelled as machine-generated, with no silent transmission of private conversations to external providers. | Original message text is preserved and the message model leaves room for a translation layer; interface localization is v1.0 scope (IDEA-382, [XC-LANG](#xc-lang)). |
| IDEA-082 Carpool rotation | Rotating carpools with families outside FamLogic. Needs a design for delegated pickup authority, trusted confirmations and changes beyond guest invitations. | Who's driving ([06Q](#d-06q)) and custody schedules ([XC-DAYPROFILES](#xc-dayprofiles)) cover coordination within one server. Guest invitation pages grant no pickup authority. |
| IDEA-126 Shopping list sorted by aisle (later part) | Aisle order learned automatically from the order items are checked. | Manually set aisle or category order per store ([06AD](#d-06ad)). |
| IDEA-162 Family walk tracker | A group walk tracker. Combining participants’ location and health histories needs separate consent before anything is posted to the Feed. | Individual location history ([06G](#d-06g)) and Health activity ([06AS](#d-06as)) stay separate. |
| IDEA-184 Price watch | Grocery price watch from receipts, pending item matching and unit normalization across receipts. | Receipt attachments and manual transactions ([06AU](#d-06au)). |
| IDEA-205 Odometer from the phone's trips | Estimated odometer readings between real readings from the phone's detected trips. | Measured readings stay authoritative ([06AG](#d-06ag)). |
| IDEA-240 Presence-aware display (later part) | Wake a display with a camera-free motion sensor. It never identifies the person approaching. | Wake and page choice by tap or schedule ([06AX](#d-06ax)). |
| IDEA-246 Launcher guest mode | A guest mode for visitors' children, once isolation from other Android apps and family data can be demonstrated. | Managed profiles and conditional access ([06AZ](#d-06az)). |
| IDEA-282 Wear OS companion | A Wear OS companion with check-in, SOS, who's home and nudges. | Deferred until Pebble, FamLogic Face and Index 01 are validated ([06AT](#d-06at)). |
| IDEA-301 Chat in the car | Android Auto chat. | Spoken notifications in Launcher [Car mode](#car-mode). |
| IDEA-302 Family places in the car | Android Auto destination integration. | Navigation shortcuts in Launcher [Car mode](#car-mode). |
| IDEA-303 One-tap family actions in the car | Projected Android Auto actions. | Departure and pickup controls in Launcher [Car mode](#car-mode). |
| IDEA-305 Automatic trip logging (later part) | Logging trips detected by the phone alone. | Confirmed trips from Car mode ([06AI](#d-06ai)). |
| IDEA-342 One-line installers (later part) | One-line installers for Unraid, Proxmox, Synology, Raspberry Pi and others. | Docker Compose and TrueNAS paths ([§12.11](#ops-plan)). |
| IDEA-360 Home Assistant | Presence, chores and alerts as Home Assistant entities, and triggers such as everyone leaving. First in line after launch. | Scoped webhooks, HTTP API and MCP ([06BC](#d-06bc)). |
| IDEA-361 Nextcloud | Nextcloud files and photos as a picture-frame source; calendar and contacts sync. | Authorized network storage sources ([06AR](#d-06ar), [06AY](#d-06ay)). |
| IDEA-363 Grocy | Grocy import and sync for pantry and chores. | Pantry and Chores as they are ([06AD](#d-06ad)). |
| IDEA-364 Mealie or Tandoor | Recipe import from Mealie or Tandoor. | Recipe import from links and files ([06AC](#d-06ac)). |
| IDEA-365 Paperless-ngx | Paperless-ngx as the store for bills, receipts and manuals. | Documents attached to assets ([06AE](#d-06ae)). |
| IDEA-401 Screenshot tests (later part) | Screenshot tests for every screen on every pull request. | Representative key screens across sizes and themes ([§12.8](#ci-release)). |
| IDEA-403 Living docs site | A public documentation site. | Versioned docs in the repository. |
| IDEA-112 Work-day board | A kanban-style board (columns such as To do, Doing and Done) for a family work day or weekend project day. The owner likes the idea and wants it fleshed out further before deciding its scope, so it is saved here, not built for v1.0. | Tasks, checklists and chores as they are ([06U](#d-06u), [06V](#d-06v), [06W](#d-06w)); grab-and-drag movement rules from the interaction defaults. |

<a id="fut-jellyfin"></a>
### FUT-01 · Jellyfin in FamLogic Launcher

**Status:** owner request, 13 December 2026, for a version after v1.0. Not approved for any particular release.

**What it is.** The family's Jellyfin media server inside FamLogic Launcher on TVs and tablets: what to watch next on the home screen, each person and child seeing their own Jellyfin library with its own limits, and FamLogic's own alerts still able to reach the screen during a film.

**How it could work, in stages:**

1. **Tiles that open Jellyfin.** A Server Admin connects a Jellyfin server once. Each person links their own Jellyfin user; a child is linked to a Jellyfin user whose parental ratings and libraries the guardian chose. Tiles show Continue watching, Next up, Latest and Favourites for the person (or, on a shared display, for the display's own Jellyfin user). Choosing an item opens it in the installed Jellyfin app.
2. **A player inside the Launcher.** Playback in FamLogic's own player (Android's Media3), using Jellyfin's streaming API, so FamLogic stays on screen. Then SOS alerts, quiet-time messages, a doorbell snapshot or a "dinner's ready" announcement can show over the film (in-player camera alerts are one of the owner's reasons for this stage: [Q10](#camera-events), 13 December 2026), and Screen Time counts and limits it directly. Watch progress is reported back to Jellyfin, so it continues anywhere.
3. **Voice and remote control.** Steward can say "Play Bluey on the living room TV" or "Pause the TV", within what the asker may do and what the display allows. A family meeting vote can pick movie night.

**What v1.0 must leave room for:**

- Media sources are a pluggable kind in the Picture Frame and Media design ([06AY](#d-06ay)), so a video source can be added without reworking it.
- Launcher tiles can come from an integration, with their own settings and data source ([06AZ](#d-06az), [03K](#d-03k)).
- Display overlays have a priority order (SOS first) that later applies over playback too ([06AX](#d-06ax)).
- Screen Time can count time in FamLogic's own screens as well as other apps ([OPEN-03](#open-03)).
- Credentials for outside services are stored encrypted and per person ([§12.5](#data-design)).

**Rules it will need to follow:**

- A Jellyfin token is `sensitive` and never shown to Steward, agents or other people.
- Jellyfin's own parental ratings and library access are the limit; FamLogic never shows a child more than their Jellyfin user may see, and a shared display shows only what its own Jellyfin user may see.
- Nothing FamLogic does sends viewing history to anyone but the Jellyfin server.
- Overlays over the Jellyfin app itself (rather than over FamLogic's player) stay deferred, as in [06AY](#d-06ay).

**Still to decide when it's picked up:** whether stage 1 alone is worth shipping; whether one Jellyfin user per display or per person on shared screens; how Screen Time treats a film that runs past the limit; whether other media servers (Plex, Emby, Kodi) are wanted.

<a id="fut-car"></a>
### FUT-02 · Android Auto

**Status:** owner idea, 13 December 2026. After the ideas review the same day ([Q01, Q11](#ideas-review)), phone drive mode ([XC-DRIVE](#xc-drive)) and Launcher [Car mode](#car-mode) are part of v1.0. What stays here, for after v1.0, is Android Auto: chat (IDEA-301), destinations (IDEA-302) and projected actions (IDEA-303). Logging trips detected by the phone alone (IDEA-305) is also later. The options are in [`docs/Ideas.md`, In the car](Ideas.md#in-the-car).

**What v1.0 must leave room for:** the drive state the phone reports ([Map](#area-map)) is a signal other features can use (drive mode in v1.0; Android Auto later), and Car mode's destinations, pickup and spoken notifications ([Car mode](#car-mode)) are built so an Android Auto surface could reuse them.

**Still to decide:** whether to try Google's car app categories at all, given that they need Google's approval.

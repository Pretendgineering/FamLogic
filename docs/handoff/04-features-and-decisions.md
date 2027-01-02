# 4. Features and decisions to carry over

> **Names.** "FamLogic" means the original app, this repository (`Pretendgineering/FamLogic`). "FamLogic Rebuild" means the clean rebuild, `Pretendgineering/famlogic-rebuild`, kept as read-only reference. Below, "the prototype" means FamLogic and "the rebuild" means FamLogic Rebuild.

Marks: **[T]** the owner decided (date given where known); **[C]** Claude picked without asking the owner; **[told]/[not told]** whether the owner has been told; **[fact]/[inferred]/[proposal]**.
Prototype status: **there** (module list/wiki/code shows it), **partly**, **missing**, **?** (I could not confirm by grep; check before building).
Reference code means the rebuild repo `Pretendgineering/famlogic-rebuild` (read-only reference, never copy code or data; re-implement in the prototype's style). The best single source for each feature is the master spec `docs/FamLogic-Rebuild.md` section 8.3: every workspace has **"What the prototype does"** and **"What changes"** subsections, plus decision notes in `docs/decisions/` and slice status in `docs/status/S##-*.md`. A copy of the spec is also in the prototype's `docs/`.
Line anchors in the spec (current): Groups 1027, Family/accounts/settings 1125, Home 1373, Map 1625, Safety 1832, Chat 1926, Feed 2082, Board 2192, Calendar 2314, Trips 2486, Tasks 2585, Meals 3241, Profiles 3492, Health 3739, Budget 3851, Maintenance 4065, Cameras 4373, Tools 4471, Family display 5155, Launcher 5385, Steward 5486, API/AI 5737, Wearables 5840, Server admin 5932, Cross-cutting 6058.

## A. The owner's decisions (the ones that matter for the prototype)

### Accounts, roles, privacy
- Roles are preset combinations of settings; everything configurable; check the master doc before asking him [T 21 Dec]. Every account is the same at its core; permissions are role variables that make up presets [T 22 Dec].
- Preset matrix approved (20 Dec); groups can edit their copies. Task presets: adults create/assign/edit shared; teens and grandparents create/edit own; children view/complete; friends none [T]. Only adults post in Feed and Board by default; teens can't [T 22 Dec].
- Teens can hide health data from parents; parents keep access for younger children [T 24 Dec 04:21].
- Chat: parents read younger children's chats by default; older child/teen a setting off by default; child always told [T 30 Dec 22:55]. Older children keep the prototype's wider chore/to-do rights [T 30 Dec]. Add a Friend preset [T 30 Dec].
- Setup protected by a setup password, unset = server starts, setup disabled; recovery-kit passphrase at least 12 characters; TOTP only an optional layer, never required [T] (rebuild-specific; see writeup 5 for what applies to the prototype).
- SOS: always breaks through mute; an SOS says it is one even with previews hidden [T 24 Dec]. SOS inside a private zone shares the last position from outside it, never the hidden place [T 23 Dec]. Time zone defaults to the member's home location [T].
- AI tools: per-module controls, and whatever permissions a user has is the control an AI tool has; key exclusions chosen while building become switches, off by default [T 23 Dec].
- Anything that lets outside services in, sends data out, changes sign-in or changes existing data comes to the owner first [project rule].
- Export My Data = own data plus shared records the person can read now, never others' private records (spec Q13 option C) [T].

### Look, devices and releases
- Style: serif for branding/titles (Liberation Serif Bold), reference the prototype look; app icon = the old tesseract house, prototype shape and purple #6f5aa8 [T 24 Dec]. Phone bottom bar [T 22 Dec]. 12-hour clock standard [T 30 Dec]. Easy Viewing for younger children; Standard view for grandparents [told 30 Dec].
- Launcher: first-time setup chooses device type during sign-in; changing it must be easy to find; no 90-degree rotation bug [T 24 Dec].
- Releases: Docker with a one-line installer, Android through Obtainium, later the server offering the latest app so the app can update itself (asks first; automatic off by default and per person) [T wanted; defaults C]. Every release needs a new explicit yes from the owner. Plan: `docs/handoff/plans/app-updates-from-server.md`. Behind a reverse proxy, see the rebuild's `docs/BehindAProxy.md`.
- Android: http allowed in debug builds on the home network, release requires https [T].
- Kanban board for family work days: tabled until after 1.0 [T].
- Camera alerts from Frigate approved [T 23 Dec].
- Approved 22 Dec [T]: RSVP visibility and 20 guests; up to 5 reminders, up to 5 min late; answering one date of a repeating event; group name shown on invite before sign-in; star/reward permissions, chore trades, fairness view, habits off by default; profile permissions.
- 30 Dec [T 22:25]: guardians named on a child's care card record allowance and deposits and see only those, off until named; shared expenses only between accounts on this server, showing only that expense.
- Yes to web push through Google/Mozilla/Apple, off until each person turns it on [T 24 Dec]. Never suggest public ntfy.sh.
- Defaults he approved when told: bills adults-only by default; "Show how far away I am" when answering an SOS, unticked by default; carers can read/add a child's visit and illness notes, on for a younger child only [told 24 Dec 12:45; reply not recorded as separate yes; treat as told, **[C]** unless confirmed].

## B. Picks made without asking the owner (treat as proposals) [C]
Not told: meal substitutions are a list each group keeps (no starter list), a swap changes one meal and never clears an allergy warning; Health caregivers named by a Group Admin, per-section access, an Older Child chooses and can end it; Quick Add rules ("next Friday" = the week after, events an hour, named people invited as optional); essential routines keep running while away; reminders can follow a kind of day and the packing note; outgoing webhooks only to addresses a server admin lists, ids only, off by default; car-mode defaults (unknown counts as driving, no override on a shared screen, driver chosen by hand, notifications not read aloud); Feed opens from a Home tile; maintenance costs visible to adults only; Android wake-up clock schedule not kept across restarts; **one family parent PIN per group** for a child tablet's settings (5 min unlock, 5 wrong tries lock 5 min); younger children start in Easy Viewing with picture icons; Feed posts pictures only, no video yet; calendar "Show my other groups" read-only switch, off by default; event attendance private to the event's editors; Feed retention off by default; a routine shows on a shared screen only if for everyone and an editor ticks it; star conversion with per-child rate and monthly cap, off until set; three money pots per child, default all spend.
Told, no explicit yes: map and address search defaults, Trips presets, Chat retention and supervision, chores by kind of day, only navigation/calls/music/Safety while driving, Immich defaults.
Still to ask when needed: weather source (sends a rounded location to a third party); nearby places, routing and trip lookups (outside services); whether new Feed posts should notify; Steward and any model-provider features (S31, S34).

## C. Feature inventory

Legend for reference code: `S` = `server/internal/<pkg>`, `W` = `web/src/<dir>`, `A` = `android/feature` + `core`, `D` = `docs/decisions` / `docs/status`.
"Rebuild status" = built in the rebuild as of 30 Dec (server+web, Android where noted); no feature there is proven on a real phone and no QA check is marked passed.

### Platform and accounts
| Feature | Prototype | What the rebuild learned / adds | Reference |
|---|---|---|---|
| Accounts, devices, invites, sessions | there | Argon2id, device list with app version, pairing codes, QR join with approval, revoke | S `identity`, `groups`; W `server`, `people`; D `S03`, `S04b` |
| Presets, overrides, effective-permissions preview | partly (children only) | See writeup 1 | S `policy`; `contracts/capabilities` |
| Groups with membership per group, suspension, leaving, closing | circles only | See writeup 1 | S `groups` |
| Audit log (hash-chained, 365 days) | missing | Grants, elevation, private reads, deletes, exports, parent PIN uses | S `audit` |
| Server Admin elevation, TOTP | missing | Elevate with password; TOTP optional | S `identity` (`elevation.go`, `totp.go`) |
| Encryption at rest, recovery kit | missing | Heavy; see writeup 5, probably later and optional | S `crypto`, `recoverykit` |
| Recycle bin, history/restore, conflicts | ? (chat has deletes; no general bin found) | Soft delete + retention job; field-level merge | S `records`, `retention` |
| Backup/restore, daily backups | there (zip, before-restore copy) | Sealed, tested restore, off-site targets, status page | S `backup`, `backupdest`; D `S35` |
| Modules switchable | there | See writeup 2 | |
| Undo bar | there since 0.109.0 (`server/undo.go`, `UndoBar.kt`, `undoBar` in the console): ticks, changes and removals in chores, to-dos, checklists and the calendar. Not on the Launcher, nor for routine steps (tap again) | Undo toast on task/chore ticks | W `lib/undoBar`; Android missing there too |
| Notifications: modes per group, quiet hours, digest, snooze | partly (instant alerts; Snooze since 0.108.0, `server/snooze.go` and `Snooze.kt`; each person's morning summary since 0.110.0, `server/morning.go`; alerts aren't held back and bundled) | Per-group modes, daily digest built at send time, Snooze | S `notify`, `snooze`, `push`; W `notifications`, `snooze` |
| Web push, closed-app alerts | missing | Plan in `docs/handoff/plans/notifications-closed-apps.md`; vendor push is opt-in per person | S `push` |
| Search everything, Quick Add | partly (Steward/chat search; Quick Add tile found in Android) | Universal search honouring permissions; quick add rules (C) | S `search`, `quickadd` |
| Export My Data | partly (admin backup zip) | Own data + readable shared; password-locked archive | S `export` |
| Typed settings catalog | missing | Scopes server/group/member/device/session | `contracts/settings.yaml` |
| Languages | missing (units/region only) | Several languages not started in rebuild either | spec XC-LANG |

### Home, look and Android shell
| Feature | Prototype | Rebuild | Reference |
|---|---|---|---|
| Tile Home, sizes, arrange by drag, saved layouts | there (tiles, sizes, presets, pages) | One tile catalog with minimum sizes and "essential" content per size; managed Home for children; layout sharing; time-of-day Home; named pages | `contracts/tiles.yaml`; S `homelayout`, `tiles`; W `home`; D `S10-*` |
| Standard / Easy Viewing, themes (12), contrast, dyslexia font, colour-blind palettes | partly (Big/Pictures, themes) | Reading settings, colour-vision palettes, switch access | W `ui`, `styles`; `docs/Style-Guide.md` |
| Phone bottom bar, left rail | partly | the owner approved a phone bottom bar | `docs/Style-Guide.md` |
| Widgets, share target, Quick Settings tile | there (family and quick widgets) | Share sheet, QS tile (done in rebuild Android) | Android launcher module |
| Offline queue and banner | partly | Offline outbox with what still works banner | A `core` |

### Safety, map, chat
| Feature | Prototype | Rebuild | Reference |
|---|---|---|---|
| Map, fences, SOS, check-ins, nudges, trips, trails, battery share | there | Places, privacy zones (hidden places), history export, location history; SOS rules above | S `thereabouts`, `places`, `fences`, `privacyzones`, `safety`, `journeys`; D `S19-*`, `S20` |
| ETA sharing, "I'm leaving now", arrival prediction, battery-aware sharing, privacy check-up | missing/? | Built on web (not Android) | S `journeys`, `thereabouts/power.go`, `privacycheck` |
| Drive mode, car mode | partly (DriveDetector, CarLink) | Car mode A-D defaults [C] | S `launcher/car.go`; D `2026-12-23-S25-car-mode-defaults` |
| Chat: family/group/1:1, photos, voice | there | Edits, deletes, pins, scheduled messages, polls, turn message into task/event, blocking, reports, supervision, retention, history for new members | S `chat`, `polls`; W `chat`; D `S18` |
| Chat moderation (pause/block/delete, group needs parent OK) | there | Supervision as explicit notified grant | S `chat` |
| Pebble watch, Index 01 | there | Not built in rebuild (S34); prototype is the only source | prototype `pebble/` |

### Family content
| Feature | Prototype | Rebuild | Reference |
|---|---|---|---|
| Calendar, repeats, CalDAV, outside calendars | there | Layers, invitations/RSVP with limits, away/school-day/custody Day Profiles, leave-by, drivers, packing, birthdays, polls, guest links | S `calendar`, `caldav`, `dayprofiles`, `polls`, `away`; D `S17-*` |
| Tasks: to-dos, checklists, chores, routines | there (vault Markdown) | Task dependencies (done, 0.111.0: `server/waits.go`; within one list, or between chores), recurring checklist resets (done, 0.112.0: `server/list_resets.go`), chore trades/fairness/difficulty, seasonal chores, habits, star goals, routine timers, picture steps, "done for today" | S `tasks`, `chores`, `routines`, `rewards`, `jobs`; D `S11`, `S13`-`S15` |
| Rewards/stars, habits, barter | there (stars, rewards, habits, barter) | Star ledger, savings goals, conversion [C] | S `rewards`; D `S14` |
| Meals, recipes, pantry, shopping | there | Cooking mode, scaling, dietary tags per person, what can I make, rotation suggestions, cook rotation, dinner poll, guest food notes | S `meals`, `recipes`, `pantry`, `dietary` |
| Feed, Bulletin Board | board there; feed there (family feed) | Controls and follow permissions, polls, comments/reactions, kudos, expiry by event, read receipts | S `feed`, `board`; D `S21-*` |
| Profiles, pets, contacts | there | Size reminders, vaccinations, vet visits, gift ideas (hidden from the person), caregiver page, emergency card | S `profiles`; D `S23-*` |
| Maintenance, vehicles, home care, fuel | there | Warranty reminders, documents, vehicle renewals, glovebox sheet | S `maintenance`, `stores`; D `S27` |
| Meetings, progress tracker, weather alerts | there | Recurring agenda items, rotating chair, streaks, shared goal | S `meetings`, `progress`; D `S26` |
| Budget | partly (bills only; Budget module "not built") | Ledger, budgets, bills and subscriptions, forecast, allowance, pots, shared expenses | S `ledger`, `householdbills`; W `ledger`; D `S28` |
| Health | placeholder only | Measurements, medicines, illness log, caregiver limits; plan: not started in prototype | S `health`; D `S29` |
| Trip planner | missing | Trips, itineraries, links | S `trips`; D `S32` |
| Cameras | missing | On-demand view and Frigate alerts (polls Frigate; never tried against a real one) | S `cameras`; D `S33` |
| Timelines, Wake Up Clock, timers | ? (display quiet time only) | Shared timelines, wake clock with sunrise, timers | S `timelines`, `wakeclock`, `timers` |

### Devices
| Feature | Prototype | Rebuild | Reference |
|---|---|---|---|
| Family display/TV | there | Display profiles, pairing code, picture frame, Immich, announcements, morning board, doorbell pop-up, wake by tap, kids screen | S `displays`; W `displays`; D `S24-*` |
| Launcher with modes, app drawer, screen time, bedtime | there | Rules engine with shared Go/Kotlin test cases, parent PIN, "What does Sam see?", app placement | S `launcher`; `contracts/fixtures/launcher-access.json`; D `S25-*` |
| App updates from the server | missing | Plan `plans/app-updates-from-server.md`; asks first, auto off by default | S `appupdate` |

### AI and API
| Feature | Prototype | Rebuild | Reference |
|---|---|---|---|
| Steward (model of your choice, tools, undo, voice) | there | Not built in rebuild (S31); prototype is the source. The owner first for any model provider | prototype `assistant*.go`, `steward_*.go` |
| API keys, MCP | there | Scoped grants through the same permission function, audit | S `agents`, `mcp`, `webhooks` |

## D. What I'd copy first (highest value for least risk) [proposal]
1. Permission/preset model and tests (writeup 1), module registry (writeup 2), device on-ramp and rotation fixes (writeup 3).
2. Small server-only wins that need no new infrastructure: Snooze, daily digest, undo bar, task dependencies, recurring checklist resets, chore fairness view, away/day profiles, size reminders and vaccinations, chat pins/edits/scheduled/polls.
3. Then Budget and Health (placeholders today), Trip planner, Cameras, closed-app alerts.
4. Leave for later or never: encrypted-at-rest storage and recovery kit (large, changes data format), SQLite migration, command-envelope API.

## E. Where to look when details are needed
- Rebuild: `docs/status/S##-*.md` say exactly what is built and not; `docs/decisions/` has one file per decision with date and who proposed it ("Proposed by Claude" = a pick, not the owner's).
- The owner's own words are summarised above with dates; ask the owner when a decision matters and is not here.
- Prototype: `server/wiki/*.md` (user-facing behaviour), `docs/Testing-checklist.md`.

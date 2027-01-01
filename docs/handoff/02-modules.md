# 2. Modules: a platform with modules plugged in and out

> **Names.** "FamLogic" means the original app, this repository (`Pretendgineering/FamLogic`). "FamLogic Rebuild" means the clean rebuild, `Pretendgineering/famlogic-rebuild`, kept as read-only reference. Below, "the prototype" means FamLogic and "the rebuild" means FamLogic Rebuild.

Marks: **[fact]** read in code/decisions; **[inferred]** my reading; **[proposal]** my suggestion. Read writeup 1 first (areas and presets are the permission side of a module).

## the owner's intent
The base FamLogic is a platform; modules plug in and out. If a family doesn't want a module, nothing else breaks. Everything configurable. "Almost like containerization" was a **comparison only** (the owner, 30 Dec 22:53). Decision: **modules live inside one server with strict boundaries**, not one container each. Nothing in the code points the other way: one Go process, one data file, one in-process event stream. [fact]
The owner also agreed (30 Dec 22:54): turning a module off hides it everywhere but keeps its data, so turning it on again loses nothing; an automatic check that FamLogic works with each module off; accounts and module base first, then modules move over one at a time.

## A. What the prototype has today [fact unless marked]
- A **module list** `allModules` in `server/modules.go`: id (stored, must never change), name, description, `Available` (false = "still being built"), `Default`, `PartOf` (tasks -> todos/chores/routines switch together; "maintenance" areas: garage, homestead; "tools": fuel, progress, meetings, weatheralerts, screentime). Settings = `ModuleSettings{Enabled map, SetupDone}` in the data file; first-run setup shows a chooser; `Settings -> Modules` changes it later (admin only).
- Apps learn what is on from the server's feature list `module:<id>` (and `soon:<id>` for chosen-but-unbuilt ones); Android `Modules.kt` hides the rest; an owner can also hide modules on one phone.
- **Server enforcement is hand-written per handler.** About 30 files call `s.store.Modules().Enabled["x"]` or `moduleOn(...)`; chat, lists, chores, budget, routines, meals, profiles, meetings, progress, maintenance, calendar, caldav, API keys and MCP do. By grep I found **no server gate for `thereabouts` (Map) or `screentime`** and the `outings` module has no code. [inferred from grep; verify]
- **Background work** is a set of `time.NewTicker` goroutines (`backup`, `calendar_feeds`, `chat_burst`, `chore_ends`, `health`, `meals_stock`, `rewards`, `routine_conditions`, `safety`, `vault`, `weather_alerts`). Some check the module switch inside the tick (`chore_ends`, `meals_stock`), most are not tied to one. [inferred]
- **Cross-module links already exist** and mostly check the other side's switch: fences create chores/to-dos (`fence_tasks.go`), meals create chores/calendar/lists (`meals_stock.go`), bills -> chores, routines read calendar layers. These are the places "turn one off" can break another. [fact from grep]
- Other places a module shows up: Home tiles (`homeTiles` list in `kids.go`), per-child levels (`kidModules`), Steward skills and notes (`assistant_*`), MCP/API key scopes, display screens (`display_access.go`), Pebble, Markdown vault folders.
- Honest summary: the on/off switch exists and works for the front door; the **boundary is by convention**, every module is a file in one flat `package main` sharing one `Store`, one mutex and one big `data` struct. [fact]

## B. What the rebuild learned [fact; `docs/FamLogic-Rebuild.md` §3 "First-pass contract for adding a module", §12.2, `contracts/`]
- A module is **one package** (`server/internal/<module>`), its permission area is **one YAML file** (`contracts/capabilities/areas/<id>.yaml`), its tiles are rows in `contracts/tiles.yaml` (with `module:` key, sizes, minimum, what must still show at each size, empty/denied text), its settings in `contracts/settings.yaml`, its API in `contracts/openapi.yaml` and records in `contracts/records/`. "A new module needs nothing else edited" was a stated goal.
- Registration contract (worked proposal in spec §3): stable key, label and legacy aliases; parent or Tools membership; dependencies; clients it supports; actions and prerequisites; scopes (personal/selected/group); setup and reset behaviour; record types; import rules; tiles; Steward and MCP capabilities (including explicit "unsupported"); scheduled work (deduped key); redaction rules; `on_disable` behaviour (example: `stop_future_triggers_keep_definitions`); test ids.
- **Group enablement governs availability, not permission or tile placement.** Turning on a module does not put tiles on anyone's Home or let anyone read everything. **An optional relationship must keep working in reduced form if its destination is disabled.**
- Every notification and job re-checks policy at send time; jobs have a durable table with lease and dedupe keys, so a disabled module's jobs simply stop and its history stays (`server/internal/jobs`).
- Lessons worth stealing: one contract file per module; one decision function for permissions; generated allow/deny matrix tests; a conformance test that calls the API directly as each persona. Lesson to avoid: the rebuild's full contract-first pipeline (OpenAPI codegen, SQLite migrations, encryption envelopes) is far heavier than the prototype needs for this step.

## C. Target design for the prototype [proposal]

### C1. The module manifest (one Go struct, one registry)
```go
type Module struct {
    ID, Name, Description string
    Aliases   []string         // old ids/names kept working
    Parent    string           // "tasks", "maintenance", "tools" or ""
    Requires  []string         // hard dependencies (rare; prefer none)
    Optional  []string         // soft links; module must work without them
    Default   bool; Available bool
    Area      string           // permission area id (writeup 1), usually = ID
    Settings  []SettingDef     // keys, scope, default, who edits
    Data      DataDecl         // what it owns: store section name, vault folders, media dirs
    Routes    func(r Router)   // registers its HTTP routes through the gate
    Tiles     []string         // tile ids it offers
    Notify    []string         // notification categories it can send
    Jobs      []Job            // name, schedule, func; the platform runs them only while on
    Steward   []Skill          // Steward/MCP tools it offers; same permission checks
    Links     map[string]Link  // optional integrations, see C4
    OnDisable string           // what happens to its data, normally "keep"
    Checks    []string         // QA ids
}
```
One file per module (`mod_chores.go` etc.) with an `init()` registering it. `allModules` is replaced by the registry; ids stay as stored.

### C2. What the platform (core) provides and modules may not bypass
- **Gate**: routes are registered only through `Router`, which wraps each handler: module off -> `404 {error:"module off"}` (not 403, no leak that it exists... [proposal]); then `Decide(member, area, action)` from writeup 1. A route registered without a module id fails a test.
- **Jobs**: modules declare jobs; the scheduler skips (and does not queue catch-up for) jobs of off modules. The existing tickers move onto it one by one.
- **Features list, tiles, search, Steward, MCP, display, Pebble, notifications**: all built from the registry filtered by "on, available, and allowed for this person". No more hand-built `module:` lists.
- **Data**: each module gets a named section in the store (`Store.Section("chores")`) instead of reaching into one `data` struct. Disabled = section stays on disk, unread. Vault folders stay.
- **Events**: modules talk through a small in-process bus ("chore.completed", "fence.entered"); a subscriber of an off module is not called. Direct calls to other modules go only through a declared `Link`.

### C3. What turning a module off does
Matches the owner's wording and the rebuild's `keep definitions, stop future triggers`:
1. Routes answer "module off"; tiles disappear from Home and from saved layouts (layouts keep the slot so turning back on restores them) [proposal]; navigation entries, search results, Steward and MCP tools, key scopes and display panels drop it.
2. Its jobs stop; pending reminders/notifications for it are not delivered; nothing is queued for later.
3. Its **data is kept untouched and unreadable**; admin sees "kept, N items" and may later choose "delete this module's data" (separate, confirmed, backed up first).
4. Other modules degrade, never fail: each `Link` has a defined reduced form (see C4).
5. Per-child levels and presets for that area stay stored and apply again when it is back on.
6. Turning on again restores everything; tiles are not auto-added to anyone's Home (rebuild rule), except by the admin's choice.
Parts: Tasks switches To-dos, Chores, Routines together (existing rule, keep); Maintenance is on whenever Home care or Vehicles is.

### C4. Optional links, with what each does when the other side is off [proposal; links found by grep]
| From | To | Reduced form |
|---|---|---|
| Map fences | Chores / To-do | Fence still fires its alert; no task is created |
| Meals | Chores, Calendar, Lists | Plan still works; no cook chore, no calendar entry, shopping list stays inside Meals |
| Bills (Budget) | Chores | Bill reminder stays in Budget only |
| Routines | Calendar layers | Routine still runs; just not drawn on calendar |
| Display | every module | Panel for an off module is not shown |
| Steward/API | every module | Tools for off modules are not offered |
| Chat | Calendar/Tasks (share into chat) | Share button hidden |
Write each as a `Link` with `Available()` and a test.

### C5. Boundaries: "strict" in a flat `package main` [proposal; this is the hard part]
Today nothing stops chores code reading calendar internals. Options, cheapest first:
1. **Convention + tests** (do now): registry, gate, per-module store section, and a test that scans source: only `core` files may call `Modules()`; a module file may reference another module's types only through `Links`. Go's compiler won't enforce it, a test will.
2. **Packages** (do for every NEW module, and move old ones when touched): `server/mod/<id>/` importing only `server/core`. The compiler then enforces the boundary. Needs `core` extracted first (Store, auth, `Member`, policy, bus, router), which is real work: ~300 files in `package main` share unexported helpers.
Recommendation: step 1 immediately, step 2 gradually, starting with the smallest self-contained modules (Meetings, Progress, Fuel) to prove the pattern.

## D. How to test that nothing else breaks [proposal; method follows rebuild's QA style]
1. **Off-matrix test**: for each module M, start a test server with everything on except M, then
   - smoke-run every *other* module's main routes: all still succeed;
   - M's routes answer "module off"; M's tiles/features/Steward tools/MCP scopes are absent;
   - M's jobs don't run (inject a counter);
   - no log of panics/500s.
2. **Alone matrix**: only core + M on; M works (catches hidden dependencies, shows what `Requires` really is).
3. **Round trip**: create data in M, turn off, turn on, data and permissions identical (compare store section hash).
4. **Dependency-graph test**: the declared Links equal the cross-module references found by scan; any undeclared reference fails CI.
5. **Registry lint**: every route, tile, job, notification category and Steward tool belongs to a registered module; every module has an area file and at least one test id.
6. **Client check**: Android and web render with each module absent (Android has screenshot tests; web has component tests) without crashes; unknown `module:` features ignored.
7. Cost note for usage limits: the off-matrix is ~25 short server starts; run it nightly or on module-touching changes, not every push.

## E. Order of work [proposal]
1. Registry + manifest struct; port `allModules` rows into it with no behaviour change; features list built from it.
2. Gate middleware; convert existing hand-written `moduleOn` checks to registered routes, module by module; fix the gaps found (Map, Screen time).
3. Scheduler with module-owned jobs; move the 11 tickers.
4. Store sections; migrate each module's fields out of the one `data` struct (JSON file layout can change; data is light test use, so a plain migration with a backup first is fine, the owner 22:54).
5. Off-matrix + round-trip tests in CI. After this, "modules plug in and out" is real.
6. Then move modules into packages one at a time, smallest first. Each step ships a working version.

## F. Things the owner may not have considered
- A module's **data survives off**, so privacy: kept data of an off module must stay protected and covered by "delete my data"/export.
- Removing a module's permission area vs keeping it: presets must keep the stored values so re-enabling doesn't reset a family's edits.
- **Android must follow**: the app is a client of the registry; new modules need an Android screen or an honest "open on web" fallback.
- Third-party modules are not a goal; keep the manifest internal and don't promise a plugin API.

## G. What step 3 built (31 Dec 2026)
- `server/module_registry.go`: `Module` is `ModuleInfo` plus `Routes`, the path prefixes a module owns. The rest of C1's manifest (jobs, data, tiles, links) is added when the platform first uses it. `coreRoutes` lists what always answers.
- The gate is by path, inside the sign-in checks (`device`, `choreAuth`, `admin`, `phoneAdmin`, `consoleUser`) and `callAs`, so someone not signed in still gets 401. It answers 403 with `reason: "module_off"`, not C2's 404: most modules already answered 403, and the Android app reads some 404s as an old server.
- The older checks inside modules stay for now: they also hold each child's levels, which move to `Decide` in step 5.
- Map and Screen Time are closed. Also closed: the console's chat pages, chat photos, and saving which calendars are shown.
- Not gated: `/api/display` and `/api/launcher`. A paired TV or tablet works today whether or not Family Display is on; changing that is the owner's decision.
- Section D's points 1 (that a module's own routes refuse) and 5 (routes) are tested. The rest came with step 4.

## H. What step 4 built (31 Dec 2026)
- `module_matrix_test.go` uses every module as a parent would: with each module off, with each module on alone, and off and on again. Home care, Vehicles and Maintenance go off together because each switches Maintenance on.
- The main routes already held up. What failed was what an off module left behind, now fixed and tested in `module_leftovers_test.go`:
  - `Module` also lists its `Events` and `Tools`. An off module's alerts and timeline items aren't delivered or shown, and Steward and outside agents aren't offered its actions. An event or action with no owner fails a test.
  - Upkeep saved while Tasks or Calendar is off waits (`module_waiting.go`) and is made when that module is on again. This is the family's own data, so it's kept; alerts are never saved up.
  - Meeting jobs and points wait on the slides while Tasks is off. Adding a recipe to Shopping is refused.
  - Outside calendars aren't fetched while Calendar is off, and chat summaries aren't sent while Chat is off.
  - Chores and routines aren't marked missed or ended for the time they were off.
- Left as it was: Steward can still read and write notes in an off module's folder, because notes are the family's own files (existing tests say so). Marking an upkeep chore done still logs the service while Vehicles or Maintenance is off.
- Not built from section D: the dependency scan (point 4) and the check of the apps against the registry (point 6).

## I. What step 8 built (1 Jan 2027)
- **Jobs** (`server/jobs.go`): everything the server does by itself is a `Job` in one list: its name, the module it belongs to (none for the daily backup, the vault's notes and the day's wrap-up), how often, and what it does. The scheduler runs a job only while its module is on and never catches up afterwards, so the jobs' own code no longer checks. Each job is made beside the code it runs.
- **Off**: a job can say what to do instead while its module is off. Three need it: chat summaries let go of held messages, routines' ends forget what was on, and Map still deletes old trail points when their time is up.
- The to-dos' end times were part of the chores' timer and are now a job of their own.
- Tests: every job has an owner; nothing else in the server keeps a timer; each job follows its module's switch.
- **Sections** (`data` in `server/store.go`): what each module keeps in the data file is a struct of its own, declared beside its code, named in its registry entry (`Module.Data`), and used only by its own files. They're embedded in `data`, so the JSON file is the same flat list of names as before: nothing to convert, and an older server still reads it. This replaces E4's idea of changing the file's layout.
- Still shared: each person's own settings for a module (weather alerts, a display's apps, where they are) are on `Member`. Most modules keep their things in the vault, not here.
- Tests: a made-up file with every field comes back the same; every section has one owner; no file reaches into another module's section.

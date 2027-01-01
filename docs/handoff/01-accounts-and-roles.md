# 1. Accounts and roles: one account type, roles as preset bundles

> **Names.** "FamLogic" means the original app, this repository (`Pretendgineering/FamLogic`). "FamLogic Rebuild" means the clean rebuild, `Pretendgineering/famlogic-rebuild`, kept as read-only reference. Below, "the prototype" means FamLogic and "the rebuild" means FamLogic Rebuild.

Written 30 December 2026 for a session that has never seen this project. Marks: **[fact]** read in code or a decision record; **[inferred]** my reading, check it; **[proposal]** my suggestion, not decided.

Repos: the prototype is `Pretendgineering/FamLogic` (Go server in `server/`, Android in `android/`, becomes the main FamLogic). The rebuild is `Pretendgineering/famlogic-rebuild` (reference only; never copy code, read it to learn what was decided). Rebuild spec §4–§6 and §12.4 in `docs/FamLogic-Rebuild.md` (a copy also sits in the prototype's `docs/`).

## What the owner asked for (30 Dec 2026, 22:52)
"The same account system, where an account is just an account, and roles are basically preset combinations of settings." Earlier, same idea: 21 Dec ("roles are just preset combinations of settings, everything is highly configurable") and 22 Dec ("permissions like that are almost always just user role variables that make up our role presets. Every account is the same at its core").

## A. What the prototype does today [fact, from `server/roles.go`, `kids.go`, `accounts.go`, `store.go`, `modules.go`]

- **Data**: everything is one Go struct `data` saved as `famlogic.json` (atomic write, whole file under one mutex) plus a Markdown vault. `Member` has: `Role` (parent | child | dependent | grandparent), `Admin` bool, `PasswordAllowed` bool, `Display` bool, `Kid *KidSettings`, `Circles`, `Devices[]`, `Username`, `PasswordHash`, `Big`, `Pictures`, and many feature fields.
- **Roles are hard-coded types**. The console shows one choice per person (`access()`): Admin, Parent, Older child, Younger child, Grandparent, Doesn't use the app (dependent, a person with no login, e.g. a baby), Display (a TV or wall tablet, stored as a Member with `Display=true`).
  - Code checks `m.role() == RoleChild`, `m.Admin`, `m.Display` directly all over the server (`grep "role()"`), so the role name IS the permission. Adults get `LevelFull` for everything (`level()` returns full for non-children).
- **Per-child switches exist already** (`kids.go`): `KidSettings{Preset: younger|older|teen, Modules map[module]level, Features map[feature]bool}`. Levels: `off < view < add < full`. Presets fill defaults (`kidModules` table, `kidFeatures` table), parents then fine-tune. Missing key = follow preset. This is the nearest thing to the rebuild's presets and overrides, but only for children.
- **Admin**: `Admin` flag on a parent; only the main admin (logged in with `ADMIN_PASSWORD`, `owner.go`) can grant or remove it (`ErrNeedsOwner`). Admin opens the console's admin pages (modules, devices, invites, server).
- **Sign in**: username and password (Argon2-ish hashing in `password.go`) for parents, grandparents and older children; younger children and displays use a one-time code (`RedeemDeviceCode`). Up to 6 devices per person (`maxDevices`), tokens stored hashed, oldest device dropped, reset link signs out all. Console uses a signed session cookie; `device()` accepts either a Bearer device token, an agent API key, or a console session.
- **Groups**: called **circles** (`circles.go`). A person can be in several; you see someone only if you share a circle. Invites carry a circle and an access level. Permissions are NOT per circle: one role per person for the whole server. [fact]
- **Modules and permissions** are separate: family-wide module switches (`modules.go`), per-child module level. No per-adult permissions at all except Admin. Grandparent role = "whole app for themselves, no admin pages, no view of children's chats".
- Only parts of the server check the module switch (grep shows many handlers do, e.g. chat_http, lists, chores, budget; none found for `thereabouts` (Map) or `screentime`) [inferred from grep; worth a proper audit].

## B. What the rebuild decided [fact, spec §4, §12.4, `contracts/capabilities/`, `server/internal/policy/`]

1. **One account type.** A role is a named preset, not a category. "Adult", "Teenager", "Older Child", "Younger Child", "Grandparent", "Friend". Presets are editable per group; groups can create, name and copy custom presets.
2. **A grant = area × action.** Areas are modules (tasks, calendar, chat, map, budget...). Each area is one YAML file (`contracts/capabilities/areas/<area>.yaml`) listing its legal actions and what each preset gets, e.g. tasks: adult gets view, complete, create_personal, create_shared, edit_own, edit_shared, assign, delete_own, restore; teenager: view, complete, create_personal, edit_own, delete_own, restore; older/younger child: view, complete; grandparent like teenager minus nothing important. Actions (`actions.yaml`): view, interact, complete, create_personal, create_shared, edit_own, edit_shared, assign, share, delete_own, delete_shared, restore, export, manage_area, operate_device (some modules add their own, e.g. rewards).
3. **Linked presets with three states per permission (03H)**: *Inherit* (follow the preset), *Allow*, *Deny*. Changing a preset changes only inherited values; explicit overrides are kept, even when equal to the new preset value. Admin sees a preview of who is affected, can reset single overrides to Inherit, reset a person fully, or save edits as a new custom preset.
4. **One decision function** (`policy.Decide`): (1) not in catalog -> deny; (2) suspended -> deny; (3) Group Admin -> allow in their own group; (4) explicit override wins; (5) otherwise preset (the group's edited copy if any). Returns the decision AND the source ("group_admin", "override", "preset", "not_granted", "suspended") for an "effective permissions" preview. It is called in every handler, every background job (before acting and before delivery), search, previews and exports. API tests per action as each persona assert allow/deny; "a hidden button is not authorization".
5. **Admin authority is separate from presets (03I, 02A)**: a preset or override can never confer admin, bypass privacy or exceed the configuring admin's own authority. Three modes: Standard (everyday, even for admins), Group Admin Mode (manage members, settings, shared content in that group; no reading others' private records), Server Admin Mode (rare, re-enter password to elevate, expires after idle (15 min proposed), every private read audited and disclosed to the person). Floors: always at least one Server Admin and one Group Admin per group (AUTH-01). First-run creates the first server admin, first group and membership in one transaction.
6. **Groups and memberships**: one account, many groups; each membership has its own preset, overrides, settings, notification mode, Home layout. Switching group retargets nothing pending. Departure archives the person's private records; suspension (GRP-02) is its own state that pauses access.
7. **Approved defaults table (preset -> may create groups, may delete own account, chat supervision)**: Adult yes/yes/off; Teenager yes/no/off; Older Child no/no/configurable; Younger Child no/no/on; Grandparent yes/yes/off; Friend no/yes/off. Preset matrix per area approved by the owner 20 Dec 2026 ("approved as they stand; groups can edit their copies"). New areas need their preset values approved the same way.
8. **Sharing model** (03C–03G): audience `private | everyone | selected | select_all`; Everyone = dynamic, Select all = fixed list; Tag (reference only) vs Share (4 tiers: View, Contribute, Edit, Manage, plus custom) vs Assign (responsibility, grants View + Complete). Most specific rule wins; admin restrictions beat sharing. Shared/private/sensitive classes decide storage encryption.
9. **Other account rules the owner approved**: setup protected by `FAMLOGIC_SETUP_PASSWORD`; recovery kit passphrase min 12 chars; TOTP is an optional extra, never required; devices list with sign-out; younger children join with codes not passwords; display = a device, not a person; teen can hide health data from parents, parents keep it for younger children; only adults post in Feed and Board by default (a role variable).

## C. What to build in the prototype

Goal: keep every existing person, device and setting working; replace "role name = permission" with "preset + overrides + Decide()".

### C1. The target model (prototype-sized) [proposal]
- `Member` keeps its fields. Add `Preset string` (adult, teenager, older_child, younger_child, grandparent, friend, or a custom preset id), `Overrides map[string]string` ("area/action" -> "allow"|"deny"), `GroupAdmin` stays as the existing `Admin`, plus `ServerAdmin` (see C4). Keep `Role`/`access()` as a derived label for old apps for a while (they send and read `access`).
- New file `server/policy.go` (flat `package main` like the rest): a catalog (Go table or embedded YAML) of area × action, preset grants, `Decide(m *Member, area, action) Decision{Allowed, Source}`, and `Effective(m)` for the preview. Copy the *semantics* above, not the rebuild's code.
- Areas = the prototype's module ids (`allModules` in `modules.go`; ids are stored and must stay). Action vocabulary starts small (view, create, edit_own, edit_shared, complete, assign, delete, manage) and widens as modules need.

### C2. Mapping existing data (no loss) [proposal, mapping inferred from `roles.go`]
| Today | Becomes |
|---|---|
| Parent | Adult |
| Parent + Admin | Adult + Admin (Group Admin) |
| Grandparent | Grandparent |
| Child, `PasswordAllowed`, Kid.Preset "teen" | Teenager |
| Child, `PasswordAllowed`, other | Older Child |
| Child, no password | Younger Child |
| Dependent | A profile with no login (keep as is; cannot receive a grant) |
| Display | Stays a device-like member; gets no personal preset, uses display policy (see writeup 3) |
| `Kid.Modules[m]` level off/view/add/full | per-area overrides: off = deny view; view = allow view only; add = create_personal/own edit; full = all that area's actions. Only write an override where the child's value differs from the new preset's default, so later preset edits still flow through. |
| `Kid.Features[f]` | overrides on the matching area action (e.g. `chat_photos` -> chat/send_photo) |
Run the mapping once in a store migration (the prototype's `data` has no schema version; add `PolicyVersion int` and migrate when 0). (Simplified by the owner's 22:54 decision: back up the file first, migrate once; keeping old `Kid` data for downgrade is optional.) Write a test with a fixture of today's `famlogic.json` shapes (made-up family only).

### C3. Preset matrix [fact + proposal]
Start from the rebuild's approved matrix (`contracts/capabilities/areas/*.yaml`, 39 area files) but check it against the prototype's `kidModules` defaults first: they differ in places (the prototype lets older children edit Chores/To-dos fully; the rebuild gives older children view + complete). The owner approved the rebuild matrix on 20 Dec, but on 30 Dec decided older children keep the prototype's wider chore and to-do rights (section F). For any other difference, keep the prototype behaviour and list it for the owner rather than silently tightening. [inferred]

### C4. Admin modes [proposal, from decisions 02A, AUTH-02]
- Today the owner (`ADMIN_PASSWORD`) is the only super user. Map it to Server Admin. Make a real Server Admin a member flag so recovery doesn't depend on one shared password.
- Admin stays one tap away but is a *mode*: re-enter password to enter, expires, banner shown. Do this after C1–C2; it is not needed to deliver presets.
- Admins read children's chats today (roadmap principle 6). **DECIDED (the owner, 30 Dec 22:55):** parents can read chats by default for a Younger Child; for Older Child and Teenager it is a per-child setting, off by default; the child is always told when it is on. Model it as a supervision grant (an override on chat/supervise), not as the role name.

### C5. Groups [proposal]
The prototype's circles are visibility groups on one server with one role per person. The rebuild's groups carry a membership per group. Step one is only to keep circles but allow `Preset`/`Overrides` per (member, circle), defaulting to the member-level value. Don't do multi-group permission scoping until the single-group presets work. The owner already answered that "Show my other groups" in the calendar is a read-only switch, off by default.

### C6. Settings that follow the same pattern
Easy Viewing (`Big`, `Pictures` already per member, nil = role default), Home locks, notification modes per group, Start from presets: each setting = preset default, member override, admin lock. The rebuild's typed settings catalog is in `contracts/settings.yaml` and spec §6. Take its scopes (server, group, membership, device, session) and precedence; implement only what a module needs.

## D. How to test it [fact on method, proposal on size]
1. **Permission matrix test, generated**: for every area × action × preset, call the real HTTP handler as a fixture person (Cedar and Lake test families, made-up) and assert allow/deny against an expected table written separately from the policy code (rebuild: `server/cmd/famlogic/permissions_test.go`, `permissions_writes_test.go`; idea IDEA-402).
2. **Override tests**: Inherit/Allow/Deny, preset edit keeps overrides, reset one area leaves others, preview lists affected people.
3. **Migration test**: old `famlogic.json` fixtures -> same effective access for every person before and after (compute `effective(old)` with the old code path and `effective(new)`; they must match, or the diff must be on an explicit list the owner approves).
4. **Indirect leaks**: counts, search, exports, Steward, MCP keys and agent keys act with the same `Decide` (the owner 23 Dec: "whatever permissions a given user has, that's the control an AI tool has").
5. **No escalation**: preset/override can't grant admin; last admin can't be removed or deleted.

## E. Order inside this piece (each step ships and leaves the prototype working)
1. Add `policy.go` + catalog + `Decide`, with tests, used by nothing yet.
2. Add `Preset`/`Overrides` fields; migrate; keep reading old fields; compute effective rights both ways and assert equal in tests.
3. Route one module through `Decide` (suggest Chores, it has kid levels and stars). Then the rest, module by module, deleting `role() ==` checks as each goes.
4. Admin console: preset picker per person, "What can Sam do?" preview, override editor, custom presets.
5. Admin modes and server-admin member flag.
6. Per-group memberships.

## F. Choices (all decided by the owner, 30 Dec 2026 22:55: "Yes your 3 suggestions there are good")
1. Chat reading by parents: on by default for Younger Child; a setting, off by default, for Older Child and Teenager; the child is always told when it is on.
2. Older children **keep the prototype's wider chore and to-do rights** (they can edit, not only view and complete). So C3's migration default is the prototype's behaviour, and the rebuild matrix is NOT applied where it is tighter for older children.
3. **Add a Friend preset**: sees little, changes almost nothing by default (rebuild matrix has it; narrow, mostly read-only, e.g. permitted location sharing and selected chats).
Decided 31 Dec 2026:
4. **What a Friend can do:** see the map, the chats they're in and the calendar, nothing else. They can't send chat messages, check in or send an SOS. (As built in `server/policy.go`.)
5. Older children **keep control of rewards and chore points**, as part of choice 2.
6. **A child's SOS always gets through.** A child's SOS switch only hides the button; the server never refuses a child's SOS because of it. The policy core must follow this before anything calls it: an override can't deny a child `thereabouts/sos`.
Also decided 30 Dec 22:54: the family's prototype data is light test use, so migration = backup first, then a plain one-time migration; if keeping old data would complicate the design, choose the cleaner design and say what is lost. This simplifies C2: the table is still the intended mapping, but no downgrade copy of `Kid` data or long compatibility period is required.

## G. Built: step 2 (31 Dec 2026)
- `Member.Preset`, `Member.Overrides` and `data.PolicyVersion`. Everything about them is in `server/policy_people.go`: the mapping from C2, the one-time conversion after a backup, and `syncPolicyLocked`, which brings them up to date on every save.
- **One direction only, for now.** Role and `Kid` say what someone can do; preset and overrides are worked out from them. When step 5 moves a module to `Decide`, its checks change and nothing else has to. When step 6 lets people edit presets, that direction turns round and `Kid` goes. Overrides no switch covers (such as `chat/supervised`) are already left alone.
- **Same access, proven:** `TestConversionKeepsAccess` compares every permission with today's checks, for each child preset with every module at every level and every switch both ways. Two differences are intended: a child's SOS can't be denied (F6), and a module that's off for a child is all off (today adding a fence with Map off, and removing their own tracker with Progress Tracker off, still work).
- **When Chat moves over:** parents read every child's chats today. `chat/supervised` follows F1, so older children's and teenagers' chats stop being readable by default then, unless it's switched on for that child. Tell the owner before that ships.
- The console's access summary (Family, then a person) says their preset and what's added to it or taken from it. Read-only.

## H. Step 5: modules that ask `Decide`
How a module moves:
1. Write its routes into `access_matrix_test.go` and record the table in `testdata/access/<module>.txt` with `RECORD_ACCESS=1`, **before changing anything**. It asks the real routes as a parent, grandparent, admin, the console, an agent's key, a display, and each kind of child at every level.
2. Replace its checks with `me.may("area/action")` and delete the old ones. In `policy_test.go`, write the old rule out where it used a deleted function.
3. Add what a family display may do there to `screenPermissions`, and the module to `movedAreas` in `policy_people_test.go`.
4. The table must be unchanged, apart from differences the owner has agreed to.

- **Chores** (1 Jan 2027): moved, table unchanged. Parents are still found by role for who *hears* that a chore is done or a reward asked for: that's who is told, not who may do something.
- **Routines** (1 Jan 2027): moved, table unchanged. Recording it found a gap in the catalog: a child with Routines in full makes and changes them but doesn't remove them, so removing is its own permission, `routines/remove`.
- **New permissions** may be added as a module moves: overrides are worked out again when the server opens its data, so a child's switches apply to one from the first start.
- **To-dos** (1 Jan 2027): moved, table unchanged, and with it all of Tasks. Two permissions were missing from the catalog: `todos/complete_others`, and `todos/edit_given` (a younger child given a list to change may only look at it). Whose own list is whose, sharing and Admin Mode's reach stay as they were: they're about the list, not the person's preset.
- **Calendar** (1 Jan 2027): moved, table unchanged, phone calendar apps (CalDAV) included. `calendar/manage` is new: which day the week starts on. Who sees an event is about the event (calendar_personal.go) and stays. The 3 day and month views are only hidden by the app, as before.
- **Meals** (1 Jan 2027): moved, table unchanged. `meals/shop` is new: anyone who sees a recipe, a display too, may put its ingredients on Shopping.
- **Displays at each level** are in every table: the server keeps a display as a kind of child, so it can be given levels. What it must not get at any of them is in `neverOnAScreen` (policy_people.go). When writing a module's old rules out in `policy_test.go`, keep their `me.Display`.
- **Profiles** (1 Jan 2027): moved, table unchanged. The main admin's console still changes anyone's profile, a grown-up's too, for recovery; Admin Mode doesn't.
- **Home Care, Maintenance, Vehicles and Fuel** (1 Jan 2027): moved together, as they share their checks; tables unchanged. Fill-ups ask `fuel/…`, the rest of a vehicle `garage/…`.
- **Meetings, Progress Tracker, Budget and Weather Alerts** (1 Jan 2027): moved, tables unchanged. `meetings/run` is new: a family display runs a meeting but doesn't write one.
- **Family Display, Screen Time, Steward, AI & API keys, the board and the feed** (1 Jan 2027): moved. One difference in the tables, as planned: a child whose Feed switch is off is now refused the feed by the server (before, the switch only hid it). `display/use` is new: what a screen may do about itself. A screen has no switches of a child's.
- **Map** (1 Jan 2027): moved. The differences in the table are its switches, which only hid things in the app before: with Map off for a child the server tells them nobody's whereabouts (no locations, trails, trips, arrival alerts or weather where someone is) and takes no fences from them; the trips and check-in switches are enforced. The family still sees that child's location. An SOS is unchanged for everyone, whatever is switched off (`TestMapOffForAChild`).
- **Chat** (1 Jan 2027, app 0.103.0): moved. The one difference in the table is the decision in F1: parents read a chat only when a child in it has `chat/supervised`, which is the new switch "Parents can read their chats" (on for a younger child, off for older children and teenagers). They still see that the chat is there, to moderate it. The main admin's login follows the same rule for chats with a child in them, or the child would be told wrong. Anyone in a supervised child's chat is told, not only that child (`TestChatSupervised`).

## I. Step 6: presets and exceptions in the console
- **Decided by the owner (1 Jan 2027):** switching on "Parents can read their chats" shows earlier messages too, not only new ones.
- **Exceptions** (1 Jan 2027, 0.104.0): `Member.Exceptions`, in `server/exceptions.go`. Roles and a child's switches stay as they were; `Overrides` is worked out from them with the exceptions on top. Setting a permission that a child has a switch for moves the switch. Choosing a module's level drops the exceptions that level covers; starting again from the defaults, or changing someone's role so their preset changes, drops them all.
- **Who sets them:** a parent for a child, an admin for anyone.
- **What an exception can't do** (`policyAction.Only`, `AdminOnly`, `Always`): give what only an admin may do, take a child's SOS, make a grown-up's chats readable, or let anyone but a parent read children's chats.
- **Friend** (1 Jan 2027, 0.105.0): role `friend`, preset `friend`. Chosen while building, and the owner can change each: a friend isn't in the family chat; "everyone" doesn't include them; they see where people are but not where they've been; they can pause their own sharing (it's the app's "Share my location" switch).
- **Custom presets** (1 Jan 2027, `server/presets.go`): `data.Presets`, each a built-in preset (`Base`) plus `Changes`. Order for a person: base, the preset's changes, a child's switches where a parent has chosen them, then their exceptions. Giving someone a preset clears what was set for them alone (the console asks first). The built-in presets themselves can't be edited; copy one instead.
- **Admin Mode** (1 Jan 2027, `server/admin_mode.go`): entered with the admin's own password, for one sign-in (a phone, a browser), for 30 minutes from the password, not stretched by use (the apps refresh by themselves). Kept in memory. The console's admin pages still open with the console login alone, as before.
- **Server-admin flag** (1 Jan 2027, `server/main_admin.go`): `Member.MainAdmin`, next to `data.OwnerMember` (who `ADMIN_PASSWORD` signs in as, always a main admin). Found and closed while building: an ordinary admin could make a sign-in link for the main admin, and could read other grown-ups' chats through `/api/admin/chat`, which the console never showed them.

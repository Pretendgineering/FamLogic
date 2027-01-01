# FamLogic vault: formatting guide for people and AI agents

This folder is a family's **FamLogic vault**: plain Markdown files, one note per thing
(a person, a list, a chore, an event, a week of meals, a routine). FamLogic, the family's
self-hosted hub, reads and writes it. So can Obsidian, a text editor, Syncthing, scripts
and AI agents. Follow this guide and everything you write shows up correctly in the
FamLogic apps, and nothing you write breaks what someone else wrote.

FamLogic writes this file (`AGENTS.md`) and replaces it when it updates, so don't put
your own notes in it. The same guide is in the FamLogic repository
(`server/wiki/Vault-Guide.md`), in the vault's `_FamLogic` wiki, and on every FamLogic server at
`/api/v1/vault/guide`.

## The rules that matter most

1. **Never delete a note or a line you didn't create, unless someone asked you to.**
   To finish a task, tick it (`- [x]`); to retire a note, add `archived: true` to its
   front matter.
2. **Keep what you don't understand.** Leave unknown front-matter fields, comments,
   headings and text exactly as they are. People and other tools add their own.
3. **Don't edit the fields FamLogic owns** (listed under *People* below, and any field
   whose name starts with `famlogic_`). FamLogic overwrites them.
4. **Write the whole file at once.** Write to a temporary file in the same folder, then
   rename it over the old one, so nobody reads a half-written note. Re-read a note just
   before changing it; someone may have changed it since you last looked.
5. **Use the formats below exactly:** dates `YYYY-MM-DD`, times `HH:MM` (24-hour, the
   family's local time), people as `[[Name]]` links, one task per line.
6. **Ask before doing something big:** deleting, renaming people, rewriting a whole
   note, or anything a child would find surprising.

## Folders

```
FamLogic.md            the home note: links to everything (you may edit it)
AGENTS.md              this guide (FamLogic replaces it; don't edit)
_FamLogic/             the FamLogic wiki: how FamLogic works (FamLogic replaces it; don't edit)
People/                one note per family member (FamLogic keeps these up to date)
Lists/                 shared lists: Shopping.md, Packing - Beach trip.md
To-dos/                to-dos: one note per person (Sam.md) or shared (Family.md)
Chores/                one note per chore: Bins out.md
Calendar/              one note per event: 2026-12-05 Dentist (Sam).md
Meals/                 one note per week: 2026-W49.md
Meals/Recipes/         one note per recipe: Lasagne.md
Routines/              recurring checklists: Bedtime.md
Meetings/              family meetings (Meetings): 2026-11-29 Sunday family meeting.md
Schedules/               which routine is current when: School days.md
```

- File names are the note's title, plus `.md`. Avoid `/ \ : * ? " < > |` in titles
  (use ` - ` instead of a colon).
- A note's kind comes from its `type` field, not its folder, but please use the folders
  above so people can find things.
- Make a missing folder if you need it. Other folders and files are fine too; FamLogic
  ignores what it doesn't recognize.

## Every note: front matter, then the body

Every FamLogic note starts with YAML front matter between `---` lines, then a
`# Title` heading, then the body in plain Markdown:

```markdown
---
type: list
who: ["[[Sam]]"]
tags: [school]
---
# Packing - School trip

- [ ] Waterproof coat
- [ ] Packed lunch @Sam
- [x] Permission slip
```

Common fields (all optional except `type`):

| Field | Meaning | Example |
|---|---|---|
| `type` | What the note is (see below). Required. | `chore` |
| `who` | People it's for or about, as links. | `["[[Sam]]", "[[Mia]]"]` |
| `tags` | Groups and free-form tags, no `#`. | `[kids, school]` |
| `when` | Time of day it matters. | `morning`, `evening`, `16:00-18:00` |
| `due` | The date it's due. | `2026-12-02` |
| `archived` | Retired: kept, but hidden in the apps. | `true` |

- Quote links in front matter (`"[[Sam]]"`), since `[` starts a YAML list.
- Lists of values use YAML's `[a, b]` form.

## Task lines

Task lines are standard Markdown checkboxes (the same as Obsidian Tasks):

```markdown
- [ ] Milk
- [ ] Pack PE kit @Sam #school 📅 2026-12-03
- [x] Eggs ✅ 2026-11-24
```

- `- [ ]` is open, `- [x]` is done. To finish a task, change `[ ]` to `[x]`; you may add
  `✅ YYYY-MM-DD` with the date it was done.
- `@Name` assigns a task to a person. `#tag` tags it. `📅 YYYY-MM-DD` gives it a due date.
- `📍 Fence_Name` reminds on arriving at a fence, `🚪 Fence_Name` on leaving it (spaces in the
  name as `_`), each visit until the task is done.
- Add new tasks at the end of their list (or the end of the right heading's section).
- Keep one task per line. Sub-tasks are indented two spaces under their task.
- `%%by:<id>%%` at the end of a line (an Obsidian comment, hidden when reading) says who added
  it, and `added_by: <id>` in front matter who made a list or event. FamLogic writes them;
  keep them as they are. Only that person or an admin can delete it, and things without
  one (added before 0.79, or by hand) only an admin. See [Who can delete](#who-can-delete).

## Who can delete

Calendar events, lists and to-dos, their items, fence reminders and bills can be deleted by the
person who added them, and by an admin in [Admin Mode](#admin-mode) (not another grown-up's own
things, such as their own reminders). Having an item assigned to
you, being in an event, or being able to see or tick something isn't enough. Ticking things off
and changing them work as before. This holds everywhere: the app, the console, the TV, calendar
apps (CalDAV), the API, AI agents with a key (an agent may delete what it added) and Steward.
"Clear ticked" takes away only the ticked items you may delete. Things with no creator recorded
are never guessed at: only an admin in Admin Mode can delete them. A calendar app can't be in
Admin Mode, so there an admin deletes only what they added. Steward's Undo still takes back what
it just did for you.

Other modules keep their own rules for now (chores, routines, rewards, habits, recipes, the
pantry, vehicles, profile cards, meetings, display photos: parents or those with `full`;
chat messages: your own, or parents in a chat with a child).

## Admin Mode

An admin uses their admin authority only in **Admin Mode**; with it off they're like any
grown-up. Turn it on in the app (Settings → You, or the To-Do page) or the console (Home, next
to "Logged in as", or the To-Do page). It asks for your password, counts for that phone or browser
only, and ends by itself after half an hour. While it's on, a banner says so on every screen, with a
button to turn it off; it also ends when the app or browser tab is closed. In Admin Mode an admin
also sees and manages children's own To-Do lists (older children and teens too), each labelled
with whose it is, and can delete what others added to the family's and children's things (see
[Who can delete](#who-can-delete)). **Another grown-up's own things stay theirs**: their own
To-Do list and their own place reminders aren't shown, changed or deleted by an admin, in Admin
Mode or not. Being an admin isn't a key to other grown-ups' private things.

The server checks it on every request: clients send the `X-Admin-Mode: 1` header (or
`?adminMode=1`) after `POST /api/me/admin-mode {password}` from the same sign-in, and a reply
carries `X-Admin-Mode: ended` once that has run out. To-Do refuses it (403) from anyone who isn't an admin; elsewhere it simply gives
them nothing more. Steward goes by it too: it acts in Admin Mode only when the person asking is
in it (for example, to set a reminder for a child or for everyone), and its note tools open only
the notes the person could see in the app (not someone else's own list, and not the budget for
children). The main admin's console login isn't a family member and always acts as admin, within
the same limits; so do AI agents' keys.

**Someone's own To-Do list** (a child's, a partner's) is theirs: other grown-ups don't see or
change it; an admin in Admin Mode does for a child's, never for a grown-up's. Whoever made a list
for one person (before 0.79, a parent could) keeps it. Lists shared with several people, or with
nobody named, are unchanged.

**Sharing your own list.** Its owner can share it with particular people (app: the list's ⋮ menu,
Share this list; console: open the list, Share this list): **Look**, or **Look and change**
(tick, add and change items; not give items to someone else, delete the owner's items or the
list, or share it on). Looking alone doesn't let anyone tick things off. It's the same for an
admin as for anyone: they get exactly what was shared, with Admin Mode on or off, and Admin Mode
never adds to it. A role still limits a share (a younger child, or someone whose To-Do access is
"view", can only look, and the owner is told). Taking someone off works at once. The note keeps
the share by member id, in `share_view: [...]` and `share_edit: [...]`.

## Types

### `person`: People/<Name>.md (FamLogic keeps these)

```markdown
---
type: person
famlogic_id: 3f9a1c2b7d
role: younger_child
color: "#E0A030"
emoji: "🦊"
---
# Sam

Allergic to peanuts. Football on Tuesdays.
```

- FamLogic creates a note for each family member and updates its **`type`,
  `famlogic_id`, `role`, `color`, `emoji` and `stars`** fields; don't change those. When someone
  is renamed, FamLogic renames their note too.
- `role` is one of `parent`, `grandparent`, `friend`, `older_child`, `younger_child`, `dependent`
  (a baby or anyone without the app).
- Everything else is yours: add fields (`birthday: 2018-04-09`) and write in the body.
- Link to people as `[[Sam]]` anywhere: that's how chores, events and lists say who
  they're for.

### `list`: Lists/<Title>.md

A shared checklist (shopping, packing). The body is task lines, optionally under `##`
headings (`## Bakery`).

### `todos`: To-dos/<Name>.md

Someone's to-dos (`who: ["[[Sam]]"]`), or the family's (`Family.md`). Everyone who uses the
app has a list of their own (the first to-dos list that's for them alone; FamLogic makes one,
named after them, if there isn't one). Task lines, as
above; `when:` on a task's note or `📅` on a line says when it matters.

### `chore`: Chores/<Title>.md (Chores)

```markdown
---
type: chore
famlogic_id: c3f9a1e2b4
who: ["[[Sam]]", "[[Mia]]"]
every: week
due: 2026-12-02
stars: 2
---
# Bins out

Green and black bins to the curb on Sunday evening.

- [x] 2026-11-24 done by [[Sam]]
- [ ] 2026-12-01
```

- `every`: `day`, `weekdays`, `week`, `2 weeks`, `3 days`, `month`, or days such as
  `mon,thu`; leave it out for a chore done once.
- `due`: the next time it's due. `when`: a time of day, if it matters (`after school`, `18:00`).
- `stars`: optional, earned by whoever does it (children love them; parents spend them).
- `famlogic_id` is FamLogic's: don't change it. A chore you write without one gets one.
- Below the description, one task line per time it's due. When it's done the line
  becomes `- [x] 2026-11-24 done by [[Sam]]`, a new `- [ ] <next date>` line is added
  and `due` moves on. **Prefer the API to tick chores** (below): it also gives the
  stars and tells the parents. To retire a chore, add `archived: true`.

### `event`: Calendar/<YYYY-MM-DD> <Title>.md

```markdown
---
type: event
start: 2026-12-05T15:30
end: 2026-12-05T16:15
who: ["[[Sam]]"]
where: Smile Dental
---
# Dentist (Sam)

Bring the referral letter.
```

- `start` and `end` are `YYYY-MM-DDTHH:MM` in local time; an all-day event uses dates
  only (`start: 2026-12-24`). `end` is optional.
- Repeating events: `every:` as for chores, plus `until: YYYY-MM-DD` if they stop.

### `meals`: Meals/<YYYY-Www>.md

```markdown
---
type: meals
week: 2026-W49
---
# Meals, week 49

## Mon 2026-11-30
- Dinner: [[Lasagne]]

## Tue 2026-12-01
- Dinner: Fish tacos
- Lunch (Sam): packed
```

- One `##` heading per day, `## Ddd YYYY-MM-DD`. Lines are `- Meal: dish`; a dish can
  link to a recipe.
- Shopping for the week goes in `Lists/Shopping.md`, not here.

### `recipe`: Meals/Recipes/<Title>.md

Front matter may give `serves`, `time` (minutes) and `tags`. The body has
`## Ingredients` (one per line, as tasks so they can be ticked off while shopping or
cooking) and `## Method`.

### `meeting`: Meetings/<YYYY-MM-DD> <Title>.md

```markdown
---
type: meeting
date: 2026-11-29
---
# Sunday family meeting

## Weekend plans
The park on Saturday, or the pool if it rains?

- [ ] Pack the picnic @Sam
- [ ] Bring the football
> We'll go to the park if it's dry.
```

A family meeting (Meetings). Each `## ` heading is a topic (a slide), the lines under it are
what it says, `- [ ]` lines are jobs (`@Name` when someone has it; without, it needs a
volunteer) and `> ` lines are notes. A job sent to the Lists is marked 📋.

### `routine`: Routines/<Title>.md

```markdown
---
type: routine
who: ["[[Sam]]", "[[Mia]]"]
starts: "19:30"
ends: "20:30"
days: [sun, mon, tue, wed, thu]
---
# Bedtime

- [ ] Bath
- [ ] Pajamas
- [ ] Brush teeth
- [ ] Two stories
```

A list of steps to go by that comes round again. Steps can be ticked off for this
time round, and FamLogic clears the ticks when the routine starts again, so don't
keep history in it. With `starts:` (and `days:`, every day if left out) it comes on
by itself; with `ends:` too, it switches off then. Without `ends:` it stays on until
the next routine starts.

Each step gets a picture, so children who don't read yet can follow along: "Brush teeth" shows
🪥, "Pajamas" 🌙, "Pack school bag" 🎒, and so on. To choose a step's picture yourself, start the
step with an emoji: `- [ ] 🦖 Feed Rexy`.

### `rhythm`: Routines/<Title>.md

```markdown
---
type: rhythm
who: ["#kids"]
days: [mon, tue, wed, thu, fri]
---
# School days

- 07:00 [[Morning]]
- 15:30 [[After school]]
- 19:30 [[Bedtime]]
```

Which routine is current, and from when, on the given `days`. In `who`, `#name` means
a group or tag.

### Coming soon: Health, Vehicles, Budget, Pets, Contacts (Profiles and Home care are built)
These modules aren't built yet, but a family can switch them on and keep their notes now
(by hand, or by telling Steward). FamLogic will read these notes when each module arrives,
so use the folders and fields below. Logs are dated lines in the body, newest last.

```
Outings/     one note per outing: 2026-11-29 Park loop.md   type: outing  (who, kind: walk|run|ride, distance, time)
Health/<Name>/  per person: Steps.md, Food.md, Weight.md, Sleep.md...  type: health-log (metric, unit, goal)
             body: dated lines, "- 2026-11-25: 8,412 steps" or "- 2026-11-25 12:30: Turkey sandwich, 420 kcal, P 28 C 40 F 14"
Cars/        one note per car: Sienna.md                    type: car     (make, model, year, plate, mileage)
             body: "## Fuel" lines "- 2026-11-25: 15 gal, $56.00, 84,210 mi"; "## Service" lines "- 2026-10-02: oil change, 81,900 mi, $64"
Budget/      Bills.md (type: bills; one line per bill: "- Electric: $120, day 15, monthly", and ", paid 2026-11"
             once it's paid for that month; Budget's Bills page, built, reads and keeps these lines; grown-ups only),
             Debts.md (type: debts; "- Car loan: $8,400 at 6.9%, $310 a month"), Spending/2026-11.md (type: spending; dated lines)
Pets/        one note per pet: Biscuit.md                    type: pet     (species, born, vet: "[[Dr Lee]]")
             body: "## Feeding", "## Walks", "## Medicines", "## Vet" (dated lines for visits and shots)
People/      profiles (Profiles) are sections in each person's note, below the title: "## Birthday",
             "## Allergies", "## Medicines", "## Sleep", "## Likes", "## Dislikes", "## Sizes", "## Doctor",
             "## Emergency contacts", "## Notes" (one item per line)
Home/        Home.md (type: home): the home's profile (tenure: own|rent, features: [hvac, smoke, ...],
             bins: thu, recycling: thu, recycling_every: week|2 weeks). Home care (built) keeps its upkeep
             as ordinary chores in Chores/ with for: "[[Home]]" and source: home:<job>, and bin days
             in Calendar/ the same way. Change the profile, not those chores' source.
Contacts/    one note per person or business: Dr Lee.md     type: contact (phone, email, address, for: "[[Biscuit]]")
```

## The API (for agents with a key)

Editing text is fine, but the API does things properly: it notifies the right
people, keeps stars, and checks permissions. A family admin makes a key in the web
console (Settings → AI Integration) with the scopes it may use; send it as
`Authorization: Bearer fl_...`. The full description is at `/api/v1/openapi.json`.

| Do | Call | Scope |
|---|---|---|
| Who's in the family (ids, names, roles, stars) | `GET /api/v1/people` | people |
| All chores, and stars | `GET /api/chores` | chores |
| Add a chore ("tell Sam to unload the dishwasher") | `POST /api/chores {title, who: [id], due?, every?, stars?, notes?}` | chores |
| Tick one off ("I finished the dishwasher") | `POST /api/chores/{id}/done {by: id}` | chores |
| Change or retire one | `PATCH` / `DELETE /api/chores/{id}` | chores |
| Give or spend stars | `POST /api/members/{id}/stars {add or set}` | chores |
| Rewards, and answering a child's ask | `GET /api/rewards`, `POST /api/rewards/asks/{id}/approve` | chores |
| Lists and to-dos, with item ids | `GET /api/lists` | lists |
| Add to a list ("add milk to the shopping") | `POST /api/lists/{id}/items {text, who?, due?, section?}` | lists |
| Tick an item off (or back on) | `POST /api/lists/{id}/items/{item} {done}` | lists |
| What happened today | `GET /api/feed?from=&to=` | feed |

Rules for agents using the API:
- **Who's talking matters.** Only tick a chore off for the person who says they did it,
  or when a parent says so. Don't let a child tick off a sibling's chore.
- **Ask a parent first** before giving or spending stars, retiring a chore, or
  changing who a chore is for. Never delete notes.
- Keep chore names short and plain ("Unload the dishwasher"), and put details in `notes`.
- If you're unsure which person someone means, ask instead of guessing.

## What FamLogic does with the vault today

FamLogic keeps the folders, the home note, this guide and the **People** notes;
**Chores** (chores) lives in `Chores/`, **Lists** (lists and to-dos) in `Lists/`
and `To-dos/`, and **Calendar** (the calendar) in `Calendar/`, as above. Calendar notes
may also have `uid` (FamLogic's, for phone sync: don't change it) and `rrule` (a standard
repeat rule, e.g. `FREQ=WEEKLY;BYDAY=TU`) instead of `every`. The other types are the agreed
format: lists, to-dos, the calendar, meals and routines are moving onto them in the
coming versions. Notes you write in this format now will be picked up as each one
arrives.

Chat messages and locations are *not* in the vault (there are too many of them, and
they're private). Agents reach those through FamLogic's API, with a key a parent
creates.

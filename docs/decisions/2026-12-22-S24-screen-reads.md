# What a screen reads (Proposed)

Date: 22 December 2026. Status: **Proposed** (engineering choices under 06AX and 04A; the spec lists what a display may show, not how a screen with no account reads it).

- **Separate routes, same shapes.** A paired screen's token reaches only routes under `/v1/display/`. Each answers in the same JSON shape as the account route for that module, so the Home tiles run unchanged through a `ScreenApi` that overrides only the read methods.
- **Module first.** A route answers only if the screen's viewer permissions include its module, and the module is not one a screen can never show. Otherwise it is not found.
- **Calendar: the household's own calendar, title and time only.** Only events whose audience is everyone and that are not private appear. Notes and place are always empty. Events shared with selected people never appear. Windows are at most 62 days. Easy to widen later, one place: `calendar.ScreenInstances`.
- **Meals: day, slot, title and servings.** Cooks and recipe links are left out.
- **Bulletin Board: shared boards only.** Boards and notices shared with the whole group; private boards never appear. Makers, authors, acknowledgements, required-reading flags and removal rights are left out, and expired notices are not listed.
- **Family members: name, preferred name, emoji, colour, pet species and memorial.** Only cards shared with the whole group. Birthday, pronouns, account link and photo stay off the wall.
- **Wake Up Clock: every clock of the group, without its owner.** A wake clock is made to be read from across a room. Who it belongs to, one-day exceptions and edit rights are left out. A group that does not want a child's clock on a wall leaves Wake Up Clock out of that screen's permissions.
- **Checklists and shopping lists: shared checklists only.** One route serves both tiles and opens if the screen may show shared tasks or shopping lists. Title, due date and items with their ticks; owner, assignees, notes, history and who ticked what are left out. Tasks, chores and routines never go to a screen.
- **Maintenance: jobs due soon or overdue on shared assets.** Asset, job and date or use left. Who made a rule, who is reminded, and all costs are left out.
- **Not built yet:** feed (it needs a rule for naming authors on a wall; proposed: first name only, to be settled), and Timeline blocks on the day bar.

- **Day bar: the Timeline the profile names, shared with the group.** The bar's blocks come from `GET /v1/display/timeline`, which answers only with the Timeline named in the screen's own profile and only if it is shared with the whole group; there is no way to ask for another. Owner, a waiting change, linked routines and edit rights are left out. The bar draws proportional coloured blocks with the emoji and label in them (never colour alone), a moving marker read in the Timeline's own time zone, and a label that travels with the marker and names the block now, or free time in a gap. Overnight blocks are drawn at both ends of the day. A screen whose profile names no Timeline keeps the plain bar. Per-display weekly assignments and showing a linked routine once at block start are not built yet.

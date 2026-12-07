# FamLogic roadmap

FamLogic is a self-hosted family hub built from modules; location sharing (the Map module) came first. How the pieces fit together is in [Architecture](Architecture.md).

## Principles

1. **Self-hosted and private.** One small container, your data in one folder, no third-party accounts or cloud. Works without Google services (the Google edition only adds extras).
2. **Modular.** Each family switches modules on at first setup (Settings → Modules). Apps hide what's off. A module that's off stores nothing.
3. **One app for everyone.** The same APK becomes a parent's app, a child's app or a family display, depending on how the device joins and what a parent approves.
4. **Markdown for family content.** Chores, lists, menus and schedules are Markdown files (with YAML front matter and `[[links]]`) in a vault folder: readable in Obsidian, editable by people and AI agents, easy to back up.
5. **Agent-friendly.** A documented API with scoped keys, so an agent (Hermes with a cloud model or a local Ollama, or anything else) can add to-dos, plan meals or post a reminder in chat.
6. **Kid-proof.** Children never need to manage a password; parents can see children's chats, and can revoke any device.
7. **Off means off, and each switch says what it shares.** Switches that affect others live on the server; personal alert choices live on the phone.
8. **Every kind of family.** Don't assume the children go to school, that weekdays look alike, or that there are two parents. Homeschooling, unschooling, co-ops, shift work and shared custody are all normal: places are whatever the family names them, routines and check-ins are open-ended (any days, any times, changed as often as life does), and examples in the apps say "Co-op", "Grandma's" or "Practice" as often as "School".
9. **Everything connects.** Any piece of information (a person, a pet, a car, a bill, a recipe, an appointment) can be linked to anything it's relevant to, entered by talking to Assistant (self-hosted or cloud AI), seen and edited in Obsidian by those who like to, and kept local and private. FamLogic remembers it all and reminds you of what you need when you need it.

### The long view
FamLogic aims to be the one family platform: location (in place of Life360), the family calendar, lists and chores (FamilyWall, Yuvomi, Google Keep), car upkeep (LubeLogger), activity (Strava), budget and more, for any age, family shape, lifestyle and level of tech comfort. Self-hosted first; later perhaps a hosted cloud version by subscription, with the strictest privacy policy we can write (your data is yours, never sold, never used for ads or training, exportable and deletable in one click). We're in alpha: this is the direction, not a promise of dates.

## Prioritized plan

Status: ✅ done · 🔨 next · ⏳ queued

### ✅ Phase 0: FamLogic foundation (0.15.0)
- FamLogic as a suite: one app, one Docker image (`ghcr.io/pretendgineering/famlogic`), one data folder.
- Module system on the server, first-run module chooser and Settings → Modules in the web console; apps learn which modules are on.
- Web console restructured: rail navigation with Home, Map, module pages, Family, Devices and Settings (Modules, Server, AI & API).
- Parent/child roles on every person, set in Family.

### ✅ Phase 1a and 2: Roles and Chat (0.16.0)
- Roles: admin, parent, older child (may use a password), younger child (one-time join code, no password), and family members who don't use the app. Only the main admin grants admin.
- Web console login with your own account; parents get parent tools, admins the admin pages.
- Chat: family chat, named groups and one-to-one, photos, read receipts, notifications with Reply, parents can read children's chats; stored in SQLite (`chat.db`).
- App: a tab bar for the modules that are on (Map, Chat), hidden when only one is.

### ✅ Phase 3: Design language (0.17.0)
- **Serif headings, sans text:** Liberation Serif (the free, metric-compatible Times New Roman, OFL-licensed and bundled, so it works offline) for titles, names, card headers and big numbers; a clean sans for body text and controls. "Firm but friendly": old meets new.
- **Themes,** chosen per device (app) or per browser (console), each with light and dark: **Default** (a muted Dracula), Warm paper, Forest, Ocean, and High contrast. (Purple was dropped in 0.20; renamed and joined by many more in 0.23.)

### ✅ Phase 3b: Home screen, parents' controls and tablets (0.19.0)
- **Home screen** with tiles: a live map that opens Map, chat with the latest message, SOS, check-in, and module tiles as they arrive. Adults arrange their own; parents arrange children's.
- **Parents' controls:** one family **parent PIN** (set by an admin) locks settings on children's devices and displays; per child, parents start from the *younger* or *older* preset and switch sections and features on or off.
- **Chat moderation:** a child's new group waits for a parent's OK; parents can pause, block or delete chats with a child in them and delete messages; anyone can delete their own messages and **mute** a chat (1 h, 8 h, until tomorrow, always).
- **Device mode:** phone, interactive tablet or **display tablet** (full screen, screen on while charging, no location sharing, settings behind the PIN).
- **Tablets and landscape:** a navigation rail, the map beside the people list, the chat list beside the open chat, chats as a shade in portrait; bigger pictures and buttons for younger children.
- Small things: rotating keeps what you typed; a camera icon that takes a new photo or picks one; senders' pictures in chat; a clearer selected tab.

### ✅ Phase 3c: Access & Control, grandparents and a friendlier app (0.20.0)
- **Module names** with a vibe: Map, **Chat**, **Calendar**, **Lists**, **Chores**, **Routines**, **Meals**, **Family display**, **Front Room**, **Assistant** (nudges stay nudges). **Plain Labels** switch (Customize, and the console's Look) for Map, Chat, Calendar…
- **Access & Control** page in the console: everyone in a list that opens into their switches. Per child: a preset, then each module **Off / View only / Can add / Full** and single features; bigger buttons and picture icons; their home screen (drag to reorder, sizes); **open their settings for 10 minutes** from afar. The parent PIN lives here.
- **Grandparents:** a role with the whole app but no parents' controls or children's chats; bigger buttons and picture icons as options.
- **Children's settings:** none for younger children, only Customize/Account/About for older ones; the secret way in is holding the family name for 5 seconds, then the parent PIN.
- **Home screen:** tiles in half, full-width and big sizes, dragged by a handle and resized with a corner grip; half tiles pair up or fill the row; in landscape the map sits on the right beside the tiles.
- **Picture icons** (a tiny map, a talking face, an alarm, a house, a waving hand, a camera): the default for younger children. A bigger SOS button with an icon.
- **Layouts:** map and navigation rail on the right; chats split the list open in portrait (younger children; everyone else gets the chat full screen, since 0.22.0); photos wait with an ✕ until Send; children can't delete messages or mute chats unless a parent allows it; family chat and group icons.
- **Settings:** Title Case, Customize (your icon, colors, names, map) third, Account second, **Control Deck** as a single switch; the app no longer draws under the status bar.
- **Nudges:** 👍 ❤️ 👋 😊 🏠 🤠 👽 👹 (and 🍆 🍑 between grown-ups), from the app, from 👍/❤️ buttons on check-in notifications, and from the watch, which also offers them as a reply to a check-in. **FamLogic Face** watchface: serif type and the app's color themes.

### ✅ Voice for chat (0.21.0)
- Built into the server image: Whisper (speech to text) and Piper (reading aloud; Kokoro since 0.25), private and the same everywhere; the phone's own speech where it works better (Automatic: the Google edition uses it when present).
- Younger children: a big push-to-talk smiley that pops and glows while held, sends what they said and reads it back; new messages read aloud; "Oops, try again!" when nothing was understood. Everyone else: a small talk button that types into the message box. A per-child switch in Access & Control.
- Next for voice: the Pebble (hold to talk on watches with a microphone), the TV and Control Deck, and talking to your own agent (Assistant).

### ✅ Home and chat polish (0.22.0)
- Arranging Home: tiles follow your finger and the others make room as you drag; the corner grip stretches an outline that snaps to half width, full width or big.
- One-button tiles (SOS, Check in) are the button, edge to edge. On Home the tab bar slides away (the tiles lead everywhere); it slides back in the other sections.
- Chats open full screen in portrait; younger children keep the split-open list, now pinned while a chat is open and edge to edge.

### ✅ Layout, settings and looks (0.23.0)
- **Settings in seven pages,** edge to edge: Location Sharing, You, Look and Feel, Alerts & Safety, Groups & Fences, Watch & Ring, About (with Device Mode folded under Advanced). Lists that are only just too long squeeze their rows to fit instead of scrolling a few pixels.
- **Home screen:** flat, edge-to-edge tiles (squares appear only while arranging); a **drawer of tiles** to drag onto the screen; half-width tiles keep their size (the map too); the Chat tile's half size has quick buttons for the family chat and your last chat; **chat shortcut** tiles open one chosen chat, with that person's face; "coming soon" tiles for planned modules. Module switches in Look and Feel (admins: the family's; everyone else: hide on this phone).
- **Map:** opens where it last was and jumps (rather than flies) to the family, so there's no jittery first load.
- **Talking:** a wide talk bar above the message box for children and tablets; a friendlier, grinning smiley.
- **Themes:** Hannah's Theme, Hobbit Door, Boring Blue, Lofi Cabin, Logic Noir, Suspicious Orange, And Chill, Night Shift, Gamer Mode, Grandma's Couch. More icon colors, a color mixer and many more emoji.

### ✅ Voices and layout (0.25.0)
- **Reading aloud:** Kokoro voices on the server (warm female and male), each person's chosen **reading voice**, a small speaker beside every text message, emoji and stretched words tidied before reading; a plain microphone for grown-ups, a smiley with sound waves for children; a paper airplane for the children's Chat; "Sent!" instead of reading the whole message back.
- **Home screen:** 2 or 3 tiles across (Look and Feel), tiles 1 to 3 columns wide and 1 or 2 rows tall.
- **Console:** the same edge-to-edge design language as the app (flat sections, hairlines, the map to the edges).

### ✅ Chores, the family feed and Assistant keys (0.27.0)
- **Chores (chores)**, the first module on the Markdown vault: each chore is a note in `Chores/` (who, how often, when it's next due, optional **stars**), so Obsidian, the console, the app and AI agents all share it. Children tick theirs off with a big round tick (done straight away; parents are told and can undo); parents add chores, tick for someone, and see everyone's stars.
- **The family feed:** swipe right from Home for today's timeline ("Sam got to School", "Mia did *Unload the dishwasher* ★2"), with earlier days a tap away. Kept on the server for 60 days, with the same who-sees-what rules as alerts.
- **Assistant API keys:** the console (Settings → AI & API) makes named keys with scopes (people, chores, feed, location), shown once, logged and revocable; agents act as a grown-up named after the key. An OpenAPI description at `/api/v1/openapi.json`, and rules for agents in the vault guide. ("Tell Sam to unload the dishwasher" works today with an agent like Hermes; talking to it from the app comes with Assistant.)
- **Home:** the map tile takes any size (a plain preview when it's one tile wide or tall, its title bar from 2×2); dragging a tile now makes room wherever you hold it; the resize bars are easier to grab near the screen edge without triggering Back. Module switches live only in the console now: on a phone, tiles you don't want go in the drawer.

### Design rules
- **Say it short.** Descriptions, hints and empty states are one plain line; details live in the wiki.
- **No emoji in text.** Emoji are for people's own icons and nudges, never in labels, descriptions or "nothing here" messages.
- **The second color is for small accents** (tile icons, the family name, selected chips and switches); the main color is for actions.

### Design rule: tiles grow into mini versions
A module's home tile is a **shortcut when small** (an icon, a name, a count) and a **live mini version when 2×2 or larger**: Chores shows the chores due, ticked right on the tile; Lists will show its lists and Calendar the next few events the same way. Opening the tile still goes to the full screen. One tile wide or tall, a tile becomes a strip of its newest items (across or down) with as many as fit.

### ✅ Back to cards (0.26.0)
- After trying the flat, edge-to-edge look, the app and console go back to **rounded cards with a little depth** (Material You): settings in cards, home tiles as spaced cards; every arranging behavior stays (tap to select, edge bars, gliding tiles, the drawer). The map's pull-up sheet stays.

## Focus: the core three, polished first

The map, chat and safety features are what families use every day. Next, each gets a round of real-use polish before any new module starts. After that, modules come **one at a time**, each finished (app, console, watch, docs) before the next.

### ✅ 1. Map (Map), 0.24.0
- The map fills the screen; the people are in a **pull-up sheet** (peek, half, full) that you drag or scroll; landscape tablets keep them beside the map.
- **Pins:** a "how long ago" tag, an arrow for the way someone's heading, a pulsing halo during an SOS, and one shared pin (stacked faces) for people in the same spot.
- **Fences edited on the map:** long-press to drop one, drag inside to move, drag the edge dot to resize, name and save in a bar at the bottom.
- **Trips** as a day **timeline** of stops and drives; **Share** a trip to a chat.
- **Resting** phones update less often and wake on movement (the significant-motion sensor); "last seen" worded the same everywhere, and honest about old locations.

### ✅ 2. Chat (Chat), 0.32.0
- "Message" from a person's card on the map; reply to a message; reactions (the friendly nudges).
- Photos: a full-screen viewer (pinch to zoom, save), several sent at once.
- Voice messages (tap the mic when the box is empty); search across your chats; a "new messages" button when you've scrolled back; "is typing…".

### ✅ 3. Safety, 0.33.0
- **SOS** opens full screen on everyone else's phone, even locked, with an alarm that rings on silent: who, where, how long ago, how far, and Call, Directions, I'm on my way and I've seen it.
- **Check-in times** for children (a parent sets them on the child's card): a fence, days and a window; the child is reminded at the start, parents are told if they haven't arrived or checked in by the end.
- **Fence alerts** switched on or off right in the fence editor, with a test alert.
- **Where's my ride?** Answer a "Pick me up" (or an SOS) with "On my way" and the other person sees how far you are and about how long until you get there.
- **Call buttons** on SOS, pick-up, low-battery, quiet-phone and missed check-in alerts, for everyone who adds their number (Settings → You).

### ✅ 4. Guided setup (the on-ramp), 0.37.0 (first version: modules, family name and PIN, people, Home and one more place, phones, a short tour; Settings → Server → Run setup again)
A walkthrough in the web console that sets everything up properly the first time, by asking questions rather than showing settings, and can be run again later (Settings → Run setup again) to revisit any step:
- **About you and the server:** your name, the family's name, the admin password, and the **parent PIN** (what it's for, and why children's devices need it).
- **Who's in your family?** Add each person with their role, in plain words: "a parent", "a grandparent", "a child", "someone who doesn't use the app (a baby)".
- **For each child:** "Can they read yet?" (picks the younger or older preset and picture icons), "Do they have their own phone or tablet?", "Should they be able to start chats, send photos, pause their location?", "Male or female reading voice?". Each answer sets the matching switches, with a short line on what it does.
- **Modules:** which parts the family wants (Map, Chat, and the ones coming), with a sentence each.
- **Places and groups:** add Home and the places you go often (a co-op, lessons, work, Grandma's) as fences (address search), and whether anyone needs a separate group (grandparents, friends).
- **Getting phones connected:** invites with QR codes for each person, in the order they were added, ticked off as each phone joins.
- **A short tour** at the end: where each setting lives now, so they can find it again.
- Setup can't be skipped on a new server, only paused and resumed; everything it sets can be changed later.
- **Next: questions that suggest modules.** "Do you have pets?", "Do you drive?", "Do you own or rent your home?", "Do you homeschool?", "Want help with a budget?" Each answer suggests modules to switch on (and examples to start with), but the family always makes the final choice.

### ✅ 5. Android widgets, 0.37.0 (first version: Family, and Check in + SOS)
- **Map snapshot,** **check in** in one tap, **SOS** (hold), **one person's card**, **latest chat message** with Reply, **talk to Mom** (for kids), **quick nudges**, **where's my ride?**. Module widgets come with each module.

### ⏳ 6. Modules, one at a time
In this order (each is finished before the next starts):
1. ✅ **Lists** (called Odds & Ends until 0.41.0; to-dos and lists), 0.34.0: shared lists and someone's to-dos as Markdown, sections, `@who`, tick from the tile, Assistant can add and tick.
2. ✅ **Chores** (chores), 0.27.0. Next for it: chores on the Pebble, a "spend stars" list of rewards, and talking to Assistant from the app ("I finished the dishwasher").
3. ✅ **Routines** (routines), 0.36.0: checklists that come round at a time on chosen days, current routine per person, ticks clear each time.
4. ✅ **Calendar** (calendar), 0.35.0: events as Markdown, repeats, two-way CalDAV with phones (DAVx5, iPhone, Thunderbird), agenda tile, Assistant can read and add. Outside calendars by link since 0.40.0.
5. ✅ **Meals** (meals and recipes), 0.36.0: the week's meals as Markdown, recipes, ingredients to the Shopping list in one tap.
6. **Assistant** (the agent bridge): your own AI agent, using FamLogic's API with scoped keys and the vault guide; voice in, voice out.
7. ✅ **Family display** (the TV app, 0.43.0). Front Room (Control Deck round two) still to come.

### ✅ Assistant everywhere, 0.39.0
- A small Assistant button in the corner of every screen (app and console, not Chat): tell it what to add, change or remove there. It knows which page it was asked from, and the page updates after it answers.
- It uses FamLogic's own actions where one fits (chores, events, lists, meals, recipes) and otherwise reads the vault guide and reads and writes notes directly (grown-ups only), so it already works for modules still being built.
- Shown only when Assistant is on (set up during first-run setup, or later in Settings → AI & API).

### ✅ 0.40.0: Assistant polish, outside calendars, setup questions, Who's Who
- **Assistant:** Undo puts back everything its last answer changed (leaving anything changed again since); each answer lists what it changed; hold to talk to it in the web console too.
- **Calendar:** outside calendars by link (school terms, sports, holidays). Parents add them; everyone sees them, read-only, in the app, the console and on phones through calendar sync.
- **Setup:** a few questions about the family (pets, a car, a home, routines, money, health, AI help) suggest modules; the same questions are under Settings → Modules → Help me choose.
- **Who's Who (profiles):** birthday, allergies, medicines, sleep, likes, dislikes, sizes, doctor, emergency contacts and notes for each person, in their People note. Everyone sees them; parents change anyone's, older children and grandparents their own. Print or share one as a page for a sitter, with the parents' numbers.

### ✅ 0.41.0: Lists, and Assistant sorts your day
- **Odds & Ends is now Lists:** what's on the docket. One-off jobs, errands and projects (not the regular chores, which are Chores), and shared lists like Shopping.
- **Ramble it off:** tell Assistant everything you need to do today and it sorts each thing: regular jobs become chores, anything at a set time goes on the calendar, one-off jobs go on your Lists, and things to buy go on Shopping. Everything can still be done by hand; Assistant is optional.

### ✅ 0.42.0: Home care
- **Home care** is a simple profile of your home: tick what it has (furnace, smoke alarms, fridge filter, gutters, a lawn, a septic tank and more) and which days the bins and recycling go out. FamLogic keeps the matching upkeep as ordinary chores in Chores (for anyone) and puts bin days on the calendar. Untick something and its chores retire; each chore's history is the log.
- Assistant can set up the home and tick off its jobs ("I changed the furnace filter").
- Vehicles (vehicles) and Pets (pets) will work the same way: a profile and a log for each, feeding chores, the calendar and, later, the budget.

### ✅ 0.43.0: Family display, the TV app
- **A FamLogic app for Google TV** (its own download, famlogic-tv.apk): the family's day on the big screen. Today's feed, what's coming up, routines on now, meals, chores and locations, moved through with the remote, plus shortcuts to your TV apps (Jellyfin, Spotify, SmartTube or any you pick).
- **Follows the sun:** light in the morning, dimming towards evening, dark at night, from sunrise and sunset at home.
- **Quiet time:** parents and grandparents start it from the TV tile on their phone or the console's TV page (30 minutes, an hour, two, or until ended); the TV shows a calm quiet-time screen until it ends.
- **Messages to the TV:** type or say one ("Inside voices please, the baby's asleep") and it shows big on the TV until someone presses OK.
- Can be the TV's home screen (see the Family display guide).

### ✅ 0.44.0: The TV as one dashboard
- **One screen, no scrolling:** a greeting for the time of day, and the family's Routines (on now and later today), Chores and Lists side by side.
- **Buttons down the right** for the map, the feed, Assistant (by the remote's microphone), Calendar and Meals; choose which in Customize.
- **The launcher** shows 1 to 6 big picture tiles; parents can upload a picture for any app on the console's TV page.

### ✅ 0.55.1: Plainer words, fewer warnings, and tidier pages
- **Plain wording is the default** (console and app): Map, Chat, Calendar and so on, with Assistant's plain name now **Assistant**. It can still be switched off.
- **Fences start smaller:** 50 m, or 150 ft where people think in feet. The size choices follow your region too.
- **Routines say "Repeat":** a time of day and the days of the week, with the day buttons centered. The old "comes round" wording is gone from the apps, Assistant and the guides.
- **Meals's second tab is "On hand"**; **Non-user member** is the short name for family who don't use the app; **Trash day** replaces "bins" (the chore and the calendar entry).
- **Home care:** any job's frequency can now be **Never**, and each job can have a **start date** (otherwise one interval from today, as before).
- **Fewer warnings:** a TV or display tablet no longer lists location, battery or notification warnings; a family tablet still gets the battery one; phones get everything. The app version shows once on the Devices page. Children aren't told they have no password.
- **Smaller fixes:** the picture frame tile can be resized, "coming soon" tiles say so instead of opening Assistant, the 1 x 1 weather tile is centered, and the console's module pages have even spacing on every side.

### ✅ 0.95.0: Starts and ends for to-dos, lists and chores
- **To-dos:** besides a start day, a to-do can start at a time, or once someone it's for gets to a place; and end at a day and time, or when they leave a place. One that ends without being done says so and leaves Mine; ticking it afterwards still counts. Console: "Starts and ends" in the item editor; app: "Starts and ends…"; Steward can set the place and end ones.
- **Lists:** a list can end on a day (and time) or when someone it's for leaves a place, along with starting on arrival. What isn't done by then ends with it. Changing the end reopens it.
- **Chores:** a chore can start at a time, or once someone it's for arrives somewhere, on the day it's due. Until then it shows "not yet" and stays out of Mine and place reminders. Ends work as before.

### ✅ 0.94.0: Tagging says whose calendar it's on
- **Calendar:** an event with nobody tagged (or everyone) is the family's: everyone sees it, and the TV shows it. Tagging only some people makes it theirs: only they and whoever added it see it, in the console, the app, Steward, agents, phone sync and the evening wrap-up, and it's not on the TV. Pets never narrow it. The event form says so under "Who", and Steward leaves "who" empty for family things.
- **Admin Mode reaches children's calendars:** an admin in Admin Mode sees children's events (ones a child added or is tagged in, personal ones included), never another grown-up's. Without Admin Mode, an admin's calendar is their own like anyone's.

### ✅ 0.93.1: Admins see only their own personal events
- **Privacy fix:** in 0.93.0 an admin could see another admin's personal events. Being an admin now gives no view of anyone's personal events unless they're tagged in them (once someone has left the family, admins see theirs, to tidy up).

### ✅ 0.93.0: Your own agent, personal calendars, stars on the TV, trackers kept
- **Fix:** switching a tool on or off in the app's Tools page (as an admin) switched every other module off. Now only that tool changes.
- **Your own AI agent:** outside agents (Hermes, OpenClaw, Claude Desktop, any MCP client) have their own switch, AI & API access, and work with Steward off. A key can be someone's own: their agent acts as them, sees and changes what they can, their own things included, and nobody else's. Any grown-up makes one for themselves (console: Settings → Look; app: Settings → Account); admins can make one for any grown-up, or a key for the family's agent.
- **Agents reach everything Steward does:** every Steward action has a key scope (with a test so new ones can't be missed), and over HTTP keys also reach meetings, Maintenance, profiles, the home, the pantry, the budget and (someone's own key) chat.
- **Stars on the TV:** ending a family meeting on the TV gives its stars there and then, like anywhere else; each is in the feed, and a parent can take stars back from the meeting afterwards.
- **Personal calendars:** an event can be "just mine" (console, app, Steward, and each person's own calendar in their phone over CalDAV). It's seen by whoever made it and the people tagged in it; being an admin gives no view of anyone else's (another admin's included) unless they're tagged. Nobody else finds it anywhere: the list, the TV, Steward, notes or sync. Only its maker moves it back to the family's calendar.
- **Trackers are kept:** removing a progress tracker puts it away with its entries; "Put away" (console and app) and Steward bring it back.

### ✅ 0.92.0: Upkeep history, starts and ends, meetings that finish
- **Upkeep chores keep the history:** ticking off a chore that looks after a vehicle or another thing adds the job to its service history (once, however often the tick is sent); taking the tick back takes the entry out again unless a cost or odometer reading was added to it.
- **Nothing looked after is lost by removing it:** removing a vehicle or another thing puts it away with its history and its upkeep chores; "Put away" in Maintenance (console and app) and Steward bring it back. A vehicle can't be renamed onto another's name.
- **Steward looks after Maintenance and the Progress Tracker:** adding, changing (anything not mentioned stays), logging a job or a reading, putting away and bringing back. A name that fits two things is asked about, never guessed, and Undo puts it back.
- **Lists start on arrival:** a list can wait until someone it's for gets to a place (packing at the cabin); until then its items stay out of Mine and their place reminders stay quiet. It starts once.
- **Chores can end:** a repeating chore can be missed after a time (20:00) or when someone it's for leaves a place. That day is kept as missed, not done, and the chore moves on; doing it late after all turns it done. Console, app and Steward set both.
- **Calendar:** a repeating event can lose all its showings before one (this one and the rest stay). The app's day view shows that day's routines, as the console's does.
- **Family meetings finish:** stars for work done well are given out during the meeting, and at the end the console, app and TV list what's settled with one "Apply changes & end meeting": jobs go to the to-dos, stars are given (by a parent: from the TV they wait), a vote's winner is kept. Applying again does nothing twice. A meeting with no title is "Meeting from <date>". Steward can end one too. In the console, slides are put in order by dragging them by their handle (the others move aside to show where it lands; arrow keys on the handle work too).
- **Home tiles:** the console has Tools, Family Meetings and Fuel & Mileage tiles, and the app's tile drawer goes module by module, like the console's.
- **Sturdier:** the Tasks page catches up as soon as the connection comes back; a tick sent twice, or from two phones at once, counts once; tapping a list item's link only opens the link.

### ✅ 0.91.0: Steward edits, Maintenance, Tools
- **Steward changes what's already there:** move an event (an all-day one to a time, a new place, a new day keeping its length) or remove one, reword or remove a list item, change a chore or a routine, or take a routine off now. Anything not mentioned stays as it was; when two things match ("the dentist"), Steward asks which. It only changes what the person asking may change, says what it actually did, and Undo puts it back.
- **Steward and notes:** a note in a module's folder (Calendar, Lists, Chores, Budget, Profiles, Trackers…) is only read or written by Steward for someone that module lets in, and someone's own bills stay theirs. Long notes are read in pages, never cut off, and a rewrite has to say which version it read: if the note changed in the meantime, or the rewrite would drop most of it, it's refused instead of losing anything. Small changes go through `edit_note`, which swaps one exact passage.
- **Lists:** plain bullet lines stay as reference (shown, added, reworded, removed; never ticked or counted), and on the phone they have no tick box. A list item can start on a day (🛫): until then it's out of Mine and out of place reminders.
- **Routine ends are kept:** across restarts, once even when two devices notice the same end, with 60 days of history (console: the routine's history; app: each routine's "Ended" list).
- **Maintenance:** one place for everything the family looks after: homes (Home care), vehicles, RVs, boats and trailers (Vehicles), and appliances, computers, servers, tools and anything else. What's coming up across all of them, the last year's spending, and each thing's details and service history. Logging a service that repeats makes one chore for next time (never a second one), so upkeep still shows in Chores and reminds once. Home care and Vehicles keep their records and switches, as areas of Maintenance.
- **Tools:** Family Meetings, Fuel & Mileage and the new Progress Tracker (numbers over time toward a goal: savings, reading minutes, practice; the family's or your own) each open on their own, and an admin switches each on or off on the Tools page (console rail; app: the Tools tile).
- **Home tiles:** Maintenance, Tools, Fuel & Mileage, Progress and My tasks tiles in the app; the console's tile drawer is grouped by module (Tasks, Maintenance, Tools…), with My tasks, Maintenance and Progress tiles.

### ✅ 0.90.0: Tasks, finished: live, each their own, starts and ends
- **Live:** a to-do, list, chore or routine changed anywhere (another phone, the TV, Assistant, Obsidian through the server) shows on every open Tasks page and app within a second or two, without waiting for the next refresh. Nothing about the change is sent, only that something changed; each device fetches what it may see.
- **A list each of them does:** a list for several people (packing for camp, for Sam and Mia) can be done by each of them: one list, kept up to date for all of them, and each ticks their own. An item is done for the family once they all have; a grown-up sees who's done what, and can tick for one of them. Points on an item go to each person who does it, once. Off by default, so a list for two grown-ups (the shopping) is still done once by either. Console: the list's "Each of them does it"; app: the list's ⋮ menu.
- **Routines start and end by place too:** a routine can come on only once someone is at a place (at once if they're already there), and end early when they leave one, or once they've done every step. Its end time (or the end of the family's day) is an end too: whichever comes first ends it. How it ended is kept ("Ended 8:12pm: left Home, 2 steps not done"); the steps that weren't done stay not done, and next time round they carry a small ⚑ "missed last time". When a child's routine ends, the family feed tells the grown-ups (not the other children). Console: "Starts and ends early" in the routine editor; app: New routine, and each routine's "Starts and ends…".
- **Mine in the app:** Tasks opens on what's yours today (your to-dos, chores due, the steps left of routines on now), ticked in place, with a box for a new to-do of your own, like the console. The To-Do, Chores and Routines home tiles open their own tab.

### ✅ 0.89.0: one Tasks module
- **To-dos and lists, chores and routines are one module, Tasks:** one switch in Settings → Modules, one entry on the console's rail and the app's bar, with tabs inside (To-dos & lists, Chores, Routines). Old links and saved bars that pointed at the three go to the right tab. A child's switches for each part are unchanged.
- **Mine:** the console's Tasks opens on what's yours today: your open to-dos, chores due or overdue, and the steps left in routines that are on now, each ticked in place. A to-do typed there goes on your own list; "+ New list" starts another.
- **Enter adds the next step:** typing a routine's steps (console) or list items (app), Enter starts a new line instead of saving.
- **Routines on the calendar:** the day view shows routines that are on that day (all day, or from their start to end), with a Routines button to hide them; clicking one opens it.
- **A family display hides an item tagged for one person** on a family list (Dad's razor blades on Groceries), unless that person shares with the house.

### ✅ 0.88.0: teens, and a budget of your own
- **Teen defaults for older children:** on the Family page an older child can have the older-child defaults or the teen ones. Older children read and understand the calendar and money but don't make their own schedules or manage money yet: they look at the calendar and at a budget of their own. Teens add to and change the calendar and keep a budget of their own. A parent can still change any switch; "Start again from the defaults" goes back to the ones chosen.
- **A budget of your own:** besides the family's bills (grown-ups only), everyone can keep bills of their own (console Budget → "My own"; app Bills → "My own"; a child sees only theirs). They're in their own note in the vault (Budget/People/), seen only by them; an admin in Admin Mode reaches a child's, never another grown-up's. Shared budgets for joint finances are still to come.
- **Changed:** older children's calendar now starts at View only (it was Full). A child whose calendar a parent had set keeps that setting.

### ✅ 0.87.0: when the family's day ends; routines that repeat have an end; the Steward's default list
- **The family's day can end after midnight:** Settings → Server and backup → Time → "The family's day ends at" (midnight, or up to 6am). Until then it still counts as the day before: a chore done at 1am is that day's, an evening routine can run past midnight, and routines started by hand last until then.
- **A routine that repeats is on all day, or from a start to an end:** the console and the app ask for both times (an end before the start is after midnight, as long as it's before the family's day ends), or "All day" on its days. Routines saved before this without an end keep working until they're changed.
- **The Steward puts a to-do with no list named on that person's own To-Do list.** Someone else's own list stays private: it's reached only through a share they made, or by an admin in Admin Mode for a child; otherwise the Steward says so.

### ✅ 0.86.0: the app catches up (what you can do, follow mode, taking points)
- **"What you can see and do" in the app:** Settings → You shows the same plain-words summary as the console: what your role lets you see and change, what Admin Mode reaches and what stays yours.
- **Follow one person on the phone and TV map:** tap someone's pin or their name in the list and the map keeps them in the middle as they move, with a "Following Sam ✕" chip; dragging the map or tapping Everyone stops it. On the TV, choosing a person follows them. Pins glide a little longer than the time between fixes, so they move steadily instead of in bursts.
- **Taking points away from the phone:** a parent taps a child's points on the Points page → "Take points for…" and picks one of the family's habits; it asks before taking them, like the console.

### ✅ 0.85.0: shared routines, each their own ticks; make it a list
- **One routine, several people, each their own progress:** a routine for two or more people (Bedtime for Sam and Mia) has one set of steps, and each person ticks their own. A step is ticked for the family once everyone it's for has done it. A grown-up (or a family display) can tick for one of them, or tick a step for all of them at once. When the routine comes round again everyone starts afresh. A parent's app shows who has done each step. In the note, who's done a step is a hidden `%%done:…%%` comment.
- **Step pictures in the app:** routine steps show their picture again on the phone.
- **What each person can do, in plain words:** the console's Family page shows, for each person, a short summary built from their role, their switches and the family's privacy rules (what they see, what they can change, what Admin Mode reaches, and what stays theirs). A non-user is never counted as a child. Anyone can ask for their own (`GET /api/me/access`).
- **Follow one person on the console map:** picking someone (or Show on map) keeps them in the middle as they move, with "Following Sam · Stop" over the map; dragging the map stops it. Pins also glide a little longer than the time between fixes, so they move steadily instead of in bursts.
- **Make it a list:** a to-do that turns out to be several things becomes a list of its own, named after it, for the same person, with its points as the list's bonus (console: the item's "Make it a list"; app: hold it → Make it a list).

### ✅ 0.84.0: links and points on list items
- **A link with an item:** add one when changing an item (console: Edit; app: hold an item → Change…). It shows beside the item as its own tappable text (the site's name), separate from the tick, and opens in the browser. Only plain http(s) addresses.
- **Points on items and lists:** a parent can give an item points for doing it, and a list a bonus for finishing it all. Points go once to whoever the item (or list) is for, or else whoever ticks it; ticking again pays nothing, and taking the tick back takes them back from the same person, so nothing is paid twice. Family displays never earn points. In the note, `🔗 link` and `⭐ 5` sit on the item's line, and the list's bonus is `points` in its front matter.

### ✅ 0.83.0: reminders stay private, Admin Mode in Settings, Bills on the bar
- **Everyone's place reminders** (the console's and app's "all reminders") now shows each grown-up only their own, the ones they set for someone else, and, for an admin in Admin Mode or the console login, children's. Another grown-up's own reminders were visible to every grown-up; they aren't any more.
- **A family display keeps to the family's things:** a TV or wall tablet already showed only the family's lists, chores and routines; now it also can't tick, undo or change one person's (a list just for Dad, one person's chore or routine) by asking the server directly.
- **Admin Mode in Settings:** the console has the switch in Settings → Look as well as on Home (the app has it in Settings → You), with the banner on every page while it's on.
- **AI Integration → Which model for what: Recommended for my setup.** One button sets a starting point from your models: Profiles, where people are and fences stay on a model at home even if it's small; everyday parts use the home model when it's about 14B or bigger, otherwise either; recipes may use either. It says why, and each part can still be changed by hand. (A first version to refine.)
- **Bills without a tile:** Budget (Bills) is a section on the app's bottom bar for grown-ups, so it's there without adding a home tile; pick or hide it like any other in Settings.

### ✅ 0.82.0: share your own list
- **Share your own To-Do list** with particular people, to look at or to look and change (app: the list's menu; console: open the list). Looking doesn't let anyone tick. Anyone shared with, an admin too, gets exactly that, Admin Mode on or off; taking someone off works at once. A role still limits it: a younger child can only look, and you're told.
- Someone who can change a shared list ticks, adds and changes items, but doesn't give them to someone else, delete yours or the list, or share it on; Steward can't rewrite a shared list's note either.

### ✅ 0.81.0: who sees what, Admin Mode everywhere, and Bills in the app
- **Admin Mode, everywhere:** an admin uses admin authority only in Admin Mode (app: Settings → You or To-Do; console: Home or To-Do), with a banner on every screen while it's on. Deleting what someone else added needs it, in the app, the console, the API and Steward (a calendar app can't be in Admin Mode, so there an admin deletes only their own).
- **Grown-ups' own things stay theirs:** Admin Mode reaches children's own lists and reminders (older children and teens too) and the family's things, never another grown-up's own To-Do list or reminders. That holds for the console's admin login, AI agents' keys and Steward too.
- **Children's own lists are theirs:** other grown-ups no longer see or change a child's own To-Do list.
- **Younger children** see and tick off only the chores and routines given to them by name, unless an admin gives them that module in full.
- **Sender's voice:** a chat no longer has a voice of its own; every message is read in its sender's voice, in the app and on the TV. Voices chosen for chats before are kept, unused.
- **Steward's notes:** Steward reads and writes notes directly only where the person asking could in the app (not someone else's own list, and not the bills for children).
- **Bills in the app:** grown-ups open Bills from the Budget tile: tick a bill paid, add, change or delete one, with the month's total. The rest of Budget is still to come.

### ✅ 0.80.0: Admin Mode, a steadier picture frame, and a tidier bottom bar
- **Admin Mode** (app and console, To-Do): an admin's To-Do shows their own list and the shared ones, like anyone's; Admin Mode shows everyone's own lists too, each with whose it is. It's plain when it's on, turns off in one tap, and the server checks it on every request (refused for anyone who isn't an admin). Steward's reminders for someone else, or for everyone, are now an admin's to set.
- **Picture frame:** choose how long each photo stays (10 seconds to an hour, or any number of minutes). Coming back to Home, scrolling or turning the phone no longer swaps the photo: it stays for the rest of its turn.
- **Bottom bar** (Settings → Look): drag ☰ to put sections in order (tap it for Move up and Move down); "Show the bar on Home" says what it does; moving Steward to the other corner shows at once.
- **Voices:** plainer words in the app's settings (Speech on This Device, Your Messages' Voice, Steward's Voice). The TV reads a message from a phone in the sender's voice.
- **Pictures:** Routines is a checklist with a round arrow, To-Do a ticked box, and Meals a plate without the green middle, with shorter handles.
- **Console:** the home-screen layout preview can show a phone or tablet, upright or sideways.

### ✅ 0.79.0: To-Do, who deletes what, a Steward that asks, and Bills
- **To-Do** (Lists is renamed everywhere people see it): everyone with the app has a list of their own. A to-do can remind on **arriving at** a fence (📍) or on **leaving** it (🚪), and goes off the moment they get there (or are clearly past the edge), not after the two-minute stop. Fence reminders live in To-Do now; the older ones still work and are listed under Fences with Delete.
- **Deleting is for whoever added it, or an admin:** calendar events, lists, to-dos and their items, fence reminders and bills. Ticking and changing work as before. Things added before this have no creator, so only an admin can delete them.
- **Steward** understands near names for people and places ("mum", "Sammy", "the coop", a slip like "Jhon"), among those you can see. If two would fit it asks which, and it says what it took a near name as. Its reminders are To-Do items and Undo covers them. It says which list it saved to, and the error if something failed.
- **Chat:** no more doubled messages (console, app and retries); after three quick messages a chat goes quiet for ten minutes, then one summary; an emoji picker in the console.
- **Voices:** an admin chooses the voice each person's messages are read in; each person (children too) picks how Steward sounds to them.
- **Moving between sections:** swipe sideways on the header (the bar at the top) to go to the next or previous section, the Map included. The map's own dragging and the phone's Back gesture from the edges work as before. Below the header, sections without sideways scrolling of their own still swipe too.
- **Picture frame:** large Immich albums load a month at a time (newer Immich servers had shown an empty album); the TV's screen saver too.
- **Budget, first part:** Bills in the console (grown-ups only): what's due, overdue and paid this month, and the month's total, kept in Budget/Bills.md. The rest of Budget, and Bills in the app, are still to come.
- **Console:** the Settings calendar section no longer jumps while it's open.

### ✅ 0.78.0: Quieter fences, deductions, meeting and TV fixes

- **Steward is simpler:** just the lively pupil with a faint haze for depth. The bow tie and the glint are gone (a bow tie may come back later as an optional extra).
- **Fence arrivals wait:** "arrived" is only announced once someone has been inside a fence for two minutes without moving (slower than about 9 km/h), so driving past says nothing, and there's no arrive-then-leave pair. It's confirmed even if the phone stops sending updates while still.
- **Shops and fuel stations wait longer:** the "what did you get?" or fuel question only comes after a visit of at least five minutes from first getting there. A drive through the car park or a quick stop doesn't count.
- **Deductions:** the other side of rewards. Parents list habits to work on, each with a number of points ("Left toys out: 5"), and take them off beside a child's points on the Chores page. The child gets a note saying why; points never go below zero. Only parents can do this, as with changing points by hand.
- **Console:** the Lists page has the list maker on the left and the lists on the right; the Profiles list shows just names; the calendar no longer scrolls the page when it fits (its Add-an-event side scrolls on its own); the event popup's Delete is a clear button.
- **Meetings:** **Preview** instead of Start; Back and Next stay in one place at the top; job and choice rows line up with their remove buttons; Enter adds the next job or choice and puts the cursor in it; Jobs and Notes only show on slides that use them; Send jobs to Lists is at the end; Coming up covers the next two weeks.
- **TV:** only lists, chores and routines for everyone (untagged, Everyone, or the display) show; one person's own don't. The calendar's Today button can't be squeezed away (the date controls move to a second line if needed). Settings and other long lists keep the selected row clear of the screen's edges. The moon's seas are softer. Meeting slides have a smaller title, Jobs and Notes only where they belong, Send at the end, and Coming up scrolls with the remote.
- **Later (from the 0.72 testing notes):** drag-and-drop ordering with live previews (meetings, tiles, lists), meetings saved as named decks with a final review and "Apply changes & end meeting", stars for jobs in meetings, Enter-to-add across every list-like form, a full alignment audit, map follow mode for one person, steadier pin movement, deductions in the phone app.

### ✅ 0.77.0: Lively Steward everywhere

- Steward's face (the eye, brow and bow tie) now moves the same way everywhere: it looks around, blinks, glances toward where you tap, looks up while listening and circles while thinking.
- **Console:** the floating Steward button and the panel header use the animated face.
- **Family displays and kids' tablets:** a full circle instead of a peeking one, bigger on displays.
- **TV:** the side Steward button's eye follows the remote's focus, and the Steward screen shows a big face that listens and thinks along.

### ✅ 0.76.0: Pictures as icons

- Anyone (except younger children, whose parent sets it) can use a photo as their icon, in the app (Settings → You → Your Icon) or in the console (Family → a person → Picture). It's cropped to a circle and shown wherever their emoji or initial was: lists, chats, Home, the people list. Map pins keep the emoji or initial for now.

### ✅ 0.75.0: Steward's voices, chat voices

- Seven voices to choose from: warm, bright and mature (each female or male), and a British butler. Each has a short sample to hear first.
- Steward's voice is chosen per person (Settings → You in the app, or Family → a person in the console). It's also used for anything else read aloud to them that has no voice of its own.
- Each chat can have its own reading voice, set in the console's chat header; otherwise each sender's own voice is used.
- A plan for getting the apps to families: IzzyOnDroid, serving the apps from your own FamLogic, F-Droid and Google Play ([Distribution](https://github.com/Pretendgineering/FamLogic/blob/main/docs/Distribution.md)).

### ✅ 0.74.0: Swipe between sections, tile pop-ups

- App: swipe sideways to move between sections in the bottom bar's order; the bar's highlight follows the swipe, and a tap on a far section slides straight there.
- App: the bottom bar fades its sections as they slide under Steward's circle (and at the far edge), so it's clear the bar scrolls.
- App home: stretching a tile pushes the tiles after it out of the way as you go. Tapping the weather tile shows the week; tapping the today, who's home, countdown and note tiles opens a larger view. Tapping the picture frame shows the photo full size.
- App calendar: swipe sideways to move by days, weeks or months; the black bar under the day view is gone.
- App: the Add buttons sit lower, clear of Steward's circle, and Chitchat's button reads **New chat**.

### ✅ 0.73.0: Change list items, pin lists

- List items can be changed after they're made (words, who, day and fence) in the console and the app, instead of removing and adding them again.
- Each person can pin their own lists to the top, in the console and the app (not in easy view).
- Console home: moving and stretching tiles is smoother, a dropped tile settles at once, and the map keeps its rounded corners while arranging.

### ✅ 0.72.0: Nightly batch 001

- Calendar: deleting a repeating event asks which showings go: only this one, this and all after, or the whole series. Phones synced over CalDAV see the same.
- Invites can be accepted in a browser: a grown-up picks a username and password there.
- AI settings: Anonymization (was "show names"), a Stop button for the AI test, and All buttons for which model does what.
- Lists slide open and closed; fence reminders, the Meetings builder and Profiles no longer show stray code.
- Fences: a few at a time with Show all, a backup map service when the main one is busy, and clearer errors.
- TVs and wall displays no longer get chore points. People and pins quiet for 15 minutes go gray.
- Family display: rarely changed settings moved to Settings → Modules → Family display.
- App: Hold for SOS at full size, Steward's circle above the bottom bar, bow tie lapels, a highlight on the eye, and new tiles 2 wide.

### ✅ 0.71.0: Steward's new face

- Steward's eye is now a single dot. A straight brow line cuts across its top to blink, raise an eyebrow or frown while it thinks, and a light runs round it while it works on a request.
- A tiny bow tie, which swings when Steward starts and stops listening.
- The eye and bow tie are white on a dark button and dark on a light one, so they show in every theme.
- The speech bubble is readable in every theme (it was black text on dark gray in dark themes).

### ✅ 0.70.0: Steward on your ChatGPT plan

- Steward can use a ChatGPT Plus or Pro plan you already pay for, with no API key: AI Integration → Where Steward thinks → Your ChatGPT plan. Sign in, allow FamLogic, paste back the address your browser lands on, and pick a model. Requests count against the plan; Manage usage opens ChatGPT's settings.
- The README is up to date.

### ✅ 0.69.0: Steward gets an eye, a bug inbox, and calendar events you can open anywhere

- Steward on phones: the corner button is now a small round eye. It looks around idly and glances wherever you touch. Hold it to talk (it glows and pops up), let go to send (it bounces), and it pulses while it thinks. The answer comes up in a speech bubble from the button; tap the bubble or the button for the full chat.
- The eye stays in its corner even when the bottom bar slides away on Home. "Tap to move Steward to the left" (or right) replaces the switch.
- The phone's bottom bar takes every section you pick in Look and Feel, scrolling sideways when they don't all fit.
- Phone calendar: opens on 3 days. Week and work week keep 3-day-wide days and scroll sideways. Tap a day's name to open just that day, where you can add, view and change events.
- Console calendar: click any event in any view (list, month, the day list under the month, timelines) for a popup, and change or delete it there if you're allowed. Outside calendars and calendar settings moved into the Calendar shade under Settings → Modules.
- Settings → Reports and logs (admin only): an inbox of problem reports and ideas sent from the apps, with done and delete, and logs as Markdown to download or copy, with passwords and keys removed. The day log in the vault's .logs folder is written again (it had stopped).
- AI Integration (was AI & API): settings grouped into The basics, Models, Privacy, Check it and Outside agents, two columns on wide screens; the model dropdowns line up; the SearXNG Save button is the right height.
- Steward test: no more flicker. It shows what it's asking, how far along it is, then what worked, with failures first and Steward's reply. A model that keeps calling tools is stopped and asked for a plain answer instead of failing.
- The main admin is always a family member, so they can type in chats (or add themselves in one step if they aren't in the family list yet).
- Console Home: tiles shrink their lists and say "+N more" instead of scrolling inside the tile.
- Look: the page uses the empty space on the left. Suspicious Orange has its old joke back; And Chill no longer shows the children's text to adults.

### ✅ 0.68.0: Tiles that stay put, a calendar with hours, and routines that end

- Console Home: tiles stay exactly where you put them; dropping or stretching one over others pushes them aside, away from the side it came in from. Tap a tile for edge handles and a cross; the tile drawer flies up from the bottom; Reset to default. Each kind of person gets a tidy default, and the app's Arrange has Reset too.
- Calendar: a Day view everywhere, and the day, 3-day, work-week and week views are timelines with hours down the side. Double-click a day to open it; click a time to add an event there. The event builder folds away to the left. The list has a card per event and a small bin.
- Routines: days start switched off, an optional end time (no more routines stacking up), and steps are a list to go by: tick them if you like, and the ticks clear each time round.
- Profiles: no N/A boxes (anything left blank isn't listed), lists you add to one item at a time, and emergency contacts picked from family contacts marked as emergency contacts. Adults can't change other adults' profiles (non-user members aside).
- Chores and to-dos can remind someone when they arrive at a fence, each visit until done. Map reminders now go off once.
- Meetings: a Custom slide, slides that no longer vanish while you build, and the deck on the right.
- Hobbit mealtimes, a switch that only appears with the Hobbit Door colors (a little darker now).
- Read-aloud says "shhh" as a real shush.
- Chores from Home care can only be changed or switched off in Home care.
- "Who's where" is now Locations.

### ✅ 0.67.0: Tidy-up round

- The assistant is called Steward everywhere again.
- Chores get a broom icon and Routines a cycle icon; lists keep the checkbox.
- The left bar keeps Family, Devices and Settings fixed at the bottom, and its order slides live as you drag. Vehicle tabs can be reordered by dragging.
- Buttons center their text; American spelling throughout; "No events" wording.
- Signing in with the admin password now acts as the main admin's own family member, so chats are no longer view-only.
- Log out removed from the map page.

### ✅ 0.66.0: A TV you can use from the sofa
- **Tick things off on the TV:** select Routines, Chores or Lists on the board and press OK to open them full screen, then tick steps, chores and list items. A chore for one person is ticked for them; a shared one asks who did it. Other routines open from there too.
- **Calendar on the TV:** press OK on a day to open it, then on an event for where, who and its notes. It refreshes itself every half minute, so changes show without leaving.
- **The feed** shows the whole day, newest first (it was showing the earliest few).
- **Launcher polish:** one Assistant button (the round one, now the bow tie butler), each side button's name pops out beside it while selected, the selected button is never cut off, Settings and lists run to the bottom of the screen, and changing Fit to the screen keeps your place.
- **Hidden apps** are listed with their pictures; open one, show it again, or see its app info.
- **The sky:** the sun is furthest in at midday and gone at sunset; the moon comes up soon after, brightest around 11 at night, with stars, clearer seas and more glow.
- **Fixes:** holding OK on the screen saver for Assistant no longer leaks presses into apps; family updates only pop up while FamLogic is on screen (nothing stale later); an empty Meals screen says so; the home app wording matches Google TV.
- **Console on wide screens:** Family and Devices put the main list beside the smaller cards, and Settings sits in two columns.

### ✅ 0.65.0: Right times, the kids' layout builder and trash day
- **Times fixed:** the family has a time zone (Settings → Server → Time, taken from the first grown-up's browser), so events no longer show hours off or look unchanged after an edit on servers without `TZ`. **12 or 24 hour clock** for the whole family, or each device's own.
- **Kids' home screen layout:** Family → a child → **Home screen layout** opens a phone-sized board: drag tiles from the drawer, move them, resize with the edge bars, preview 2 or 3 across.
- **Family page:** themed ticks instead of tiny switches, the role sets the starting point (no separate preset to fall out of step), changes no longer jump the page, and "I'm already added as" closes setup instead of carrying on.
- **Profiles:** any field can be marked N/A per person (no allergies, no blood type...).
- **Trash day:** optional reminders to take the cans out the evening before and to bring them back in.
- **Smaller things:** Health is just "Health", the Chores icon is back in the console, a divider above Family, Devices and Settings, and younger children with view-only Meals see just the coming menu.

### ✅ 0.63.0: Old names scrubbed, and tiles that fit as they land
- **The last of the old names** (Assistant, Lists, Calendar, Meals and the rest) are gone from every message, label and guide people can read, in the app, console, server and wiki. (Folder names in the notes, like `Schedules/`, and internal code names stay, so nothing already saved breaks.)
- **Dragging a tile in the console's Home:** a dashed outline shows where it will land, and if it is too wide for the row it says how wide it will be; it only changes size when dropped, and only as much as it has to. The app already makes room for a tile as you drag it (the others flow around) and keeps resizing within the screen.

### ✅ 0.62.0: Which model for what
- **Per part of the assistant:** Settings → AI & API → **Which model for what** lets you keep some parts (Profiles, the family, Fences...) on a model on your own computer only, send others to the cloud only, or leave either. A request about a part set to "only local" never reaches the cloud, and if no model of that kind is set up the assistant says so. If a request touches two parts, local wins.

### ✅ 0.61.0: Names kept from the cloud
- **When the assistant uses a model in the cloud,** people's names go out as "Person 1", "Person 2" and turn back into names when the answer comes, like NAT for a network. The table is a note in your notes (`_FamLogic/Assistant names.md`): read it, rename an alias, or add a row for anything else to keep private (a street, a school) with the word to send instead. It's on by default; Settings → AI & API → **Names and the cloud** turns it off. Models on your own computer see real names, as before.

### ✅ 0.60.0: The assistant can search the web, and offers fences for appointments
- **Web search:** Settings → AI & API → **Web search**: give it the address of your own SearXNG server and the assistant can look things up (opening hours, a hotel, a fact). Only the words it searches for are sent, never names or addresses it was told not to include, and what comes back is treated as information, never as orders. With no address set, the assistant can't search and doesn't offer to. (SearXNG needs JSON output switched on.)
- **Fences for appointments:** add an event like "Dentist appointment (Sam)" in the console and, if the family has no fence for a dentist, it offers to make one.

### ✅ 0.59.1: The assistant's button in the bottom bar
- **A button that stays put:** for grown-ups the assistant's round button now sits in the bottom bar's corner, standing up a little over the bar's top edge like it's layered on top. It's a big circle (150 dp) with most of it off the corner of the screen, like the sun and moon on the TV: only the quarter that peeks out shows, over the bar's top edge, and the sections scroll sideways underneath it. On a tablet it sits at the bottom of the side bar.
- **Your side:** Settings → Look → Bottom Bar → **Assistant button on the left** moves it (it's on the right to begin with).
- **Page buttons** (Add an event and the like) rise above it when it's on the right. If the bar is slid away on Home, or there's no bar, the button floats in the same corner instead.

### ✅ 0.59.0: Plain names only, a calmer assistant button, and a tidier children's app
- **One set of names:** Map, Chat, Calendar, Lists, Chores, Routines, Meals, Family display, Health, Vehicles, Budget, Profiles, Meetings and Home care. The switch between plain and fancy names is gone from the app, the console and the server, and the guides use the plain names.
- **"Assistant", not "AI":** the family's helper is the Assistant wherever people meet it (its button, its chat, the TV, the guides). Settings still say AI where that's what is being set up.
- **Theme names by role:** grown-ups get And Chill and Suspicious Orange; children get Web-slinger and Safety Cone.
- **Long-press near the bottom of the home screen** no longer puts the tile away when the drawer slides up under your finger; dragging it down into the drawer still does.
- **Map:** the arrow showing which way someone is heading is bigger, in their color, with a white edge and a shadow.
- **Calendar:** choose whether weeks start on Monday or Sunday (Settings → Modules → Calendar); otherwise each device follows its own region.
- **Children's app:**
  - The sections run down the left side as plain circles round their pictures, every one of them in view, with the assistant at the bottom.
  - The map is a rounded card for every child.
  - No assistant conversation in Chat (the button in the side bar is how a child asks).
  - Children see and tick off routines they're tagged for, but can't make them.
  - Younger children see only chores given to them by name ("everyone" leaves them out), and only the 7 day calendar to begin with; parents can add the 3 day and month views per child in the console.

### 🔨 Still to do from the latest notes
- Younger children's settings: only the color choices (check there's nothing else left to reach).
- The console's assistant button is still bottom right (the app's moved left); the console's rail is on the left.

### 🔎 Module audit (December 2026)
Where each module stands, from the code as it is now:
- **Built:** Map, Chat, Calendar, To-Do, Chores, Routines, Meals (with what's in the pantry), Family display, Steward, Vehicles, Profiles (pets and contacts included), Meetings and Home care.
- **Started:** **Budget**: Bills, in the console only (grown-ups; Budget/Bills.md, monthly bills ticked paid each month, what's due soon and overdue, the month's total). Budget stays "coming soon" in the app until the rest arrives. Still to do: bills on the calendar and as reminders, Bills in the app and for Steward (it can already write the note), bills that aren't monthly, spending, debts, receipts and imports.
- **Placeholder only:** **Health** (walks, runs and rides, steps, food, health data): its notes' format is in the vault guide and Steward can keep them; nothing reads them yet. The cycle tracker and the high-accuracy mode are under Bigger builds.
- **Partly there:** Family display (Front Room, Control Deck round two, still to come); the app catching up with the console (Bigger builds 1); Steward's wardrobe (queued).
- **Not started:** Cameras, Trip planner, FamLogic Launcher, the child's tablet builder, and print-friendly pages beyond recipes and profiles.

### ✅ 0.58.0: Fences in groups, reminders for everyone, a bottom bar you choose
- **Fence groups:** give a fence a group (Shops, Fuel, Schools, Family, Work, or your own word in the console) and the lists group them. In the app, the fence editor and its More… page have chips; the console has a Group box.
- **Look around home:** Fences has a **Find shops, fuel stations and schools near home** button (console and app, grown-ups only). It asks OpenStreetMap, sending only the coordinates of Home, and lists named places within about 3 km; tick the ones you want and each becomes a fence, with shops and fuel stations set to ask the "just been shopping?" and "did you just fill up?" questions.
- **Fence reminders, everywhere:** remind yourself, one person or everyone in the group, when they arrive at or leave a fence, once or every time (not more than once in 30 minutes). Set them in the app (Settings → Fences), in the console (Fences), or tell Assistant ("remind everyone to bring the form when they get to school"). Grown-ups see everyone's and can take any away.
- **A bottom bar you choose:** Settings → Look → Bottom Bar: switch sections on or off (Home plus four more on a phone), put them in order, and say whether the bar stays on the Home screen (it does now, unless you slide it away).
- **A folder of your choice for the notes:** Settings → Server and backup → Notes vault: pick any folder inside the container (the default is `/data/vault`). Nothing is deleted: an existing vault there is used as it is, and an empty one can be filled with a copy of your notes. Needs a restart (about ten seconds). `VAULT_DIR` in the container's settings still wins.

### ✅ 0.57.0: A clearer Easy-viewing chat, and pins that glide
- **Easy-viewing chat:** the open chat has a thick bar down its edge and a bold name in the list, and the chat's own bar is in the theme's color. Your messages are on the right in the theme color; everyone else's are on the left in their own color, with their picture and name. Each bubble stays in its lane (the words wrap before they reach the far side), and the read-aloud button has its own column at the outer edge instead of sitting between bubbles.
- **Pins that move like people do:** a pin glides from one position to the next, a fix behind (about the time between two updates), instead of jumping. In the app and the console.
- **Quicker while driving:** a driving phone reports every 5 seconds (it was every minute), and the map looks again every 4 seconds while someone is driving. Being connected to Android Auto is one more hint that makes a moving phone count as driving sooner; it never decides on its own.

### ✅ 0.56.0: Settings shades, a butler, and a way to say what's wrong
- **Module settings shades:** in Settings → Modules, a module with settings of its own has a Settings button that opens a shade: the map's style and "soften in dark mode" (this browser), Calendar's outside calendars and phone sync, and Vehicles's units (moved off the Vehicles page).
- **Report a problem or send an idea:** Settings → Look in the console, and About in the app. It goes to the address built into the image (set `REPORT_TO` to change it), through the server's mail settings or straight to that address's mail server, is kept as a note in `reports/` either way, and the admin gets a notice. Only the words and versions are sent.
- **Assistant:** a small butler in silhouette in place of the sparkle; it can now **make a routine** (it had no way to, so it made a list); and its instructions say plainly what a chore, a routine, a list and an event are.
- **Vehicles:** an **RV, motorhome, trailer or boat** can be a vehicle. A trailer has no fuel or odometer, only services (and their reminders). Adding and changing a vehicle is one small form.
- **Feed filters** in the app: Places, Jobs or Safety, and one person at a time.
- **The AI model download** no longer makes Settings flicker: the bar moves in place.
- **The server's log** is a readable note a day in the vault's hidden `.logs` folder (the newest 14 are kept).

### 🔨 Up next: small and medium, in this order
0. **The local model's first-request failure:** the first prompt to the built-in model said it couldn't work and failed a tool check. Reproduce it (the Assistant test script on a fresh model download), read the logs, and fix.
3. **Assistant:**
8. **Fences, smarter:**
   - the app offering the same fence for an appointment (the console does).

### ⏳ Steward's wardrobe (queued, not started)

**First, small:** the bow tie wiggles while Steward talks (while an answer is read aloud, and while a reply bubble is rising), not only when it starts and stops listening.

**Cosmetics bought with points.** Steward's corner button can wear things, and family members spend their chore points on them in the rewards shop.
- **Slots:** one per spot, so they stack sensibly: head (hats), eye (over or around the dot), neck (in place of the bow tie), face (below the eye), extra (a little effect around the button), and finish (the button's own surface).
- **Whose Steward:** each person dresses their own Steward on their own devices (a child's propeller beanie doesn't show up on a parent's phone). The TV and family displays get a family outfit a grown-up picks.
- **Prices:** each item has a suggested price in points; grown-ups can change prices, hide items, or give one as a gift in the console. Seasonal items appear in their season; anything bought stays owned.
- **Design rules:** very minimal, flat shapes in the eye's ink color (white on a dark button, dark on a light one) with at most one accent color; drawn small enough to fit the visible quarter of the corner button; nothing that copies a real character, team or brand.
- **Life:** items react with Steward: a propeller spins while it thinks, a top hat lifts off for a moment when it greets you, a monocle pops when the brow goes up, a party hat bobs with the bounce.
- **Where:** a "Steward" shelf in the rewards list (app and console), a preview that shows Steward wearing the item before you buy, and an "Outfit" page to swap what's owned. Steward can mention new items now and then, never pushily.

**Ideas so far** (more to come; add freely):
- **Hats:** top hat, tiny top hat tilted, bowler, propeller beanie, party cone, chef's toque, wizard hat with stars, pirate tricorn, cowboy hat, sombrero, beret, newsboy cap, baseball cap (forward or backwards), bucket hat, beanie with pom-pom, ushanka, fez with tassel, crown, tiara, viking horns, knight's helmet with a plume, astronaut bubble, deerstalker, captain's cap, graduation cap, hard hat, firefighter's helmet, safari hat, straw boater, jester's cap with bells, halo, devil horns, cat ears, bunny ears, antennae with bobbles, a tiny sprout or flower growing out of the top, a mushroom cap, a little cloud that rains when it's sad, a birthday candle, a propeller on a stick, a lampshade
- **Eye:** monocle (with chain), round glasses, aviators, ski goggles, swim goggles, 3D glasses, an eyepatch, a jeweler's loupe, a magnifying glass that follows the dot, a heart-shaped lens, star-shaped sunglasses, night-vision goggles, a periscope
- **Neck (instead of the bow tie):** bow ties in colors and patterns (polka dot, plaid, stripes, rainbow), clip-on necktie, cravat, scarf, bandana, lei, medal on a ribbon, bell collar, sailor collar, cape that flutters, superhero-style plain cape, chain with a tiny pendant, lanyard with a name badge, stethoscope
- **Face:** handlebar mustache, pencil mustache, curly mustache, beard, freckles, rosy cheeks, a tiny smile line, a band-aid, a bubble-gum bubble that grows while it thinks, a pacifier (for the babies of the house)
- **Extras:** sparkles, a small orbiting moon, a ring like a planet, hearts that float up while it listens, musical notes while it talks, a thought cloud with dots while it thinks, snowflakes, autumn leaves, confetti when a chore gets done, a tiny bird that lands on top now and then, a butterfly, a firefly glow at night, a little lantern
- **Theme sets:** a small set that suits each color scheme. Hobbit Door: a long-stemmed pipe (with a little smoke ring now and then), a tall gray wizard hat, and a gold ring on a chain worn as a necklace.
- **Seasonal:** Santa hat, reindeer antlers, elf hat, snowman scarf, pumpkin hat, witch hat, bat wings, bunny ears with an egg, shamrock, heart glasses, fireworks, a graduation tassel in June, a sun hat and shades in summer, a turkey-feather headband, a birthday hat on each person's birthday (free)
- **Finish (the button itself):** brushed metal, wood grain, marble, galaxy with stars, frosted glass, polka dots, stripes, plaid, a gradient sunset, a planet surface, a tennis ball, a disco ball that glints, a gumball, a snow globe that shakes when you hold it

### ⏳ Bigger builds, after those
1. **The app catches up with the console,** with layouts made for phones (two panes only on tablets and landscape, where they help).
2. **FamLogic Launcher:** the TV app grows into one launcher for every kind of screen. First run asks what it is (TV, a counter or wall display, a phone, a tablet); the signed-in person decides easy or adult viewing; a better app drawer, a tile that opens another launcher (so launchers can sit on top of each other), and what's in the console to match. This reshapes every version of the app, so a short design (setup screens, how layering works, what changes in each app and the console) comes first, for approval before any building.
3. **Building a child's tablet home screen in the console,** with a small working picture of the tablet (tiles you drag, resize and set up), instead of editing a list.
4. **Health:** a private cycle tracker (shared with a spouse only if you choose), and a clear "high accuracy" mode for walks, runs and rides, always visible while on and easy to switch off to save battery.
5. **Trip planner:** vacations, road trips and day trips as an ordered agenda with optional times, hotel and rest-stop search along a route (through the same SearXNG), saved to Calendar, with packing lists in Lists.
6. **Budget (budget)**, then **Cameras (RTSP)**.
7. **Print-friendly pages, everywhere:** one clean paper look (the console's shared print helper, already used by recipes and profiles) for party invites with a QR code to RSVP, recipe cards, a car's details and service history for the glovebox, the home's details for a house-sitter (Wi-Fi, trash day, where the water shut-off is), a babysitter sheet (profiles, allergies, emergency contacts, bedtime routine), chore charts and routine charts for the fridge (with pictures for younger children), the week's meal plan with its shopping list, a meeting agenda, a month calendar, a pet-sitter sheet, and a contact sheet.

### ✅ 0.55.0: What's in the pantry, and reminders that follow you
- **What's in:** Meals keeps the family's stock by category (Fridge, Freezer, Cupboard, Fruit and veg and more), with when each thing came in and how many are left; − and + as you use and buy. Type a barcode number and **Look up** fills in the name, brand and health facts from Open Food Facts (a free, open database; only the number is sent): the Nutri-Score, how processed it is, and calories, sugar, salt, fat and protein. Each thing keeps what it cost and where, so you can see prices change. In the console and the app, and Assistant can check or add to it ("do we have rice?").
- **Fences that ask:** mark a fence as a shop or a fuel station. When you leave a shop, your phone asks "Just been shopping?" and opens what's in; leaving a fuel station asks "Did you just fill up?" and opens a fill-up in Vehicles. Only the person who left is asked.
- **The day's wrap-up:** an evening note for parents and grandparents at a time a parent picks (Family page): the chores done and still to do, tomorrow's first events, and whether tomorrow's dinner is planned.

### ✅ 0.54.1: Tiles that follow the same rules
- **Every tile, the same rules:** 1 x 1 is a button with its icon; wide and one row (2 x 1 and up) is its icon and its name, never cut off; one column and taller shows what fits a column (Chat as faces of your latest chats, chores and lists as single items); 2 x 2 and up is the full view. One-button tiles stay at 1 x 1 or 2 x 1.
- **Arranging:** hold any tile to start arranging, with that tile picked up and ready to drag (the Edit button is still there). A highlighted tile can be held and dragged too, not just resized.
- **No limit on tiles:** the home screen takes every tile there is (it stopped at 24 before). A tile the server doesn't know yet (a newer app on an older server) is left out instead of the whole layout being refused.

### ✅ 0.54.0: A cleaner chat, a meeting builder, the TV's sky, and a picture frame
- **Chat, cleaner:** times and dates stay out of the way: swipe a message sideways to see when it was sent, and a time marker shows after a quiet spell of an hour or more. Grown-ups get no microphones or speakers (they're part of Easy viewing now, with children's). Reading aloud is calmer and slower for everyone.
- **Talking, for children:** hold the talk button and let go, or tap it once to start and tap again to stop; either way the message sends when they're done.
- **Assistant** is a round orb in the theme's two colors, so it's never mistaken for a microphone or a page's own button.
- **Meetings's builder:** add sections with buttons (wins and thank-yous, coming up from the Calendar, jobs to hand out, a vote, a topic), fill them in by tapping, and move them around; no Markdown. Votes work on the TV, in the app and in the console.
- **The TV's sky:** a quarter sun creeps in from the bottom-left corner after sunrise, is fully in at midday and sinks away before sunset; after a gap, a quarter moon does the same through the night. Their light spreads slowly across the board, pale yellow by day and silver by night, following the real sunrise and sunset at home.
- **Picture frame tile:** a slow slideshow on the home screen. Each device picks its own photos: some from the phone, an Immich shared-album link, or the family album. Big Immich albums show their first photo quickly and load one photo at a time (a month of the album at a time); a link that stops working says so, with Try again, instead of "Loading…".

### ✅ 0.53.0: Vehicles, Routines you build, and a recipe book
- **Vehicles (vehicles):** a tab per vehicle with its fill-ups, economy (mpg, or L/100 km), fuel spend and services side by side. Log a fill-up in the console, the app, or by telling Assistant ("filled up the Sienna, 15 gallons, $56"). A service that comes round again (an oil change every 6 months) becomes a reminder in Chores. Units follow your region until a parent picks them. Each vehicle is a note in the vault's Vehicles folder.
- **Routines:** build a routine on the left (steps you can drag into order, with pictures), and keep them in the bank on the right: on a timetable, or saved for when you need them. Start any routine now for someone (or put it up on the TV), stop it, change it or delete it. Two routines can be on at once. Assistant starts them too, and a **Start a routine** home tile does it in two taps.
- **Meals's week:** a column a day and a row for each meal the family plans: choose from morning snack, breakfast, brunch, lunch, afternoon snack, dinner and midnight snack. Dishes can be picked from your recipes.
- **The recipe book:** your recipes on the left (search by name or ingredient, filter by tag), the one you picked on the right to read, change, print or put on the Shopping list. Methods are Markdown. Tag recipes your own way (Assistant adds tags when it saves one), lock one so only parents and whoever added it can change it, and print several at once, each on its own page.

### ✅ 0.52.0: Points, trades, and modules in two panes
- **Points** (stars are now called points). Children see a points card at the top of Chores: how many they have, the jobs they did this week, and how far to the next reward. Rewards can be for chosen children.
- **Trading chores:** a child offers one of their jobs to a brother or sister for some of their points. If the other says yes, the job is theirs (its next time, if it repeats), and the points move when it's done. It all shows in the family feed, and a parent can undo a trade in the console.
- **Assistant per child:** on for older children and off for younger ones to start (console → Family → open the child). Children can only do what they could with a tap; for anything bigger, Assistant asks a parent for them, and the parents get the request.
- **Chat:** your chats, and a **Watched** tab with your children's chats (console and app).
- **Console, in two panes:** Calendar (add an event on the left, the calendar on the right, outside calendars and phone sync behind a button), Chores (chores on the left; points, trades and rewards on the right), and Lists (shared lists and to-dos side by side, each saying what it's for, and who a list is for).
- **Everyone:** tagging an event, chore, list or reward has an Everyone choice (the whole family, family displays included), which greys out the rest. Family displays are no longer listed as people to tag.

### ✅ 0.51.0: Pictures, color, and a console that fits together
- **Picture icons** for every module and tile (Settings → Look and Feel → Picture icons): Chat is an envelope with a pencil, Chores a broom sweeping up dust, Home care a cosy house, and new pictures for Profiles, Vehicles, Health, Budget, Meetings, Family display, Assistant, pets, contacts and the glance tiles.
- **Themes you can see:** the whole background, cards and lines take a soft wash of the theme's color, in the app and the console. The SOS bar's tint follows the theme; its words, picture and alarm stay red.
- **Younger children:** everyone they share a group with is already in their chats (a chat is made with the first tap), no times or dates in chats unless a parent switches them on, plain labels (Map, Chat) to start with, and a rounded map.
- **Profiles holds the pets and the family's contacts** (Pets and Contacts are part of it now): a list on the left, the one you picked on the right, a quick pop-up to add one, and printing (one page each, or everyone).
- **Home care looks after more than one place:** a grandparent's flat, a cabin, a barn, each with its own upkeep. Add your own jobs, and change how often any job comes round.
- **The web console's Home** is a grid of tiles each person arranges (Arrange: drag, resize, add from the drawer, remove).
- **Family** has everything about people in one place: open someone to set what they can use (Access & Control is part of it now), invites, groups, the parent PIN, and paired displays listed apart from people. Displays are never on the map and never warn about location or battery.
- **Settings → Look** (for everyone): a theme picker like the app's, light or dark, plain labels, and the order of the bar on the left. Backups live only in Settings → Server and backup. The Settings icon is a gear.
- **The main admin is a family member:** at setup (or from Family) they make their own account and sign in with it; the admin password stays for recovery.

### ✅ 0.50.1: Home tiles that grow, and nine new ones
- **Every tile shows more as it grows:** Chores gets a column per person at 4 or 5 wide; Calendar a column a day at 3 or more wide; Routines shows every routine on now side by side; Meals shows today's meals, then the week; Profiles shows faces with allergy and medicine badges; Home care the next jobs and bin days; Meetings the next meeting's topics; Family display quiet time and the TV's last message.
- **New tiles:** Today (routines on now, chores due and what's on), Who's home, Weather (from Open-Meteo, free; only your home's position, rounded to about a kilometre, is sent), Clock, Countdown (birthdays and all-day events), Sticky note (one note the whole family shares), Feed, and the buttons Quick add (straight onto Shopping or your to-dos) and Quiet time (nap time on the TV in one tap).
- Tab names stay on one line, shrinking to fit.

### ✅ 0.50.0: Assistant on small computers, and Assistant's own button
- **A small prompt:** Assistant now sends about 900 tokens with each request instead of about 4,500, opening the skill it needs (chores, calendar, lists...) as it goes, the way Hermes Agent does. The fixed part never changes, so model servers keep it cached. Answers are quicker and cheaper everywhere, and small models on small computers become practical.
- **Built in:** Settings → AI checks this computer and offers small open models (Qwen3.5, Liquid LFM3, Phi-4 mini, Gemma 4) with download sizes, memory needs, licences and a guess at how quick each would be. Download one and Assistant runs it right here, with nothing else to set up.
- **Or a computer at home, or the cloud,** with a second model to hand over to when the first can't answer (it's down, too slow, or says a request is too much for it), never after it has changed something.
- **Test it:** real family requests, run on a made-up family and checked, with times. `scripts/assistant-bench.sh` compares models on a graphics card or a small CPU.
- **Outside agents:** Hermes, Claude Desktop or any MCP client can use the same skills with a key (MCP address and a Hermes skill in Settings → AI).
- **Assistant's button** sits in the corner of every screen (only when Assistant is set up), moving over beside a screen's own button, and above a chat's message box or the map's sheet. The Assistant tile is gone.
- **Home tiles** go up to 5 x 5, taller than wide too; one-button tiles are 1 x 1 (just the icon) or 2 x 1 (with its name); a corner handle resizes both ways at once.

### ✅ 0.49.0: Kids' polish, new names, and a Home of up to 5 across
- **For younger children:** picture icons everywhere (Calendar, Lists, Routines and Meals have theirs now); no settings at all, just a color button with each theme as a bar in its own color (a parent still gets in the secret way); the family feed beside Home only if a parent switches it on (console → Access); bigger faces in Chat, and on tablets the camera sits beside the talk bar, matching it.
- **New names:** Who's Who is now **Profiles**, Outings is **Health**, and Garage is **Vehicles** (plain label: Vehicles). The themes And Chill and Suspicious Orange are now **Spider-Man** and **Safety Cone**.
- **Home, 2 to 5 tiles across** (Look and Feel → Home Screen). Narrow tiles show just their icon, as shortcuts. One-button tiles (SOS, Check in, Pickup, Nudges, the TV, Profiles, Home care, chat shortcuts) stay at most one row tall and two wide. **Nudges** (pick the nudge, then who) and **Pickup** (pick who) work now. Tile names stay on one line, and the map has rounded corners like every other tile.
- **The TV tile** asks which display first when there's more than one; quiet time and messages can go to one display or all of them.
- **Displays are known by name:** pairing a display with a name that's already listed takes over that listing (the old pairing is signed out), and a display that's signed out is gone from the list.

### ✅ 0.48.0: The TV's screen saver
- **Screen saver:** after the TV sits idle, a family clock (drifting, with what's next and who's home), the family photo album (drag photos or a folder onto the console), a photo link (an Immich shared album, a photo feed, a webcam), calm themes (gradient, starry sky, the season), or a mix. Any button wakes it; hold OK to ask Assistant.
- **Family updates** pop up in a corner as they happen, over the screen saver and (if you like) the home screen.
- Tidier TV: no empty launcher tiles, apps on the launcher aren't repeated in Apps, Settings in popups (Quick Access Modules, Hidden apps, Remote buttons, Screen saver), and no more hopping in the app grid.

### ✅ 0.47.0: Meetings, family meetings
- **Meetings:** a parent writes a short agenda (or asks Assistant to), and the family clicks through it together on the TV, a tablet or the console: hand out jobs or ask for volunteers, keep notes, then send the jobs to the Lists. Each meeting is a note in the vault's Meetings/ folder, so it's the minutes too.
- On the TV, the side buttons share the height, so more of them fit.

### ✅ 0.46.0: Calendar views, routine pictures, and a roomier TV
- **Calendar views** in the app, the console and on the TV: 3 days, the work week, the week and the month, each event in its person's (or outside calendar's) color.
- **Routine pictures:** each step gets a picture (🪥 Brush teeth, 🎒 Pack school bag), or one you choose by starting the step with an emoji.
- **On the TV:** the map lists everyone to zoom to; the feed fills the screen and opens where things happened; hide apps from the drawer; change a tile's picture from the TV's files; a little more fits on screen; the launcher stays centered; a clearer selection.

### ✅ 0.45.1: Clearer on the TV
- Assistant has its own round button at the bottom right; the selection eases from button to button and is easy to see everywhere (it fills with the accent); the app drawer starts on the first app.
- The Lists tile says "3 to do" or "3 left" instead of "3 to get"; the talk bar says "Hold to talk", and "let go to type it" where it types rather than sends.

### ✅ 0.45.0: The TV as a launcher
- **Apps:** every app on the TV in one drawer; press and hold OK on an app to add it to the launcher, move it, see its App info or uninstall it.
- **Home and the remote:** an optional accessibility helper lets FamLogic take over from Google TV's own home screen, start when the TV turns on, and give remote buttons new jobs.
- **Fits every TV:** the screen stretches to fit any resolution or display size, with a setting for TVs that cut off the edges.
- **Messages** rise in with a soft chime, and can be read aloud; a wide FamLogic banner for the TV's app row; displays are named by their own name in the console.

### 💡 Further out
- **Budget (budget):** bills on the calendar, spending, groceries and paying off debt (see Future modules).
- **Cameras (RTSP):** the family's cameras (doorbell, nursery, driveway) on the TV and in the app; a camera's view popping up on the TV when the doorbell rings.

### 💡 Future modules (switch-on placeholders since 0.39.0: Health and Budget (Vehicles arrived in 0.53.0); Assistant keeps their notes until each is built. Pets and Contacts became part of Profiles in 0.51.0)
Every one is a module the family can switch off, like the rest, and keeps its data as Markdown in the vault, printable or exportable where it helps.
- **Health (grown from walks and runs):** family walks and each person's runs or bike rides (route, distance, time, pace), shared to the feed if you like. Then:
  - **Steps** from the phone and the Pebble, shown anywhere someone wants them (Home, a tile, the watch, the family display), or nowhere.
  - **Meals and macros:** log what you ate by talking to Assistant, by picking a Meals recipe (its nutrition worked out once from the ingredients), or from a grocery receipt; calories, protein, carbs, fat and any goals you set. Ties into groceries (what's in the house), the meal plan and the budget.
  - **Health data:** from Android's Health Connect and the Pebble's health service: sleep, heart rate, weight, water, medication taken, mood, cycle, or anything else a person wants to track, as dated notes they own.
  - **Scheduling:** workouts, walks and meal times on the calendar and in routines.
  - Every part, and every metric, is switched on or off per person; nothing is tracked unless someone chose it. Graphs and trends over any period; everything exportable.
- **Vehicles (Vehicles):** each vehicle as a note. Fuel log by talking to Assistant ("I just filled up the Sienna, 15 gallons, 56 dollars" → a fuel entry with miles, cost and price per gallon), with graphs and averages over time (mpg, cost per mile, monthly spend); oil changes and maintenance as reminders on the calendar by date or mileage; registration and insurance renewals. Later: OBD-II (a Bluetooth adapter through the phone) for mileage and fault codes.
- **Budget:** fixed recurring expenses, flexible variable spending, and debt payoff (snowball, avalanche, custom) with payoff calculators and interest; Assistant can help build a budget from what you tell it. Imports transactions from SimpleFIN, or a bank statement uploaded by hand (CSV/PDF, OCR when needed), then sorted into categories. Ties into groceries, cars and bills. Needs a lot of honing.
- **Bills on the calendar:** each bill's due day and amount shows in its own lane of the Calendar, so you see what's going out (and coming in) and when.
- **Grocery spending:** what you bought and what it cost, by rambling to Assistant or (better) a photo of the receipt read by OCR. Feeds the budget, a rough food inventory, price tracking over time, and meal planning.
- **Trash and recycling day:** set the day(s) once; it shows on the calendar and can become a chore for someone.
- **Pets:** each pet as a note: feeding and walking schedules (as routines or chores), medications, vet visits and vaccinations as reminders; prints as one page for a sitter.
- **Profiles (everyone):** allergies, medications, sleep and nap schedule, likes and dislikes (foods, activities), sizes, birthday, doctor, parents' names and phone numbers, emergency contacts. Prints as a one-page sheet for babysitters and grandparents.
- **Home (owners and renters):** recurring upkeep like air filters, smoke alarm batteries, gutters, HVAC service, water heater flush, with sensible defaults to pick from, as calendar reminders and chores; warranties and manuals linked.
- **Contacts:** the family's address book as Markdown, two-way with phones through CardDAV (like Calendar's CalDAV); linked to profiles, pets (the vet), cars (the mechanic) and the home (the plumber).

### ⏳ Later and parked
- **Voice, beyond chat:** the Pebble (hold to talk), the TV and Control Deck, read-aloud with quiet hours.
- **Devices page** in the console (several devices per person, last seen, Revoke); pairing displays with a code.
- **Pebble App Store listing**, and **F-Droid / IzzyOnDroid** for the app; a shareable invite message with a download link once the app is in a store.
- **Profile pictures** (emoji icons stay as the fallback).
- **Home Assistant** integration (presence, chores done, a dashboard).

### 🧊 Tabled (bottom of the list until further notice)
- **iPhone app:** notes below.

#### iPhone: how feasible?
Possible, with real limits. The server and its API already work for any client, so an iPhone app is "only" a second app (SwiftUI, or Kotlin Multiplatform sharing the app's logic). The hard parts are Apple's rules, not the code:
- **Background location** works (significant-change and region monitoring, plus fences via iOS geofences), but iOS decides when the app runs; updates are less regular than Android's always-on service.
- **Instant alerts** need Apple's push service (APNs). FamLogic avoids Google push on Android with its own always-on connection; iOS doesn't allow that, so the server would need to send pushes through Apple, which needs an Apple developer account ($99/year) and the server reaching Apple's servers.
- **Distribution:** the App Store (review, the developer account), or TestFlight for a family. No sideloading like an APK.
- **Pebble** works on iPhone (the new Pebble app supports iOS), so the watch could follow.

A sensible first step would be a smaller iPhone app (map, chat, SOS, check-in, push alerts), after the core three are polished on Android.

## History: location sharing (the Map module)

Location sharing came first; these versions built it:

1. ✅ **0.2.0:** alerts delivered with location replies; low-battery alerts.
2. ✅ **0.4.0:** accounts: sign back in with a username and password.
3. ✅ **0.5.0:** instant alerts over an always-on connection (no Google push), SOS and check-in.
4. ✅ **0.6.0:** circles (called Groups) and QR code invites.
5. ✅ **0.7.0:** places/geofences (called Fences) with arrive/leave alerts; opt-in trails.
6. ✅ **0.8.0:** address search, opt-in Wi-Fi positioning (beaconDB), Settings pages, purple Material You look, Hold for SOS bar.
7. ✅ **0.9.0:** per-person/group/fence alert switches, emoji icons, phone health, "phone went quiet" alerts, backups, fence alert hours, battery saver.
8. ✅ **0.10.0:** trips (journeys between stops) with names, speeds, routes and optional alerts; color and emoji picker; keyless map styles.
9. ✅ **0.11.0:** driving detection from GPS speed.
10. ✅ **0.12.0:** Pebble watchapp and Family watchface, timeline pins, fall detection and heart rate (opt-in), Index 01 ring webhooks, SOS "seen" receipts, place reminders. See [Pebble](Pebble.md).
11. ✅ **0.13.0:** two builds: FOSS and the Google edition (fused location, activity recognition).
12. ✅ **0.14.0:** Pebble round two: watchface grid, hold-Select SOS, radar and street maps on the watch, nudges, watch themes.

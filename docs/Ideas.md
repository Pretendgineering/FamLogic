# FamLogic ideas backlog

Ideas for improving FamLogic, gathered before the v1.0 build starts. **An idea is not approved while its status is `proposed`.** The owner accepts, changes or drops each idea. An accepted idea moves into [the specification](FamLogic-Rebuild.md): into a workspace's Features or Functions for v1.0, or into [§14 After v1.0](FamLogic-Rebuild.md#after-v1) for later. Then its line here is marked with where it went.

**How ideas are reviewed** (owner's choice, 13 December 2026): the Hermes project manager does the first pass, once it's running.

1. Hermes reads each `proposed` idea against the spec and adds a suggestion: **fits v1.0**, **later** or **doesn't fit**, with a one-line reason, and flags ideas that need a decision first.
2. The suggestions arrive as one pull request to this file. Its description lists every idea suggested for v1.0, since each adds work to v1.0, and the clear "later" and "doesn't fit" ones in short groups.
3. The close calls become owner questions, presented to Taylor one at a time.
4. Merging the pull request accepts the suggestions it lists. Ideas accepted for v1.0 or later then move into the spec through ordinary pull requests, and their lines here are marked with where they went.

**Status values:** `proposed` (not reviewed) · `v1.0` (accepted into the spec) · `later` (accepted for after v1.0) · `dropped` (with a reason).

**Owner review, 13 December 2026:** Taylor decided every idea from IDEA-001 to IDEA-403, and the outcomes are now in the spec ([§13 Ideas backlog review](FamLogic-Rebuild.md#ideas-review)). Each line's status links to where the idea went. `v1.0 (already required)` means the spec already covered it; a split idea names its v1.0 part and its later part. Ideas added from now on start as `proposed`.

**Adding an idea:** give it the next free number in its area, one or two plain sentences, and why it would help. Agents add ideas here, never straight into the spec. Owner notes inside the spec's workspaces stay the owner's own.

Ideas the prototype's roadmap already held are in [spec §11.4](FamLogic-Rebuild.md#roadmap-ideas) and aren't repeated here.

## Contents

[Everyday use](#everyday-use) · [Home and tiles](#home-and-tiles) · [Map, places and safety](#map-places-and-safety) · [Chat, Feed and Bulletin Board](#chat-feed-and-bulletin-board) · [Calendar and trips](#calendar-and-trips) · [Tasks, chores, routines and rewards](#tasks-chores-routines-and-rewards) · [Meals, recipes and pantry](#meals-recipes-and-pantry) · [Profiles, pets and contacts](#profiles-pets-and-contacts) · [Health](#health) · [Budget and bills](#budget-and-bills) · [Maintenance and vehicles](#maintenance-and-vehicles) · [Tools](#tools) · [Family display, media and Launcher](#family-display-media-and-launcher) · [Steward and voice](#steward-and-voice) · [Watch and wearables](#watch-and-wearables) · [In the car](#in-the-car) · [Groups, accounts and privacy](#groups-accounts-and-privacy) · [Server and operations](#server-and-operations) · [Integrations](#integrations) · [Accessibility and inclusion](#accessibility-and-inclusion) · [Building FamLogic](#building-famlogic)

## Everyday use

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-001 | **Today view:** one screen per person with what's due now, the next event, who's on their way to them and anything waiting on their answer. | Answers "what do I need to do?" without opening five modules. | v1.0 · [Home, 06D](FamLogic-Rebuild.md#d-06d) |
| IDEA-002 | **Universal quick add:** one button that takes plain words ("dentist Tuesday 3pm for Sam", "milk", "Sam bins every Sunday") and files it in the right module, showing what it understood before saving. Works without Steward, with simple rules. | Fastest way to capture things; useful even with AI off. | v1.0 · [Quick Add](FamLogic-Rebuild.md#xc-quickadd) |
| IDEA-003 | **Search everything** the person may see, across modules and groups, with results labelled by module and group. | Finding "that recipe" or "the plumber's number" quickly. | v1.0 · [Universal Search](FamLogic-Rebuild.md#xc-search) |
| IDEA-004 | **Undo bar** after any change ("Ticked Bins out · Undo"), for a few seconds. | Mis-taps on phones and TVs. | v1.0 · [Undo](FamLogic-Rebuild.md#xc-undo) |
| IDEA-005 | **Snooze** for reminders and to-dos: later today, tonight, tomorrow, when I get home. | Reminders that arrive at the wrong moment get dismissed and forgotten. | v1.0 · [Snooze](FamLogic-Rebuild.md#xc-snooze) |
| IDEA-006 | **Away mode / vacation mode** per person or group: pauses chores and routines, holds non-urgent notifications and shows "away until…" to others. | Holidays shouldn't produce a wall of missed chores. | v1.0 · [Day Profiles](FamLogic-Rebuild.md#xc-dayprofiles) |
| IDEA-007 | **School-day and no-school-day calendars** that routines, chores and check-in windows can follow (term dates from an outside calendar, plus manual days off). | "Weekdays" is wrong on holidays and for homeschooling. | v1.0 · [Day Profiles](FamLogic-Rebuild.md#xc-dayprofiles) |
| IDEA-008 | **Shared custody schedule:** which home each child is at on which days, so routines, chores, check-ins and Home tiles follow the child. | The prototype's principle "every kind of family" names shared custody. | v1.0 · [Day Profiles](FamLogic-Rebuild.md#xc-dayprofiles) |
| IDEA-009 | **Weekly review:** a short Sunday summary for grown-ups: the week ahead, overdue bills, upkeep coming up, chores nobody did. | A habit that keeps the household's system tidy. | v1.0 (already required) · [Steward](FamLogic-Rebuild.md#area-steward) |
| IDEA-010 | **Daily digest notification** instead of many small ones, at a chosen time, per person. | Fewer interruptions. | v1.0 · [03J](FamLogic-Rebuild.md#d-03j) |
| IDEA-011 | **Share sheet target:** share a link, photo, address or text from any Android app into FamLogic (to a list, chat, recipe, Bulletin Board, place). | Captures things where they're found. | v1.0 · [Android](FamLogic-Rebuild.md#xc-android) |
| IDEA-012 | **Home-screen widgets** on Android for the person's own phone: next event, my chores, a list, who's home. | Glanceable without opening the app. | v1.0 · [Android](FamLogic-Rebuild.md#xc-android) |
| IDEA-013 | **Quick Settings tiles** on Android: check in, pause sharing, start a routine, SOS (with its safeguards). | One swipe from anywhere. | v1.0 · [Android](FamLogic-Rebuild.md#xc-android) |
| IDEA-014 | **Offline banner that says what still works** ("You're offline: ticks and new items will sync"). | Trust in offline use ([04D](FamLogic-Rebuild.md#d-04d)). | v1.0 · [04D](FamLogic-Rebuild.md#d-04d) |

## Home and tiles

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-020 | **Tile gallery with live previews** of each tile at each size before placing it. | Tiles change a lot between 1×1 and 3×3. | v1.0 · [Home](FamLogic-Rebuild.md#area-home) |
| IDEA-021 | **Pages on Home** (swipe between "Today", "House", "Kids"), each its own grid. | Big households outgrow one grid. | v1.0 · [Home](FamLogic-Rebuild.md#area-home) |
| IDEA-022 | **Time-of-day Home:** a different page shows first in the morning, after school and in the evening. | The right things at the right time. | v1.0 · [Home](FamLogic-Rebuild.md#area-home) |
| IDEA-023 | **Layout sharing:** send your Home layout to someone else as a starting point, or save it as a group template ([06D](FamLogic-Rebuild.md#d-06d)). | Saves setting up every phone by hand. | v1.0 · [Home](FamLogic-Rebuild.md#area-home) |
| IDEA-024 | **Tile badges** that show only what needs action (a red dot only for overdue or waiting on you). | Calm screen; attention where it's needed. | v1.0 · [Home](FamLogic-Rebuild.md#area-home) |
| IDEA-025 | **Note tile:** a free-text sticky note on your own Home, private or shared. | The fridge note, personally. | v1.0 · [Bulletin Board](FamLogic-Rebuild.md#area-board) |
| IDEA-026 | **Countdown tile** for several events at once (birthday, holiday, last day of school). | Children love countdowns. | v1.0 · [Calendar](FamLogic-Rebuild.md#area-cal) |
| IDEA-027 | **Contact tile:** one-tap call or message a chosen person, with their photo. | Grandparents and young children. | v1.0 · [Contacts](FamLogic-Rebuild.md#area-contacts) |

## Map, places and safety

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-040 | **ETA sharing:** "Share my arrival time with Mum" for one trip, ending on arrival. | Live location without permanent tracking ([06F](FamLogic-Rebuild.md#d-06f)). | v1.0 · [Map, journeys](FamLogic-Rebuild.md#journeys) |
| IDEA-041 | **Arrival prediction** for the person you're picking up: "Dad is about 8 minutes away", from the ride and road speed, without a commercial routing service (self-hosted OSRM or GraphHopper optional). | The prototype shows distance only. | v1.0 · [Map, journeys](FamLogic-Rebuild.md#journeys) |
| IDEA-042 | **"I'm leaving now"** one-tap that tells chosen people and starts a temporary ETA share. | Common family message, made instant. | v1.0 · [Map, journeys](FamLogic-Rebuild.md#journeys) |
| IDEA-043 | **Battery-aware sharing:** less frequent updates when the battery is low, and a "low battery" note to people you share with. | Phones that die look like silence. | v1.0 · [Map](FamLogic-Rebuild.md#area-map) |
| IDEA-044 | **Place hours** ("School 08:00–15:30") so arrivals outside them don't alert. | Fewer pointless alerts. | v1.0 (already required) · [Places](FamLogic-Rebuild.md#area-fences) |
| IDEA-045 | **Crash and fall detection** where the phone supports it, as an SOS with a cancel countdown. | Strong safety feature; must be opt-in and careful about false alarms. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-046 | **SOS practice mode** that walks the family through an SOS without alerting anyone. | People should know what happens before it matters. | v1.0 (already required) · [Safety](FamLogic-Rebuild.md#area-safety) |
| IDEA-047 | **Emergency card** on the lock screen: allergies, medicines and emergency contacts from the profile, chosen by the person or guardian. | First responders and babysitters. | v1.0 (already required) · [Safety](FamLogic-Rebuild.md#area-safety) |
| IDEA-048 | **Safe-walk:** someone watches your walk home live until you arrive, then it stops. | Teenagers and night walks. | v1.0 · [Safety](FamLogic-Rebuild.md#area-safety) |
| IDEA-049 | **Location precision per place:** show "at School" instead of a dot while inside a place, for people with approximate access. | Useful without exposing exact position. | v1.0 · [Map, privacy zones](FamLogic-Rebuild.md#privacy-zones) |
| IDEA-050 | **Offline maps** for the home area, downloaded from OpenStreetMap tiles, for poor signal. | Rural families and travel. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-051 | **Weather on the map**: radar layer from a free source, where available. | Useful on trips and pickups. | v1.0, radar later · [Weather Alerts](FamLogic-Rebuild.md#area-weather) · [§14](FamLogic-Rebuild.md#later-ideas) |

## Chat, Feed and Bulletin Board

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-060 | **Turn a message into a task, event or list item** with a long-press, linked back to the message. | Chat is where plans are made. | v1.0 · [Chat](FamLogic-Rebuild.md#area-chat) |
| IDEA-061 | **Polls in chat** ("Pizza or tacos?") that close at a time. | Quick family decisions. | v1.0 · [Shared polls](FamLogic-Rebuild.md#xc-polls) |
| IDEA-062 | **Scheduled messages** ("send at 7am"). | Reminders to others without waking them. | v1.0 · [Chat, 06J](FamLogic-Rebuild.md#d-06j) |
| IDEA-063 | **Message translation** on the server, for families with several languages. Local only, through Steward's local model. | Grandparents in another language. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-064 | **Voice message transcripts** shown under the clip (server speech to text). | Read when you can't listen. | v1.0 · [Chat](FamLogic-Rebuild.md#area-chat) |
| IDEA-065 | **Pinned messages** per chat. | The wifi password, the gate code. | v1.0 · [Chat, 06J](FamLogic-Rebuild.md#d-06j) |
| IDEA-066 | **Photo albums from chat:** photos sent in a chat can be added to a shared album for the picture frame. | Family photos end up on the TV without extra steps. | v1.0 · [Picture frame and media, 06AY](FamLogic-Rebuild.md#d-06ay) |
| IDEA-067 | **Kudos posts** in the Feed: thank someone for something, optionally with stars from a parent. | Positive culture, not only chores. | v1.0 · [Family Feed](FamLogic-Rebuild.md#area-feed) |
| IDEA-068 | **"On this day"** memories in the Feed from posts and photos, opt-in ([06N](FamLogic-Rebuild.md#d-06n) Memories). | Shared history. | v1.0 (already required) · [Family Feed, 06N](FamLogic-Rebuild.md#d-06n) |
| IDEA-069 | **Board post expiry by event:** a notice ends when its linked event ends. | Notices don't go stale. | v1.0 · [Bulletin Board, 06O](FamLogic-Rebuild.md#d-06o) |
| IDEA-070 | **Read receipts on Board notices** for important ones ("3 of 5 have seen this"). | Know the message landed. | v1.0 · [Announcement & Acknowledgment](FamLogic-Rebuild.md#announcements) |

## Calendar and trips

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-080 | **Leave-by reminders** from travel time to the event's place. | "Dentist at 3" really means "leave at 2:35". | v1.0 · [Calendar, 06Q](FamLogic-Rebuild.md#d-06q) |
| IDEA-081 | **Who's driving** on an event: assign a driver, who gets the leave-by reminder and a ride is offered to the passengers. | Activity runs are the core family logistics problem. | v1.0 · [Calendar, 06Q](FamLogic-Rebuild.md#d-06q) |
| IDEA-082 | **Carpool rotation** with other families (people outside FamLogic get an `.ics` and a guest page). | Shared school runs. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-083 | **Packing list from event type** (swim, football, sleepover), attached when the event is created. | Pairs with checklist templates ([06V](FamLogic-Rebuild.md#d-06v)). | v1.0 · [Checklists](FamLogic-Rebuild.md#area-check) |
| IDEA-084 | **Birthday and anniversary calendar** made from profiles, with a reminder a week before. | Never forget. | v1.0 · [Calendar](FamLogic-Rebuild.md#area-cal) |
| IDEA-085 | **Conflict hints:** "Sam has football and Mia has swimming at the same time; both need a driver." | Plans with clashes are caught early. | v1.0 · [Calendar, 06Q](FamLogic-Rebuild.md#d-06q) |
| IDEA-086 | **Trip budget and shared expenses** inside a Trip Planner trip, linked to Budget. | Holidays are expensive and shared. | v1.0 (already required) · [Trip Planner](FamLogic-Rebuild.md#area-travel) |
| IDEA-087 | **Trip day pages** for the display: today's plan, weather at the destination, the next stop. | Useful on the road and on the TV in a holiday rental. | v1.0 · [Family Display, 06AX](FamLogic-Rebuild.md#d-06ax) |
| IDEA-088 | **Travel documents** attached to a trip (tickets, bookings), private by default. | Everything in one place. | v1.0 (already required) · [Trip Planner](FamLogic-Rebuild.md#area-travel) |

## Tasks, chores, routines and rewards

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-100 | **Photo proof** for a chore ("show me the tidy room"), optional per chore, reviewed by a parent. | Verified completion ([06Y](FamLogic-Rebuild.md#d-06y)). | v1.0 (already required) · [Chores](FamLogic-Rebuild.md#area-chores) |
| IDEA-101 | **Chore difficulty and fairness view:** stars or minutes per person per week, so parents see whether work is shared fairly. | Fair rotation, visible. | v1.0 · [Chores, 06W](FamLogic-Rebuild.md#d-06w) |
| IDEA-102 | **Chore marketplace:** open chores with a bonus for picking them up, claimed first come first served. | Extends Open mode ([06W](FamLogic-Rebuild.md#d-06w)). | v1.0 · [Chores, 06W](FamLogic-Rebuild.md#d-06w) |
| IDEA-103 | **Streaks and gentle goals** for routines ("5 mornings in a row"), with no penalty for breaking them. | Motivation without punishment. | v1.0 · [Progress Tracker, 06AL](FamLogic-Rebuild.md#d-06al) |
| IDEA-104 | **Savings goals for stars** (save toward a big reward, with a progress bar). | Teaches saving. | v1.0 · [Rewards, 06Y](FamLogic-Rebuild.md#d-06y) |
| IDEA-105 | **Allowance:** stars convert to money at a parent-set rate, recorded in the child's personal budget. | Links chores to money skills. Check against Budget privacy. | v1.0 · [Budget, 06AU](FamLogic-Rebuild.md#d-06au) |
| IDEA-106 | **Routine timer mode** for young children: each step has a time and a visual countdown (pairs with Timelines). | Mornings run on time. | v1.0 · [Guided routines](FamLogic-Rebuild.md#guided-routines) |
| IDEA-107 | **"Done for today"** celebration screen when a child finishes their routine or chores. | Small reward moments. | v1.0 · [Routines, 06X](FamLogic-Rebuild.md#d-06x) |
| IDEA-108 | **Task dependencies:** "Hang washing" appears only once "Run washing machine" is done. | Real household sequences. | v1.0 · [Single Tasks, 06U](FamLogic-Rebuild.md#d-06u) |
| IDEA-109 | **Recurring checklist resets** on a schedule (weekly cleaning list resets every Saturday). | Reuse without effort. | v1.0 · [Checklists, 06V](FamLogic-Rebuild.md#d-06v) |
| IDEA-110 | **Grown-up chores** shown with the same weight as children's, so the system isn't only for kids. | Fairness and buy-in. | v1.0 (already required) · [Chores](FamLogic-Rebuild.md#area-chores) |
| IDEA-111 | **Seasonal chores** that only exist part of the year (gutters in autumn, mowing in summer). | Less noise off-season. | v1.0 · [Chores, 06W](FamLogic-Rebuild.md#d-06w) |
| IDEA-112 | **Work-day board.** A kanban board is a set of columns on a shared screen, with a card for each piece of work. A card starts in a column such as To do, moves to Doing while someone works on it, and ends in Done. Everyone sees at a glance what is waiting, what is under way and what is finished. For a family work day or a weekend project day (clearing the garage, painting a room) the board would hold the day's jobs: each card has a title, a person, an optional picture or note, and optional links to existing tasks, chores or checklists. Cards move between columns by grab-and-drag, with a menu alternative. The family can rename or add columns. Requested by the owner on 16 December 2026. **Still to flesh out before it is decided:** whether a board is its own workspace or a view of Tasks; whether finishing a card completes a linked task or earns stars; whether there is a limit on cards in Doing; whether a board is for one day or can be reused; who may move other people's cards; whether it appears as a Home tile; and what it looks like on a phone, a TV and the Pebble. | One shared view of who is doing what on a project day, instead of a long task list. | later · [§14](FamLogic-Rebuild.md#later-ideas) |

## Meals, recipes and pantry

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-120 | **Recipe import from a web page** (schema.org Recipe data), with the page's text treated as data, never instructions. | The way most recipes arrive. | v1.0 · [Recipes, 06AC](FamLogic-Rebuild.md#d-06ac) |
| IDEA-121 | **Cooking mode:** big text, screen stays on, step by step, timers per step, hands-free "next" by voice. | Kitchen tablets and displays. | v1.0 · [Recipes, 06AC](FamLogic-Rebuild.md#d-06ac) |
| IDEA-122 | **Recipe scaling and unit conversion** (servings, metric and US units). | Basic, often missing. | v1.0 · [Recipes, 06AC](FamLogic-Rebuild.md#d-06ac) |
| IDEA-123 | **"What can I make?"** from what's in the pantry. | Uses up food. | v1.0 · [Pantry, 06AD](FamLogic-Rebuild.md#d-06ad) |
| IDEA-124 | **Meal rotation suggestions** from past weeks, avoiding repeats. | Planning fatigue. | v1.0 · [Meals, 06AB](FamLogic-Rebuild.md#d-06ab) |
| IDEA-125 | **Dietary tags per person** (from profiles: allergies, vegetarian) checked against the week's meals. | Safety and convenience. | v1.0 · [Meals, dietary](FamLogic-Rebuild.md#dietary) |
| IDEA-126 | **Shopping list sorted by shop aisle**, learned from the order items are ticked. | Faster shopping. | v1.0 (manual order), learned order later · [Pantry, 06AD](FamLogic-Rebuild.md#d-06ad) · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-127 | **Use-by reminders** for pantry items. | Less waste. | v1.0 · [Pantry, 06AD](FamLogic-Rebuild.md#d-06ad) |
| IDEA-128 | **Who's home for dinner** quick poll each afternoon, feeding the meal's serving count. | Shift workers and teenagers. | v1.0 · [Meals, 06AB](FamLogic-Rebuild.md#d-06ab) |
| IDEA-129 | **Cook assignment** on meals, rotating like a chore. | Shares the cooking. | v1.0 · [Meals, 06AB](FamLogic-Rebuild.md#d-06ab) |

## Profiles, pets and contacts

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-140 | **Care Card for a babysitter**: a time-limited link with only the chosen profile fields, house rules and emergency numbers ([06AP](FamLogic-Rebuild.md#d-06ap)). | Safe sharing with people outside FamLogic. | v1.0 (already required) · [Profiles, 06AP](FamLogic-Rebuild.md#d-06ap) |
| IDEA-141 | **Growth log:** height and weight over time, private to guardians. | Families track this anyway. | v1.0 (already required) · [Health, 06AS](FamLogic-Rebuild.md#area-health) |
| IDEA-142 | **Size reminders:** "Sam's shoe size was last updated 8 months ago." | Kids grow. | v1.0 · [Profiles, 06AP](FamLogic-Rebuild.md#d-06ap) |
| IDEA-143 | **Gift ideas list** per person, hidden from that person. | Birthdays and holidays. | v1.0 · [Profiles, 06AP](FamLogic-Rebuild.md#d-06ap) |
| IDEA-144 | **Pet feeding check** shared by everyone, so the dog isn't fed twice. | Real household problem. | v1.0 (already required) · [Pets, 06AQ](FamLogic-Rebuild.md#d-06aq) |
| IDEA-145 | **Vet and vaccination reminders** from pet records. | Covered partly by 06AQ; check. | v1.0 (already required) · [Pets, 06AQ](FamLogic-Rebuild.md#d-06aq) |
| IDEA-146 | **Contact cards linked to things:** the plumber on the home, the mechanic on the car, the vet on the pet. | Find the right number from the thing. | v1.0 (already required) · [Contacts, 06AR](FamLogic-Rebuild.md#d-06ar) |

## Health

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-160 | **Medicine schedule with "given" ticks** for children, shared between guardians, warning about a double dose. | Prevents mistakes between two parents. | v1.0 (already required) · [Health, 06AS](FamLogic-Rebuild.md#d-06as) |
| IDEA-161 | **Illness log:** temperature and symptoms over a few days, printable for the doctor. | Useful at the clinic. | v1.0 · [Health, 06AS](FamLogic-Rebuild.md#d-06as) |
| IDEA-162 | **Family walk tracker:** start a walk together, see distance and a map, post it to the Feed if wanted. | From the prototype roadmap's "grown from walks and runs". | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-163 | **Water and sleep check-ins** as simple taps, private by default. | Light-touch habits. | v1.0 · [Health, 06AS](FamLogic-Rebuild.md#d-06as) |
| IDEA-164 | **Appointment prep notes:** questions to ask the doctor, attached to the calendar event. | Better appointments. | v1.0 · [Health, 06AS](FamLogic-Rebuild.md#d-06as) |

## Budget and bills

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-180 | **Bill reminders through Chores:** paying a bill can be someone's task with the due date. | Responsibility is clear. | v1.0 · [Bills, 06AV](FamLogic-Rebuild.md#d-06av) |
| IDEA-181 | **Subscription audit:** list of all subscriptions with yearly cost and a "review" reminder. | Finds forgotten spending. | v1.0 · [Bills, 06AV](FamLogic-Rebuild.md#d-06av) |
| IDEA-182 | **Shared expense splitting** between adults or households (who owes whom), without moving money. | Co-parents and housemates. | v1.0 · [Budget, shared expenses](FamLogic-Rebuild.md#shared-expenses) |
| IDEA-183 | **Kids' money pots:** spend, save, give, with a parent recording deposits. | Money skills. | v1.0 · [Budget, 06AU](FamLogic-Rebuild.md#d-06au) |
| IDEA-184 | **Price watch** on regular groceries from receipts. | Notice price rises. | later · [§14](FamLogic-Rebuild.md#later-ideas) |

## Maintenance and vehicles

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-200 | **Warranty expiry reminders** for appliances and devices. | Claims before the warranty ends. | v1.0 · [Other assets, 06AH](FamLogic-Rebuild.md#d-06ah) |
| IDEA-201 | **Manuals and receipts** attached to assets, searchable. | The dishwasher manual, found. | v1.0 · [Maintenance, document library](FamLogic-Rebuild.md#asset-documents) |
| IDEA-202 | **Paint and parts notes** per room or thing (paint colour codes, filter sizes, bulb types). | Saves trips to the shop. | v1.0 (already required) · [Other assets, 06AH](FamLogic-Rebuild.md#d-06ah) |
| IDEA-203 | **Vehicle documents and renewals:** registration, insurance, inspection due dates. | Common, costly to miss. | v1.0 · [Vehicles, 06AG](FamLogic-Rebuild.md#d-06ag) |
| IDEA-204 | **Tyre and seasonal swaps** as distance- or date-based upkeep. | Fits 06AG's meters. | v1.0 (already required) · [Vehicles, 06AG](FamLogic-Rebuild.md#d-06ag) |
| IDEA-205 | **Odometer from the phone's trips** as an estimate between real readings, marked as estimated. | Fewer manual entries. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-206 | **Glovebox sheet** printable per vehicle: insurance, roadside number, tyre pressures. | From the roadmap's print idea, made specific. | v1.0 · [Vehicles, 06AG](FamLogic-Rebuild.md#d-06ag) |

## Tools

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-220 | **Family Meetings: recurring agenda items** (allowance review, upcoming week) added automatically. | Meetings get started faster. | v1.0 · [Family Meetings, 06AK](FamLogic-Rebuild.md#d-06ak) |
| IDEA-221 | **Family Meetings: rotating chair** so children run the meeting in turn. | Children already can run them; make it a habit. | v1.0 · [Family Meetings, 06AK](FamLogic-Rebuild.md#d-06ak) |
| IDEA-222 | **Timer tool** for displays and phones: named, several at once, visible on the TV. | Already allowed on shared devices by default ([04A](FamLogic-Rebuild.md#d-04a)). | v1.0 · [Timers & Stopwatches](FamLogic-Rebuild.md#area-timers) |
| IDEA-223 | **Wake Up Clock: gentle sunrise** on a bedside Launcher tablet, with "OK to wake" colours for small children. | A popular children's clock, built in. Check against 06AN. | v1.0 · [Wake Up Clock, 06AN](FamLogic-Rebuild.md#d-06an) |
| IDEA-224 | **Progress Tracker: shared family goal** ("read 100 books this year together"). | Team goals. | v1.0 · [Progress Tracker, 06AL](FamLogic-Rebuild.md#d-06al) |
| IDEA-225 | **Screen Time: earn extra time** with stars, when a parent allows it. | Ties rewards to screen time. | v1.0 (already required) · [Launcher, 06AZ](FamLogic-Rebuild.md#d-06az) |
| IDEA-226 | **Screen Time: homework first:** chosen apps unlock only after a routine or checklist is done. | Common parental rule. Check against 06AZ conditional access. | v1.0 · [Launcher, 06AZ](FamLogic-Rebuild.md#d-06az) |

## Family display, media and Launcher

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-240 | **Presence-aware display:** the kitchen display wakes and shows the right page when someone walks up (camera-free: a tap, a motion sensor, or the time). | Saves power, shows what matters. | v1.0 (tap or schedule), motion sensor later · [Family Display, 06AX](FamLogic-Rebuild.md#d-06ax) · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-241 | **Morning board:** weather, what to wear, today's events and each child's routine progress, at breakfast. | The daily family moment. | v1.0 · [Morning Board](FamLogic-Rebuild.md#morning-board) |
| IDEA-242 | **Doorbell on the TV** (camera snapshot overlay) when a doorbell rings. From the roadmap; overlays over other apps are deferred, so first inside FamLogic. | Check against 06AW and 06AY. | v1.0 · [Cameras, event notifications](FamLogic-Rebuild.md#camera-events) |
| IDEA-243 | **Display "announce":** a grown-up's phone sends a spoken announcement to a display ("Dinner's ready!"). | Intercom without shouting. | v1.0 · [Household announcements](FamLogic-Rebuild.md#household-announcements) |
| IDEA-244 | **Kid's tablet bedtime wind-down:** dims and switches to a calm page 15 minutes before bedtime. | Smoother bedtimes. | v1.0 · [Launcher, 06AZ](FamLogic-Rebuild.md#d-06az) |
| IDEA-245 | **Launcher: app requests:** a child asks for a new app; the parent approves from their phone. | Common parental control. | v1.0 · [Launcher, 06AZ](FamLogic-Rebuild.md#d-06az) |
| IDEA-246 | **Launcher: guest mode** for visitors' children, with a few chosen apps and no family data. | Playdates. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-247 | **Launcher: car mode** for aftermarket Android head units. See [In the car](#in-the-car). | | v1.0 (as IDEA-304) · [Launcher, Car mode](FamLogic-Rebuild.md#car-mode) |
| IDEA-248 | **Jellyfin in the Launcher** after v1.0. Documented in [spec §14](FamLogic-Rebuild.md#fut-jellyfin). | | later |

## Steward and voice

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-260 | **Morning briefing by voice** on a display or phone: weather, today's events, who's doing what. | Hands-free start to the day. | v1.0 (already required) · [Steward, 06BA](FamLogic-Rebuild.md#d-06ba) |
| IDEA-261 | **Steward suggestions** shown as cards, never acted on without a tap ("Bins go out tonight and nobody's assigned"). | Helpful without being pushy. | v1.0 · [Steward suggestions](FamLogic-Rebuild.md#steward-suggestions) |
| IDEA-262 | **Explain why:** Steward can answer "why can't Sam see this?" from the access summary. | Permissions become understandable. | v1.0 (already required) · [Steward, 06BA](FamLogic-Rebuild.md#d-06ba) |
| IDEA-263 | **Steward memory notes** the person can read and delete ("prefers vegetarian meals"). | Useful, transparent memory. | v1.0 (already required) · [Steward, 06BA](FamLogic-Rebuild.md#d-06ba) |
| IDEA-264 | **Steward for children** with a simpler voice, picture answers and only child-safe actions. | Young children use voice best. | v1.0 · [Voice, 06BB](FamLogic-Rebuild.md#d-06bb) |
| IDEA-265 | **Model health page:** how fast the local model answers on this server, and the test-set score, with a suggestion when it's too slow. | Self-hosters need to pick models. | v1.0 · [Server, 06BD](FamLogic-Rebuild.md#d-06bd) |
| IDEA-266 | **Voice profiles** to tell household members apart on shared displays, opt-in and never used for authorization of sensitive actions. | Shared-device identity ([04B](FamLogic-Rebuild.md#d-04b)). | v1.0 (already required) · [Shared devices, 04B](FamLogic-Rebuild.md#d-04b) |

## Watch and wearables

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-280 | **Chores and routine steps on the watch**, ticked from the wrist. | From the prototype roadmap's "chores on the Pebble". | v1.0 (already required) · [Companion, 06AT](FamLogic-Rebuild.md#d-06at) |
| IDEA-281 | **Shopping list on the watch.** | Hands full in the shop. | v1.0 · [Pebble Shopping Mode](FamLogic-Rebuild.md#pebble-shopping) |
| IDEA-282 | **Wear OS companion** with the same core: check in, SOS, who's home, nudges. | Most Android watches now. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-283 | **Index 01 gestures for chores** ("done dishes"). | Uses the ring beyond SOS. | v1.0 (already required) · [Companion, 06AT](FamLogic-Rebuild.md#d-06at) |

## In the car

Taylor's idea: Android car head unit integration. These are ways it could work, cheapest first. All need checking against Google's current rules when designed; the category list and testing-track limits below come from Google's developer pages as of late 2025.

**What's possible.** Android Auto and cars with Google built in (Android Automotive) only run apps in approved categories, built with the Android for Cars App Library: navigation, points of interest, connected devices (IoT), calling, weather, and media. Messaging and templated media are limited to Google Play's testing tracks for now. Google also screens car apps when they're published, and Android Auto normally shows only apps installed from Google Play, so the FOSS edition may need the "unknown sources" developer setting in Android Auto. Aftermarket head units that run full Android can install any app, so none of these limits apply to them.

| ID | Idea | How | Status |
|---|---|---|---|
| IDEA-300 | **Drive mode on the phone:** while driving (FamLogic already detects it) or connected to Android Auto, hold non-urgent notifications, auto-reply "Driving, I'll answer soon" in chat if chosen, and read SOS and ride requests aloud. | Phone only, no car app needed. Works with every car. | v1.0 · [XC-DRIVE](FamLogic-Rebuild.md#xc-drive) |
| IDEA-301 | **Chat in the car:** FamLogic chat messages read aloud by Android Auto, with spoken replies. | Android's standard messaging notifications. Needs Google's messaging track to open up, or the unknown-sources setting. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-302 | **Family places in the car:** Home, School and other places, plus "pick up Sam", as destinations that open the car's navigation. | A point-of-interest car app. Must fit Google's category rules. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-303 | **One-tap family actions in the car:** "I'm leaving", "On my way to Sam", "Arrived", shown as big buttons. | Possibly the connected-devices (IoT) category; Google may refuse it as a family app. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-304 | **Launcher car mode for aftermarket Android head units:** big buttons, a family map, rides, chat read aloud, Steward by voice, and the car's music apps one tap away. | FamLogic Launcher with a new "Car" layout. No Google approval needed; the most capable option. | v1.0 · [Launcher, Car mode](FamLogic-Rebuild.md#car-mode) |
| IDEA-305 | **Automatic trip logging into Fuel & Mileage** from drives detected by the phone or the car connection. | Fewer manual entries. Pairs with IDEA-205. | v1.0 (from Car mode), phone-only later · [Fuel & Mileage, 06AI](FamLogic-Rebuild.md#d-06ai) · [§14](FamLogic-Rebuild.md#later-ideas) |

**Is it useful?** The phone-only drive mode (IDEA-300) and the aftermarket head-unit mode (IDEA-304) give the most for the least risk. Ideas 301 to 303 depend on Google's rules for car apps, which FamLogic doesn't control. A reasonable path: drive mode in v1.0 or soon after, and the rest after v1.0.

## Groups, accounts and privacy

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-320 | **Privacy check-up:** a yearly prompt for each person to review who sees their location, profile and posts. | Settings drift. | v1.0 · [Location sharing, 06F](FamLogic-Rebuild.md#d-06f) |
| IDEA-321 | **"What does Sam see?"** preview for guardians: see the app as a child would. | Confidence in settings. Must not open private content. | v1.0 · [Account Experience Simulator](FamLogic-Rebuild.md#account-simulator) |
| IDEA-322 | **Coming-of-age handover:** at an age the guardian sets, a child's account becomes their own, with a review of what guardians could see. | Teenagers grow up. | v1.0 · [Managed Account Handover](FamLogic-Rebuild.md#account-handover) |
| IDEA-323 | **Grandparent-light accounts:** simplified app, Easy Viewing on by default, photos and calls first. | The less technical relatives. | v1.0 · [Easy Viewing](FamLogic-Rebuild.md#easy-viewing) |
| IDEA-324 | **Group invites by QR on the TV** ("scan to join the Smith family"). | Easy onboarding for visitors and relatives. | v1.0 · [Onboarding, 06B](FamLogic-Rebuild.md#d-06b) |
| IDEA-325 | **Data export per person** in open formats (Markdown, CSV, iCal, vCard, GPX), at any time. | Ownership of one's own data. | v1.0 · [Export My Data](FamLogic-Rebuild.md#export-my-data) |

## Server and operations

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-340 | **Off-site backup targets:** a USB drive, another NAS, or S3-compatible storage, encrypted, with a monthly restore test. | Backups that only live on the same NAS aren't backups. | v1.0 · [Backup destinations](FamLogic-Rebuild.md#backup-destinations) |
| IDEA-341 | **Health page and status tile** for the Server Admin: disk, backups, update available, clients out of date. | Problems seen early. | v1.0 · [Server, 06BD](FamLogic-Rebuild.md#d-06bd) |
| IDEA-342 | **One-line installers** for TrueNAS, Unraid, Proxmox, Synology, Raspberry Pi and plain Docker. | The independent household install ([05C](FamLogic-Rebuild.md#d-05c)). | v1.0 (Compose, TrueNAS), others later · [§12.11](FamLogic-Rebuild.md#ops-plan) · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-343 | **Remote access guide** (Tailscale, WireGuard, Cloudflare Tunnel) with safety notes, linked from setup. | Phones need to reach home safely. | v1.0 · [Guided remote access](FamLogic-Rebuild.md#remote-access) |
| IDEA-344 | **Demo mode** with a made-up family, resettable, for trying FamLogic before setting it up. | Try before committing; also for screenshots and tests. | v1.0 · [§12.11](FamLogic-Rebuild.md#ops-plan) |
| IDEA-345 | **Update channels** (stable, beta) with release notes in plain words inside the console. | Safer updates. | v1.0 (already required) · [Server, 06BD](FamLogic-Rebuild.md#d-06bd) |

## Integrations

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-360 | **Home Assistant:** presence, chores and alerts as entities; "everyone's left" triggers. Builds on the roadmap idea in spec §11.4. | Popular with self-hosters. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-361 | **Nextcloud:** files and photos as a picture-frame source; calendar and contacts sync. | Common self-hosted stack. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-362 | **ntfy** as a notification channel besides UnifiedPush, for desktops. | Already chosen for Android push ([OPEN-08](FamLogic-Rebuild.md#open-08)). | v1.0 · [§12.7](FamLogic-Rebuild.md#delivery) |
| IDEA-363 | **Grocy** import and sync for pantry and chores. | Existing self-hosted users. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-364 | **Mealie or Tandoor** recipe import. | Existing self-hosted recipe managers. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-365 | **Paperless-ngx** for bills, receipts and manuals. | Self-hosted document store. | later · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-366 | **Webhooks out:** FamLogic events sent to a URL the family chooses, scoped like API keys. | Automation without code in FamLogic. | v1.0 (already required) · [AI & API, 06BC](FamLogic-Rebuild.md#d-06bc) |

## Accessibility and inclusion

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-380 | **Read-everything-aloud mode** for people who can't read yet or have low vision. | Extends picture icons. | v1.0 · [Read-aloud modes](FamLogic-Rebuild.md#read-aloud) |
| IDEA-381 | **Dyslexia-friendly font option** and larger spacing. | Small change, real help. | v1.0 · [XC-ACCESS](FamLogic-Rebuild.md#xc-access) |
| IDEA-382 | **Several languages** in the interface, starting with the household's own, with plain-language copy kept per language. | Families with several languages. | v1.0 · [XC-LANG](FamLogic-Rebuild.md#xc-lang) |
| IDEA-383 | **Colour-blind safe palettes** checked for every theme. | Status colours must not rely on hue alone. | v1.0 · [XC-ACCESS](FamLogic-Rebuild.md#xc-access) |
| IDEA-384 | **Switch access and big-target mode** for motor impairments. | Inclusion. | v1.0 · [XC-ACCESS](FamLogic-Rebuild.md#xc-access) |

## Building FamLogic

| ID | Idea | Why | Status |
|---|---|---|---|
| IDEA-400 | **Synthetic family generator** that makes Cedar and Lake test groups at any size, with a year of history. | Realistic tests without real data. | v1.0 · [Synthetic generator, §10.2](FamLogic-Rebuild.md#synthetic-generator) |
| IDEA-401 | **Screenshot tests** of every screen at phone, tablet, TV and web sizes, in light and dark, compared on each pull request. | Catches visual breakage across many clients. | v1.0 (key screens), every screen later · [§12.8](FamLogic-Rebuild.md#ci-release) · [§14](FamLogic-Rebuild.md#later-ideas) |
| IDEA-402 | **Permission matrix test** generated from the capability table: every role × action × client, run against a real server. | Proves "the server enforces every permission". | v1.0 · [Permission testing, §12.4](FamLogic-Rebuild.md#permission-testing) |
| IDEA-403 | **Living docs site** built from the spec and the user wiki, published with each pre-release. | Easier reading than one long file. | later · [§14](FamLogic-Rebuild.md#later-ideas) |

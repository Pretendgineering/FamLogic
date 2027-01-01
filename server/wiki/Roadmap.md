# FamLogic roadmap

FamLogic is a self-hosted family hub built from modules; location sharing (the Map module) came first. How the pieces fit together is in [Architecture](Architecture.md).

## Principles

1. **Self-hosted and private.** One small container, your data in one folder, no third-party accounts or cloud. Works without Google services (the Google edition only adds extras).
2. **Modular.** Each family switches modules on at first setup (Settings → Modules). Apps hide what's off. A module that's off stores nothing.
3. **One app for everyone.** The same APK becomes a parent's app, a child's app or a family display, depending on how the device joins and what a parent approves.
4. **Markdown for family content.** Chores, lists, menus and schedules are Markdown files (with YAML front matter and `[[links]]`) in a vault folder: readable in Obsidian, editable by people and AI agents, easy to back up.
5. **Agent-friendly.** A documented API with scoped keys, so an agent (Hermes with a cloud model or a local Ollama, or anything else) can add to-dos, plan meals or post a reminder in chat.
6. **Kid-proof.** Children never need to manage a password; parents can read younger children's chats (and older children's when it's switched on, which the child is told), and can revoke any device.
7. **Off means off, and each switch says what it shares.** Switches that affect others live on the server; personal alert choices live on the phone.
8. **Every kind of family.** Don't assume the children go to school, that weekdays look alike, or that there are two parents. Homeschooling, unschooling, co-ops, shift work and shared custody are all normal: places are whatever the family names them, routines and check-ins are open-ended (any days, any times, changed as often as life does), and examples in the apps say "Co-op", "Grandma's" or "Practice" as often as "School".
9. **Everything connects.** Any piece of information (a person, a pet, a car, a bill, a recipe, an appointment) can be linked to anything it's relevant to, entered by talking to Assistant (self-hosted or cloud AI), seen and edited in Obsidian by those who like to, and kept local and private. FamLogic remembers it all and reminds you of what you need when you need it.

### The long view
FamLogic aims to be the one family platform: location (in place of Life360), the family calendar, lists and chores (FamilyWall, Yuvomi, Google Keep), car upkeep (LubeLogger), activity (Strava), budget and more, for any age, family shape, lifestyle and level of tech comfort. Self-hosted first; later perhaps a hosted cloud version by subscription, with the strictest privacy policy we can write (your data is yours, never sold, never used for ads or training, exportable and deletable in one click). We're in alpha: this is the direction, not a promise of dates.

## Prioritized plan

Status: 🔨 next · ⏳ queued · 💡 later. This page is what's ahead. What each version changed is in the [commit history](https://github.com/Pretendgineering/FamLogic/commits/main) (each version's commit says what it added).

### Design rules
- **Say it short.** Descriptions, hints and empty states are one plain line; details live in the wiki.
- **No emoji in text.** Emoji are for people's own icons and nudges, never in labels, descriptions or "nothing here" messages.
- **The second color is for small accents** (tile icons, the family name, selected chips and switches); the main color is for actions.

### Design rule: tiles grow into mini versions
A module's home tile is a **shortcut when small** (an icon, a name, a count) and a **live mini version when 2×2 or larger**: Chores shows the chores due, ticked right on the tile; Lists will show its lists and Calendar the next few events the same way. Opening the tile still goes to the full screen. One tile wide or tall, a tile becomes a strip of its newest items (across or down) with as many as fit.

## Focus: the core three, polished first

The map, chat and safety features are what families use every day. Next, each gets a round of real-use polish before any new module starts. After that, modules come **one at a time**, each finished (app, console, watch, docs) before the next.

### ⏳ 6. Modules, one at a time
In this order (each is finished before the next starts):
1. ✅ **Lists** (called Odds & Ends until 0.41.0; to-dos and lists), 0.34.0: shared lists and someone's to-dos as Markdown, sections, `@who`, tick from the tile, Assistant can add and tick.
2. ✅ **Chores** (chores), 0.27.0. Next for it: chores on the Pebble, a "spend stars" list of rewards, and talking to Assistant from the app ("I finished the dishwasher").
3. ✅ **Routines** (routines), 0.36.0: checklists that come round at a time on chosen days, current routine per person, ticks clear each time.
4. ✅ **Calendar** (calendar), 0.35.0: events as Markdown, repeats, two-way CalDAV with phones (DAVx5, iPhone, Thunderbird), agenda tile, Assistant can read and add. Outside calendars by link since 0.40.0.
5. ✅ **Meals** (meals and recipes), 0.36.0: the week's meals as Markdown, recipes, ingredients to the Shopping list in one tap.
6. **Assistant** (the agent bridge): your own AI agent, using FamLogic's API with scoped keys and the vault guide; voice in, voice out.
7. ✅ **Family display** (the TV app, 0.43.0). Front Room (Control Deck round two) still to come.

### 🔨 Still to do from the latest notes
- Younger children's settings: only the color choices (check there's nothing else left to reach).
- The console's assistant button is still bottom right (the app's moved left); the console's rail is on the left.

### 🔎 Module audit (December 2026)
Where each module stands, from the code as it is now:
- **Built:** Map, Chat, Calendar, To-Do, Chores, Routines, Meals (with what's in the pantry), Family display, Steward, Vehicles, Profiles (pets and contacts included), Meetings and Home care.
- **Started:** **Budget**: Bills in the console and the app (monthly bills ticked paid each month, what's due soon and overdue, the month's total). Still to do: bills on the calendar and as reminders, Bills for Steward, bills that aren't monthly, spending, debts, receipts and imports.
- **Placeholder only:** **Health** (walks, runs and rides, steps, food, health data): its notes' format is in the vault guide and Steward can keep them; nothing reads them yet. The cycle tracker and the high-accuracy mode are under Bigger builds.
- **Partly there:** Family display (Front Room, Control Deck round two, still to come); the app catching up with the console (Bigger builds 1); Steward's wardrobe (queued).
- **Not started:** Cameras, Trip planner, FamLogic Launcher, the child's tablet builder, and print-friendly pages beyond recipes and profiles.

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
2. **FamLogic Launcher:** the TV app grows into one launcher for every kind of screen. First run asks what it is (TV, a counter or wall display, a phone, a tablet); the signed-in person decides easy or adult viewing; a better app drawer, a tile that opens another launcher (so launchers can sit on top of each other), and what's in the console to match. The design is approved and it's being built in stages: since 0.99.0 the TV app is FamLogic Launcher and asks what the device is for.
3. **Building a child's tablet home screen in the console,** with a small working picture of the tablet (tiles you drag, resize and set up), instead of editing a list.
4. **Health:** a private cycle tracker (shared with a spouse only if you choose), and a clear "high accuracy" mode for walks, runs and rides, always visible while on and easy to switch off to save battery.
5. **Trip planner:** vacations, road trips and day trips as an ordered agenda with optional times, hotel and rest-stop search along a route (through the same SearXNG), saved to Calendar, with packing lists in Lists.
6. **Budget (budget)**, then **Cameras (RTSP)**.
7. **Print-friendly pages, everywhere:** one clean paper look (the console's shared print helper, already used by recipes and profiles) for party invites with a QR code to RSVP, recipe cards, a car's details and service history for the glovebox, the home's details for a house-sitter (Wi-Fi, trash day, where the water shut-off is), a babysitter sheet (profiles, allergies, emergency contacts, bedtime routine), chore charts and routine charts for the fridge (with pictures for younger children), the week's meal plan with its shopping list, a meeting agenda, a month calendar, a pet-sitter sheet, and a contact sheet.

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

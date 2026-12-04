# Testing checklist (0.71.0)

A full round across every app version and role. Part 1 is what's new since 0.68 and matters most. Parts 2 to 6 are a regression sweep. Tick as you go; note anything off with **Report a problem** (app: About; console: Settings → Look), then grab **Settings → Reports and logs → Download logs** at the end.

## 0. Before you start

- [ ] Server updated to 0.71.0 (`docker compose pull && docker compose up -d`); the console's footer shows 0.71.0
- [ ] Phone app updated to 0.71.0 in both builds you use: `famlogic.apk` (FOSS) and `famlogic-google.apk`
- [ ] TV app updated to 0.71.0
- [ ] Test people ready: the main admin (you), a second parent, a grandparent, an older child, a younger child, a non-user member (no login), and a family display (TV)
- [ ] One phone, one tablet (or a phone turned sideways), the TV, and the console in a desktop browser and a phone browser

---

## 0.5 New in 0.72.0 (batch 001)

Console:
- [ ] Lists: a fence reminder on an item shows a pin and a cross, not `<svg …>` text; the same in the Meetings deck builder (job and option rows, slide remove) and on Profile list items
- [ ] Lists: each list has a chevron; opening slides it down and closing slides it up (no jump)
- [ ] AI settings: no stray "null" under the ChatGPT account details
- [ ] AI settings: Privacy shows **Anonymization**, on; turning it off asks first, and says real names will go to cloud models
- [ ] AI settings: "How Steward talks to the model": the chosen option is readable (light and dark)
- [ ] AI test: **Stop** appears while a test runs, stops it after the question being asked, and the result says "Stopped: x of y worked"
- [ ] Map → Fences: only 5 fences show until **Show all**, and the reminder form stays in view; the button reads **Help me find common fences** and, if the map service fails, the error says what it answered
- [ ] Chores: the Points list doesn't include TVs or wall displays
- [ ] Home care → What it has: every "how often" list is in the same order (shortest first)
- [ ] Map: people quiet for over 15 minutes show gray
- [ ] AI settings → Which model for what: **All on my own computer**, **All in the cloud** and **All either** set every row; each row can still be changed by hand
- [ ] Invite link in a browser: a grown-up's invite shows a Join form (name, username, password); joining lands a parent in the console, and the same username signs in on the phone later; a grandparent or older child is told to sign in to the app; a younger child's or display's link shows only the app steps
- [ ] Family display page shows quiet time and messages; app pictures, the screensaver and TV setup are under Settings → Modules → Family display (the page links there)
- [ ] Calendar: deleting a repeating event asks **Only this one**, **This and all after** or **The whole series**; each removes just those showings (from the list's trash button and from the event popup). A phone synced over CalDAV shows the same gaps
- [ ] Calendar: deleting a one-off event still just asks to confirm

App (all three builds):
- [ ] **Hold for SOS** reads at full size on the Home tile and the Map bar
- [ ] Steward's circle stands a little above the bottom bar (gesture navigation and three-button navigation)
- [ ] ~~Steward's bow tie sits on jacket lapels; the dot has a soft highlight~~ (replaced in 0.78.0: no bow tie or glint)
- [ ] Tiles added from the drawer arrive 2 wide by 1 tall, with picture and name
- [ ] Map pins (and the watch) go gray after 15 minutes without an update
- [ ] Calendar: tapping a showing of a repeating event, then **Delete this event**, asks the same three choices

## 0.6 New in 0.73.0

Console:
- [ ] Lists: **Edit** on an item changes its words, who, day and fence; a ticked item stays ticked
- [ ] Lists: the pin on a list moves it to the top for you only (another person's order is unchanged); pressing it again puts it back
- [ ] Home → Arrange: carrying and stretching tiles is smooth; a dropped tile settles at once; the map's corners stay rounded while arranging

App (all three builds):
- [ ] Lists: long-press an item → **Change…** edits its words, who and day
- [ ] Lists: the pin on a list card moves it to the top (and the Lists tile shows the pinned list); no pin in easy view

## 0.11 New in 0.78.0

Steward:
- [ ] Everywhere (app, console, TV): just the pupil with a faint haze; no bow tie or glint

Fences (use fake places, not the family's):
- [ ] Drive past a fence without stopping: no "arrived", no "left"
- [ ] Stop inside one for two minutes: "arrived" shows up, even if the phone sends nothing new
- [ ] A shop or fuel fence: a stop under five minutes asks nothing on leaving; a longer visit asks

Chores (console, as a parent):
- [ ] Deductions: add "Left toys out, 5"; pick it beside a child's points; 5 come off and the child gets "★ 5 taken away"
- [ ] A child can see the deductions but can't add or use them

Console:
- [ ] Lists: the list maker is on the left, the lists on the right
- [ ] Profiles: just names in the people list
- [ ] Calendar: no page scroll when everything fits; a tall week view still scrolls
- [ ] Calendar event popup: Delete is easy to see and works on an event you can change
- [ ] Meetings: Preview, Back and Next don't move from slide to slide, Enter adds the next job or choice, Send jobs is on the last slide

TV:
- [ ] A list, chore or routine tagged only to one person doesn't show; Everyone and untagged ones do
- [ ] Calendar: Today is a proper button beside the arrows (or on a second line)
- [ ] Settings: the top and bottom rows stay fully on screen while scrolling
- [ ] Moon: soft, faint seas
- [ ] Meetings: smaller title; votes show their choices; Coming up scrolls with Up and Down; Send jobs only on the last slide

## 0.10 New in 0.77.0

Console:
- [ ] The Steward button's face looks around and blinks; click elsewhere and it glances that way
- [ ] Talking: it looks up while listening, then circles and frowns while thinking; the panel header has the small face

App:
- [ ] Display mode and the kids' layout: Steward is a full circle, not peeking, and still opens and talks
- [ ] Phone and tablet: the peeking Steward behaves as before

TV:
- [ ] The side Steward button's eye follows the remote as you move between items
- [ ] The Steward screen shows a big face that looks up while listening and circles while thinking

## 0.9 New in 0.76.0

Console:
- [ ] Family → a person → **Use a picture**: the circle shows the photo (cropped to the middle); **Remove** puts the emoji or initial back
- [ ] The picture shows in the Home people list and on a one-to-one chat

App (all three builds):
- [ ] Settings → You → Your Icon → **Use a photo**: pick one; it shows in your circle; **Remove photo** undoes it; not offered to younger children
- [ ] Other people's photos show in chats, chores, the people list and Home tiles

## 0.8 New in 0.75.0

Console:
- [ ] Family → a person: **Steward's voice** lists Usual plus seven voices; the choice saves; **Hear it** plays a sample (only on a server with reading aloud)
- [ ] Chat, signed in as a family member: **Read aloud in** under the chat's name; the choice saves and stays after the page refreshes; not shown to the admin-password login

App (all three builds):
- [ ] Settings → You → **Steward's Voice** (grown-ups only): each speaker button plays that voice; picking one saves it
- [ ] Steward's spoken replies use the chosen voice
- [ ] Reading a chat message aloud uses the chat's voice when one is set, otherwise the sender's

## 0.7 New in 0.74.0

App (all three builds):
- [ ] Swipe left or right on a section (not the map) moves to the next or previous one in the bottom bar's order; the bar's highlight moves during the swipe
- [ ] Tap a section two or more places away: the screen slides straight there
- [ ] Swipes inside the calendar, the Home feed and chat bubbles still do their own thing
- [ ] With more sections than fit, the bottom bar fades them as they go under Steward's circle, and fades the far edge while more is that way
- [ ] Home → stretch a tile wider or taller: tiles after it move out of the way as you drag
- [ ] Home: tapping weather shows the week; today, who's home, countdown (any size) and note open a larger view; the picture frame shows the photo full size
- [ ] Calendar: swipe sideways moves by day, week or month; no black bar under the day view
- [ ] Add buttons (Meals, Chitchat and others) sit lower and clear of Steward's circle; Chitchat's reads **New chat**

## 1. New since 0.68 (check these first)

### Steward's eye (adult phone)

- [ ] The corner button shows a single dot for an eye and a small bow tie below it
- [ ] Idle: the dot drifts around slowly and sometimes returns to the middle
- [ ] Idle: it blinks every few seconds (the top of the dot cuts down and back), sometimes twice
- [ ] Idle: now and then a raised or skeptical brow (a slanted cut), which relaxes again
- [ ] Touch anywhere on the screen: the dot glances toward your finger, holds for a moment, then goes back to idling
- [ ] Tap the button: the full Steward chat opens
- [ ] First hold ever: the microphone permission prompt appears; allowing it works; denying it doesn't crash
- [ ] Hold: after a short moment the button pops up and squishes slightly, glows, and the dot looks up and grows (wide open)
- [ ] Hold: the bow tie swings when listening starts
- [ ] Release: the button bounces (the wobble) and the bow tie swings again
- [ ] Thinking: the button breathes, the brow frowns (slanted, lower on the side facing the middle of the screen), the dot circles slowly, and a light runs round the eye
- [ ] A speech bubble rises from the button with what it heard in quotes, then changes to Steward's answer
- [ ] The answer is read aloud
- [ ] What Steward changed shows up at once (add milk to Shopping, then open Lists)
- [ ] The bubble goes away on its own (longer for longer answers); tapping it opens the chat
- [ ] Hold, then slide your finger off the button before letting go: nothing is sent
- [ ] Say nothing (or mumble): the bubble says it didn't catch that
- [ ] With the server stopped: the bubble says it couldn't reach Steward, and nothing crashes
- [ ] Tap the button while it's thinking: the chat opens
- [ ] The eye and bow tie are clearly visible in every theme, light and dark (white on dark buttons, dark on light ones): Default, Hannah's Theme, Hobbit Door, Boring Blue, Lofi Cabin, Logic Noir, Suspicious Orange (Safety Cone for children), And Chill (Web-slinger), Night Shift, Gamer Mode, Grandma's Couch, High contrast
- [ ] The speech bubble is easy to read in every theme, light and dark (Logic Noir dark especially)

### Steward's button placement (adult phone)

- [ ] Settings → Look → Bottom Bar: the button reads "Tap to move Steward to the left"; tapping it moves the eye left and the label flips to "…to the right"
- [ ] With Steward on the right, page buttons (Add an event, Add a chore) sit above it, not under it
- [ ] With "Keep it on the home screen" off: on Home the bar slides away, but the corner eye stays (big, peeking from the corner), not a small floating circle
- [ ] The eye still glances, blinks and takes hold-to-talk on Home with the bar hidden
- [ ] The bubble rises from the correct corner on each side

### Bottom bar (adult phone)

- [ ] Switch on six or more sections: no "Home and four more" limit, no warning
- [ ] The bar scrolls sideways when they don't all fit, and slides under the eye
- [ ] The order you set is the order shown
- [ ] Opening a section that isn't on the bar (from a Home tile) adds it to the bar while you're there

### Phone calendar

- [ ] Opens on 3 days on a phone (a tablet opens on the list)
- [ ] Week and Work week: days are as wide as in 3 days and scroll sideways; it opens at today, not the start of the week
- [ ] Day names, all-day events and the timeline scroll together
- [ ] Tap a day's name: that day opens on its own (Day view)
- [ ] In Day view: tap an empty time to add an event at that time
- [ ] In Day view: Add an event starts on that day
- [ ] Tap one of your events: it opens for editing; save and delete both work
- [ ] Tap an all-day event at the top: it opens too
- [ ] Tap an event from an outside calendar: a read-only card ("From … Change it there.")
- [ ] As someone who can't edit (a child): tapping an event shows its details, read-only
- [ ] Month view: tap picks a day, double tap opens it
- [ ] ‹ › and Today still step correctly in every view

### Tablet (or the phone sideways)

- [ ] The side rail has the eye at its bottom; tap opens the chat, hold talks
- [ ] The bubble shows at the bottom right of the page

### Console: reports and logs (admin)

- [ ] Send a problem report and an idea from the app (About) and from the console (Settings → Look)
- [ ] Settings → Reports and logs: both appear, newest first, with who sent them and the app version
- [ ] Done moves a report to the done list; undo brings it back; Delete removes it
- [ ] Download logs opens a Markdown file: server info, Steward settings, the last test, recent answers and the log
- [ ] No passwords, API keys or tokens anywhere in it
- [ ] Copy puts the same text on the clipboard; the preview shows the start of it
- [ ] The vault's `.logs` folder has a note for today (it had stopped being written)
- [ ] A non-admin parent can't see Reports and logs

### Console: calendar

- [ ] Click an event in every view (list, month bars, the day list under the month, day, 3 days, work week, week, all-day bars): a popup opens
- [ ] The popup shows when, where, who, notes and how it repeats; a one-off event shows no "Repeats" line
- [ ] Edit from the popup: change the title, time and people; save; it updates everywhere
- [ ] Delete from the popup works
- [ ] An outside calendar's event opens read-only
- [ ] Someone without edit rights gets the popup without Edit and Delete
- [ ] The calendar page's "Sync with your phone" opens the instructions
- [ ] "Outside calendars and settings" goes to Settings → Modules with the Calendar shade open; adding, changing and removing an outside calendar works there

### Console: AI Integration

- [ ] The tab is called AI Integration, with groups: The basics, Models, Privacy, Check it, Outside agents
- [ ] Two columns on a wide screen; one on a phone
- [ ] "Which model for what" dropdowns line up
- [ ] The SearXNG Save button is the same height as the box
- [ ] Run the Steward test: no flicker; it shows "Testing n of N", what it's asking and a progress bar
- [ ] When done: "Done: X of N worked", failures first with the reason and Steward's reply
- [ ] Recent answers are folded under a details line
- [ ] A local model that loops on tools now answers instead of failing with "kept calling tools"

### Console: your ChatGPT plan

- [ ] Where Steward thinks → Your ChatGPT plan → Continue with ChatGPT opens OpenAI's page in a new tab
- [ ] Sign in and allow FamLogic; the browser lands on a page that won't load
- [ ] Paste that address and Finish: "Signed in as" your email
- [ ] The model list fills in; pick one and Use it; the "You're using your ChatGPT plan" message shows once
- [ ] Steward answers from the app and the console; the Steward test runs
- [ ] "Using ChatGPT plan" shows; Manage usage opens chatgpt.com's usage page
- [ ] Pasting an old or wrong address gives a clear message, not a crash
- [ ] Sign out: Steward stops using it; signing in again goes straight through, with no new consent
- [ ] After an hour or more idle, Steward still works (its token is renewed)
- [ ] Names still go out as Person 1, Person 2 (Privacy → Anonymization) while using the plan

### Console: everything else new

- [ ] Look: the left column is used (the report box sits there); nothing big and empty
- [ ] Theme blurbs: Suspicious Orange has its joke; Safety Cone (children) is unchanged; And Chill shows the grown-up text to adults and the Web-slinger text only to children
- [ ] Home tiles: no scrolling inside a tile; long lists shrink, then say "+N more"
- [ ] Logged in with the admin password, you're your own family member: you can type in chats
- [ ] If the admin isn't in the family list: the chat says so, and "Add yourself" links you in one step

---

## 2. Roles (app and console)

### Main admin and the other parent

- [ ] Full Home, full bar, every module they're allowed
- [ ] Can change chores, lists, events, routines, meals, fences, vehicles and home care
- [ ] Can't change another adult's profile (non-user members aside)
- [ ] Steward available; children's access to Steward follows the console switch

### Grandparent

- [ ] Sees what Access & Control allows, and nothing more
- [ ] Map, Chat and Calendar behave as set; changes they shouldn't make are refused cleanly
- [ ] Easy-viewing chat (if switched on) is readable: thick bar, bold names, lanes

### Older child

- [ ] The children's side bar: circles with pictures, all in view, Steward at the bottom
- [ ] No cog for settings (and the secret way in still works for a parent)
- [ ] Their chores, points card, rewards and trades; offering a chore to a sibling and the sibling accepting
- [ ] Routines they're tagged on: can tick, can't create
- [ ] Steward (if allowed): talks and only does what they could do by tapping
- [ ] The map as a rounded card

### Younger child

- [ ] Only chores given to them by name ("everyone" leaves them out)
- [ ] Calendar: only the 7-day view, plus 3 days or month if a parent switched them on in the console
- [ ] View-only Meals shows just the coming menu
- [ ] Settings shows only color choices; nothing else reachable
- [ ] Their home layout matches what a parent built in Family → the child → Home screen layout

### Non-user member

- [ ] Shows up for tagging (chores, events), has a profile, can't log in

### Family display (TV)

- [ ] Listed under Devices, not as a person; isn't offered for tagging

---

## 3. Every module (quick regression, app and console)

- [ ] **Map:** pins glide; last-seen times; heading arrow; SOS halo; grouped pins; pull-up people sheet; Locations name
- [ ] **Check-in and SOS:** hold to send SOS; everyone alerted; mark seen; check-in works from the widget
- [ ] **Fences:** add on the map, groups, "find shops, fuel and schools near home", arrive and leave reminders (once, or every time), chores and to-dos reminding at a fence
- [ ] **Trips:** timeline, share a trip to chat
- [ ] **Chat:** family, group and one-to-one; photos, taking a photo, voice clips, read aloud, receipts, per-chat mute, notifications
- [ ] **Calendar:** recurring events, 12/24-hour, week starts Monday or Sunday, phone sync (CalDAV), outside calendars, fences offered for appointments
- [ ] **Lists and to-dos:** add, tick, shared vs personal, who a list is for, Shopping
- [ ] **Chores:** repeat rules, who did it, points, rewards, Home care chores locked to Home care
- [ ] **Routines:** build, days off by default, end time, steps that tick and clear each time round
- [ ] **Meals:** week grid, recipes, pantry stock, hobbit mealtimes switch (Hobbit Door colors only)
- [ ] **Home care:** reminders, trash day evening-before and bring-back-in
- [ ] **Vehicles:** car, RV, trailer (no fuel or odometer), services, reminders, tab order dragging
- [ ] **Meetings:** builder, custom slide, slides persist, present
- [ ] **Profiles:** blank fields hidden, lists one item at a time, emergency contacts from family contacts
- [ ] **Family feed:** whole day, newest first, filters (Places, Jobs, Safety, one person), tap opens the thing
- [ ] **Steward chat:** typing, undo after a change, "Start over", web search (if SearXNG is set)

---

## 4. TV app

- [ ] The board: Routines, Chores, Lists open full screen with OK; tick steps, chores and list items; a shared chore asks who did it
- [ ] Calendar: OK on a day opens it; OK on an event shows where, who and notes; refreshes by itself every half minute
- [ ] Feed: the whole day, newest first
- [ ] Launcher: side buttons show their names when selected, nothing cut off, lists run to the bottom, Fit to the screen keeps your place
- [ ] Steward button (the bow-tie butler) works from the remote
- [ ] Hidden apps: listed with pictures; open, show again, app info
- [ ] Screen saver: the sun and moon move with the time of day, stars at night; holding OK for Steward doesn't leak presses into apps
- [ ] Family updates pop up only while FamLogic is on screen
- [ ] An empty Meals screen says so

---

## 5. Looks, layouts and devices

- [ ] Every theme in light and dark, app and console: text readable, nothing invisible (buttons, chips, bubbles)
- [ ] Phone portrait, phone landscape, tablet: no squashed text, no inner scroll traps
- [ ] Console on a phone browser: menus, settings tabs and calendars usable at phone width
- [ ] Big text and picture-icon modes (Access) still lay out properly
- [ ] Home screen: arranging tiles, sizes 1 to 5 wide, Reset, the drawer, long-press near the bottom
- [ ] Widgets: Family, and Check in + SOS
- [ ] Pebble: watchface and watchapp still connect; SOS from the watch; nudges

---

## 6. Server and housekeeping

- [ ] Settings → Server → Download backup gives a zip; restoring it brings everything back
- [ ] Time zone and the 12/24-hour setting are right on events after an edit
- [ ] Notes vault: chores, lists and routines show up as Markdown in Obsidian
- [ ] Guided setup (Run setup again) still runs through cleanly
- [ ] Invites: link and QR join a new phone
- [ ] Updates via Obtainium pick up 0.71.0 for each app build

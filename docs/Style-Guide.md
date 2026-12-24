# FamLogic style guide (master)

One look and one voice on every surface: the web app, the Android apps, the Pebble, and the screens that follow (family displays, the launcher, e-ink, the installable web app). This is the master style document. When it and the code disagree, fix the code, or, if the code is right, change this page in the same pull request.

Where it comes from: the look of the prototype (`Pretendgineering/famlogic-prototype`: its `docs/Style-Guide.md`, `server/web/style.css`, and the Android `Theme.kt`), restated here in this repository's words and tokens. Nothing was copied from its code. The prototype's look is the target (Taylor, 24 December 2026); the rebuild keeps what it added: shared tokens in `contracts/design/tokens.yaml`, Easy Viewing, the 4.5:1 contrast tests, and the permission rules. Colours, sizes, radii and spacing live in the tokens file; this page says how to use them.

What stays from earlier choices of Taylor, and wins over the prototype where they differ: the bottom bar on phones, the tesseract house icon, 48 and 56 unit controls (the prototype used 44), the contrast nudges in the palettes where a text pair needed more than the prototype gave, and the rules in `AGENTS.md` (no emoji in interface text, grab-and-drag, no animated hints).

## 1. Voice

- **Say it short.** A description, hint or empty line is one plain sentence. Details go in the wiki.
- **Plain words a child or grandparent understands.** "Check in", "Hold for SOS"; never "geofence", "authenticate", "sync conflict".
- **Talk to the person:** "Your family has been alerted", not "Alert dispatched".
- **No emoji in interface text.** Emoji belong to people's own icons and nudges.
- **Don't assume one kind of family.** No school, two parents or Monday-to-Friday by default. Examples rotate: "Co-op", "Grandma's", "Practice", "Work".
- **Names:** Map, Chat, Calendar, Tasks, Meals and the rest are named for what they do. Use one name everywhere. ("Plain Labels" in the prototype is the same idea: the plain name is the default here.)
- **Sentence case** for buttons and headings ("Add a chore"). Section labels inside a page are small uppercase (`DUE NOW`).
- **Times and dates** in the person's locale and zone: "2 min ago", "Thu 26", "3:30 PM". `YYYY-MM-DD` only in files.
- Empty, error, loading and offline lines follow `docs/agents/Copy.md`.

## 2. Colour

Every surface takes its colour from the theme's tokens, never a fixed value (exceptions: picture icons and the event colours). Twelve themes, each with a light and dark scheme: Default (a muted Dracula purple), Hobbit Door, Boring Blue, Lofi Cabin, Logic Noir, Suspicious Orange, And Chill, Night Shift, Gamer Mode, Grandma's Couch, High contrast, Hannah's Theme (last). The palette values are the prototype's, nudged only where a text pair fell under 4.5:1 (7:1 in High contrast).

| Token | Use |
|---|---|
| `bg` | the page behind everything |
| `surface` | cards, panels, tiles, sheets |
| `surface-2` | fields, chips, tab tracks, quiet buttons, the inside of a card |
| `text`, `muted` | words; secondary words (times, hints, section labels, inactive rail items) |
| `line` | dividers and outlines |
| `accent` | **actions**: the main button, links, the selected tab underline, focus ring |
| `accent-soft` | tonal buttons, the selected rail or bar item, selected rows, banners |
| `secondary` | **small accents only**: icons in the rail, tiles and section headers, the family name, switches that are on, chosen chips |
| `danger` | deleting and removing, with a warning icon |
| `sos` | SOS only, and "late" |

- One main-colour action per area. Everything else is tonal, outlined or a link.
- Never use `accent` for decoration, or `secondary` for a big fill.
- Check every new screen in light and dark and in one non-default theme.

## 3. Type

- **Headings, names, card titles, the family name:** Liberation Serif, bold (bundled with the app; falls back to Georgia and Times).
- **Body, labels, buttons, fields:** the system sans.
- **SOS:** bold sans, never the serif.
- **Sizes:** the scale in the tokens (title 28, card 20, body 16, hint 14; Easy Viewing 34, 26, 20, 18). A page title is the title size in serif. A card or tile title is the card size, serif bold. Hints are muted at the hint size.
- **Section labels** inside a page or panel: hint size, uppercase, bold, letter-spaced, `muted`.

## 4. Shape, depth and space

- **Soft raised surfaces, never flat boxes.** Cards, panels and tiles have a faint outline and a small shadow:
  - light: `0 1px 2px rgba(35,20,80,.06), 0 4px 14px rgba(35,20,80,.08)`
  - dark: `0 1px 2px rgba(0,0,0,.3), 0 4px 16px rgba(0,0,0,.28)`
  - overlays (sheets, dialogs, menus): one step stronger, `0 8px 30px rgba(35,20,80,.18)` light, `0 10px 36px rgba(0,0,0,.5)` dark. One elevation level per overlay.
- **Radii:** buttons, chips, switches, tabs: fully round. Home tiles and big panels: 22. Cards and sheets: 18. Fields and small cards: 12. Badges: 8. Anything drawn on a shape (outline, edit border, highlight) uses the same radius as that shape.
- **Space:** 4 unit grid. 8 inside a group, 12 between cards and rows, 16 phone margins, 24 on wide pages.
- **Boxes are clearly separate:** each card, panel or row group has its own surface or divider; things that belong together share a grid.
- **Dividers:** `line`, 1px, between items only, never above the first or below the last.
- **List rows:** use the `row-card` class (a small raised card; `row-card selected` for the chosen one). At least the control minimum tall; avatar or icon left; main text, then a muted second line; actions at the right, wrapping under the text on a phone.

## 5. Icons

- 24 unit square, 1.8 stroke, round caps and joins, one family. Material shapes where one fits; FamLogic's own for SOS (a round beacon with an exclamation mark and waves), Chores (a small scroll with two lines) and Steward (two sparkles). It must read at 16px.
- Colour: `secondary` (or `muted`); in a selected rail or bar item, the on-`accent-soft` text colour.
- **Picture icons** for children who can't read yet and for grandparents: literal, colourful drawings. Every new section needs one (`web/src/shell/pictures.ts`; Easy Viewing's rail and bar show them large in place of the line icon).
- Icon-only buttons carry a label for screen readers.

## 6. Components

- **Buttons:** main (filled `accent`), tonal (`accent-soft`), outlined, link (quiet text). Side by side they are one kind and one height. Danger is filled `danger` with a warning icon. Busy buttons lock against double submit.
- **Switches, not checkboxes,** for anything on or off (a pill, `secondary` when on). Checkboxes only for ticking items off a list.
- **Fields:** the label above; `surface-2` fill, no outline until focused (then an `accent` outline); fields in a row share a height.
- **Chips:** pill, a soft outline in `secondary`; chosen chips filled softly. Used for picking among a few values.
- **Tabs:** a pill track in `surface-2` with the chosen tab raised on `surface`. Tabs switch views of one thing; a dropdown picks a setting.
- **Click-to-add lists:** one field per item, "+ Add" under them, a cross beside each; Enter adds the next. Never one big box where people type their own dashes.
- **Blank means hidden:** an empty optional field is not listed. Say it once on the form.
- **Pick, don't retype:** choose an existing person, place or contact from a list.
- **Banners:** `accent-soft` with its own icon per kind (info, warning, error); a warning that changes scope, deletes or notifies others stays clear.
- **Empty states:** one muted sentence saying what belongs here, with Add only where the person may add. No picture, no emoji.
- **Loading:** a still skeleton, never zeros. **Offline:** queued is not saved.
- **Dialogs and sheets:** scroll as a whole; Save is never covered by the keyboard; focus returns where it was.
- **Displays are screens, not people:** a TV or wall panel never gets points, a location or a chat of its own.
- **SOS:** red, held (never tapped) to send, the beacon icon, bold sans.
- **Steward button:** a small round tonal button in a bottom corner of every screen except Chat and Map, only when Steward is on.

## 7. Layout and navigation

**Page frame.** Every signed-in screen is: a page header (the page title in serif, one muted line under it), then panels. The group's name in the serif and `secondary` colour is the Home title. Pages are panels up to 760 wide (a form or a list), Home and Calendar use the full width.

**Wide screens (960 and up) and tablets (600 to 959): a rail on the left.**
- 92 wide, `bg` colour, no border. At the top the FamLogic house icon (40), then one item per place: an icon in a 52 by 30 pill with the label under it in small bold type. The current place's pill is `accent-soft`; hovered is `surface-2`; icons are `secondary`.
- Order: Home, Calendar, Chat, Map, Tasks, then Meals and the other modules the person may use (Safety, Profiles, Maintenance, Trips, Budget, Tools), then a divider, then at the foot: Groups (everything, people and settings), Settings. The rail scrolls on its own if it is long, with its scrollbar hidden, and the foot stays in view.
- A place the person may not view is not listed. The server still decides every action.
- Two or more groups: a group switcher at the top of the page header, not in the rail.

**Phones (under 600): a bar at the bottom** (approved 22 December 2026): Home, Calendar, Tasks, Chat, Groups. Each is an icon over a label; the current one has an `accent-soft` pill behind the icon. Groups opens the full list of everything else, headed by who and what the person can use. 56 tall plus the safe area.

**Android:** the same places. Tabs at the bottom on phones, the rail on the right on tablets (as the prototype did, for thumbs; the web rail stays on the left), real top bars on every screen, an extended "+ Add" button in the corner where a page adds things, bottom sheets for pickers.

**Home** is a dashboard of tiles, not a menu. Tiles are rounded cards (22) with a raised surface:
- A tile header is a 28 round `accent-soft` icon chip in `secondary`, then the tile's name in serif bold.
- Small tiles (1 by 1) are a shortcut: icon, name, a count. 2 by 2 and larger show a live mini version; wide or tall tiles show a strip of the newest items.
- The map tile (when the Map is on) fills its box with an "Open the map" pill in the corner.
- Pages of tiles show a quiet still dot column or row for the page; no animation.
- Arranging is grab-and-drag (see `AGENTS.md`); the edit outline follows the tile radius.

## 8. Motion

Short and calm: the tokens' 120 ms feedback and 200 ms panel changes, ease out. No bounce, no animated hints, no motion that carries meaning alone. Reduced motion means a direct change.

## 9. Accessibility

- 4.5:1 for text in every theme and scheme (7:1 in High contrast), tested from the tokens.
- 48 unit touch targets (56 in Easy Viewing).
- Every icon-only control has a spoken name; colour is never the only signal.
- Easy Viewing scales type and controls one step up, uses large picture icons and keeps everything in the same place.

## 10. Other surfaces

- **Pebble:** colour watches use the person's colour; black-and-white the initial with rings. 6 px from the edges. Time and date in the serif, the rest in Gothic, SOS bold sans.
- **TV launcher and display tablets:** read from across the room, 1.5 to 2 times the phone sizes, the serif for headings, a row of rounded cards moved with the D-pad, low motion, slow layout shifts against burn-in.
- **E-ink:** black and white, weight and outline instead of colour, 2 px outlines in place of shadows, nothing under 14 px.
- **Installable web app:** the web look at phone width with the bottom bar; no hover-only controls.

## 11. Every new module needs its UI everywhere

When a module is built it gets all of these in the same pull request: a rail entry and Groups entry (permission-aware), a Home tile (shortcut when small, mini at 2 by 2), its icon and picture icon, its name, an empty state, its Android screen, and a Steward page entry. Update `web/src/shell/features.ts`, `contracts/tiles.yaml` and this page's order if the place is new.

## 12. Before you ship something visual

1. Light, dark and a second theme.
2. Phone (390), tablet and a wide screen.
3. The big view (Easy Viewing).
4. Labels line up, boxes are clearly separate, dividers only between items, outlines follow their shapes.
5. Words: short, plain, no emoji.
6. A screenshot of the result in the pull request.

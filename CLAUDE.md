# FamLogic: working notes for Claude

Standing design preferences from the project owner. Follow them without being asked again.

## Interaction defaults

- **Rearranging is grab-and-drag.** Anything the person can reorder (tiles, list boxes, bars,
  menus) moves by pressing, holding and dragging it, with others making way live. Don't put a
  "Move…" submenu in its place. Keep a keyboard and screen-reader way to move things as well
  (Alt + arrows, accessibility actions), without visible arrow buttons.
- **Touch and mouse both work.** On the web, use pointer events, not HTML5 drag-and-drop (which
  doesn't work on phones). On touch, a short hold starts the drag, so a quick swipe still scrolls.
- **No animated hints.** Show that there's more (a bar that scrolls, a hidden option) with a
  small, still cue.
- **Phone turned sideways (Home):** things stay where they are on the glass; their contents
  turn to read upright. Don't switch to a different sideways layout.

## Copy

- Present features as they are now. No "this has moved" notices, migration warnings or
  apologetic copy unless asked. Keep real safety and operational warnings.
- Plain words. Say "still being built" only for what truly isn't built.

## Data and privacy

- Tests and checks use made-up families and accounts only. Never real family data.
- Server-side checks enforce every permission; the screen hiding something isn't enough.

## Releases

- When a new release is ready and its checks pass, publish it without asking first.
- The middle version number goes past 99 (0.100.0, 0.101.0...). 1.0 means ready for anyone to use.

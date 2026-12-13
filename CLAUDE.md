# FamLogic v1.0: working notes for Claude

This repository is the clean v1.0 rebuild. The prototype, `Pretendgineering/famlogic-prototype`, is reference evidence only: read it to learn what exists, but never copy its code here.

## The specification comes first

`docs/FamLogic-Rebuild.md` is the master specification.

- Before changing behavior, visual design, settings, permissions, storage, Steward, the API or a supported client, read its orientation, the affected decision and the feature's workspace.
- In the same change, update the affected rules, data contracts, UI states, Steward actions, schema-upgrade notes and `QA-…` checks, and record a review line.
- Never mark a check passed without a dated result tied to a revision and client.
- Never delete owner notes or unchecked owner lines.
- Implementation starts only when Taylor authorizes it (spec §10.5). Each milestone after that needs its own go-ahead.

## Keep the rebuild away from prototype users until cutover

The details are in step 4 of `docs/Repo-Split-Plan.md`.

- Android app IDs end in `.dev`. Use no release signing key, and don't add the `FAMLOGIC_KEY*` secrets.
- GitHub releases are pre-releases only. Never publish `famlogic-watch.pbw` or `famlogic-face.pbw` in a full release.
- The server image is `ghcr.io/pretendgineering/famlogic-v1`, never `famlogic:latest`.
- Use a host port other than 8080, its own volumes, and synthetic test groups only (Cedar and Lake).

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

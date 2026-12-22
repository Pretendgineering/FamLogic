# Pairing a screen to a display (Proposed)

Date: 22 December 2026. Status: **Proposed** (engineering choices under 06B and 06AX; the spec says displays join and an admin approves them, and that display configuration is not permission to pair as a different person).

- **A screen is never an account.** It has its own token, which reaches only `GET /v1/display/screen`. Every account route refuses it, and every screen route refuses an account's token.
- **The screen asks first.** It calls `POST /v1/display-pairing` with no sign-in, shows an eight-digit code and waits. The code works once and for 15 minutes, as for device pairing. At most 200 codes wait at once.
- **A group admin approves.** Entering the code for a registered display needs manage_area. The screen then collects its token once with a secret it kept; the server stores only hashes.
- **One screen per display.** Pairing another replaces the first, which stops at once. Lock and unpair, retiring the display and expiry all end a screen the same way, and it goes back to a code with nothing kept.
- **The screen is sent only what it may show.** Tiles outside its viewer permissions are removed on the server, with no reasons.
- **The page is chosen on the screen.** The schedule and night rules run on the screen in its own time zone, against the shared cases in `contracts/fixtures/display-schedule.json`, so a screen that loses contact keeps following them.
- **Not built:** tile content for a screen (only the clock shows; other tiles say they are still being built for screens), identification at the screen, offline cached content, TV app packaging and the picture frame.

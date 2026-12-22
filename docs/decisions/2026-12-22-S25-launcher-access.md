# Launcher access rules (Proposed)

Date: 22 December 2026. Status: **Proposed** (engineering choices under 06AZ; the spec gives behaviour, not storage or grants).

- **One engine, two languages.** The rules are pure functions in Go and Kotlin and both run `contracts/fixtures/launcher-access.json`, so the server and a phone that is offline agree.
- **Essentials never close.** `org.famlogic.*`, emergency, the dialer and listed essentials are open whatever else says. A guardian's temporary grant beats every other reason. Otherwise every reason that applies is listed, so the person sees why.
- **Conditions fail closed.** A condition on a Timeline block, the Wake Up Clock or a routine that cannot be read keeps the app closed.
- **Overnight windows belong to the day they began.** Extra time is per local day.
- **Levels are said plainly.** `hide`, `launch` and `device` describe how hard a rule is held; the screen never claims more than the device can do.
- **Grants (launcher area).** Adults view, edit rules and answer requests; manage_area registers devices. A managed device needs a subject and nobody manages their own. Allowances need the `screentime` tool turned on. Easy to change in `contracts/capabilities/areas/launcher.yaml`.
- **Offline.** The phone keeps the last snapshot and recomputes locally; local usage merges by maximum so minutes are not counted twice.
- **Not built:** device-level enforcement, true foreground usage, folders on Home, widgets, car mode.

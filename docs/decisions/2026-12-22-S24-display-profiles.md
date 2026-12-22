# Display profiles and shared screens (Proposed)

Date: 22 December 2026. Status: **Proposed** (engineering choices under 06AX and 04A; the spec gives behaviour, not storage or grants).

- **Two records.** A display profile is the editable look (pages, rotation, schedule, dimming, Timeline bar, text scale). A registered display is one screen with its own permissions for an unidentified viewer. A profile can serve many screens; retiring one leaves its screens with none, and they show a neutral clock.
- **Pages reuse the Home grid and tile catalog**, so a page is checked exactly like a Home layout. A profile holds 1 to 12 pages, up to 40 schedule rules, rotation of 5 to 600 seconds and a text scale of 80 to 250 percent.
- **The viewer's rights belong to the screen.** The default allows the calendar, meal plan, weather and timers, and blocks everything else (04A). Personal tiles (`.mine`) and the server, group, vault, budget and health modules can never be placed on a profile or enabled for a screen, whatever its settings say.
- **Preview** shows the profile as the chosen screen's viewer would see it, never with the editor's rights, and says why each hidden tile is hidden.
- **The Timeline bar** can name only a Timeline shared with the group, so a private schedule never reaches a shared wall.
- **Grants (display area).** Adults make and edit profiles; every preset may look. Only manage_area (Group Admin, or granted) registers screens, because a screen's permissions decide what anyone standing at it can reach. Easy to change in `contracts/capabilities/areas/display.yaml`.
- **Not built:** binding a paired device session to a registered screen, remote lock, offline content, identification on the screen, and routine and Timeline content.

# What a screen reads (Proposed)

Date: 22 December 2026. Status: **Proposed** (engineering choices under 06AX and 04A; the spec lists what a display may show, not how a screen with no account reads it).

- **Separate routes, same shapes.** A paired screen's token reaches only routes under `/v1/display/`. Each answers in the same JSON shape as the account route for that module, so the Home tiles run unchanged through a `ScreenApi` that overrides only the read methods.
- **Module first.** A route answers only if the screen's viewer permissions include its module, and the module is not one a screen can never show. Otherwise it is not found.
- **Calendar: the household's own calendar, title and time only.** Only events whose audience is everyone and that are not private appear. Notes and place are always empty. Events shared with selected people never appear. Windows are at most 62 days. Easy to widen later, one place: `calendar.ScreenInstances`.
- **Meals: day, slot, title and servings.** Cooks and recipe links are left out.
- **Not built yet:** board, feed, checklists, shopping, maintenance, family members and the Wake Up Clock (in that order, as asked by the calendar thread), and Timeline blocks on the day bar.

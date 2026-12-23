# Pre-trip reminders: a week before and the day before, on by default

Status: Proposed (the profiles thread, 23 December 2026; not yet seen by Taylor)

The spec lists pre-trip reminders without saying when. Chosen: the trip's maker and named travelers are told once a week before the first day and once the day before, at 07:00 UTC, using the same notifications outbox as every other reminder, so mute and quiet hours apply and no new switch is needed. The notice says the trip's name and the number of days, nothing more, so it is safe on a lock screen. A trip's start is a plain day, so a family far from UTC can be told a few hours early or late.

Easy to change later: the two lead times are constants in `server/internal/trips/reminders.go`.

# Day Profiles as conditions: the clients get times, never the name of a day (Coordinator's choice, Proposed)

Date: 23 December 2026. Status: **Proposed**. Set by the project coordinator on 23 December 2026, not by Taylor. Taylor can change it. The spec (XC-DAYPROFILES) says profiles are conditions in Wake Up Clock and Timelines; it does not say what a device that reads the clock may learn.

- **A wake clock holds times per kind of day** (`kindDays`, by the kind's id; only people who can edit see them). The server works out the next 14 days for the person and sends only the resulting times by date (`resolved`), the same shape as a one-day exception. The name or id of the kind of day a date has is never sent to a child's device, a phone, or a shared screen. Order of precedence: a one-day exception, then the kind of day's times, then the weekday's.
- **A timeline can be followed on a kind of day** instead of the weekday timeline (`kind-assignments`, same permission as the weekday assignment: oneself `create_personal`, anyone else `assign`). What a person is shown is the timeline's own blocks; the kind is not named.
- **Nothing changes for a group with no day profiles.** The new tables are empty, the clock does one small read of an empty table, and the timeline checks for kind assignments only when a person has some.
- **An older client's save keeps what is set**: a wake clock saved without `kindDays` keeps them; an empty object clears them.
- **Retiring a kind of day** stops its times and timelines applying.
- **Not built:** web editors for these times, the Android screen, a window longer than 14 days offline.

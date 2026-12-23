# Tasks get reminders before they are due, with the same kind-of-day option as events

Date: 23 December 2026. Chosen by the coordinator, not yet seen by Taylor; easy to change. Proposed.

- The Tasks spec asks for multiple configurable reminders on a task with a due time. A task now holds up to five, each a number of minutes before the due time, up to a week. None by default.
- They go to the people the task is assigned to, or its owner, once each. A changed due time reminds again.
- Like event reminders, a task may name kinds of day to remind only on or never on, judged for each person on the due date (the UTC date until a time zone is chosen). Unknown kind of day: reminded. A held reminder is shown to the person, never sent, never naming the kind of day.
- Urgent notices, check-ins and Safety never use it.

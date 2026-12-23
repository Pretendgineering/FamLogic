# School calendar import marks days off as overrides

Date: 23 December 2026. Proposed by the builder; easy to change.

- A school calendar file (.ics) is uploaded by someone who may set days for that child. It is read once on the server and not kept.
- Only all-day events that do not repeat count as days off (holidays, breaks, training days). Timed events and repeating ones are left out and counted, because they are not a closed day.
- Each stretch becomes a dated override of the kind the person picks, above the child's weekly rules, so normal school days come from the weekly rule (Monday to Friday) and the calendar only cuts holes in it.
- Importing again replaces the earlier school import for that child and leaves overrides made by hand.
- Fetching a calendar by address, and a read-only calendar layer of each child's days, are later pieces.

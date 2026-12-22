# Android offline banner names only what waits

**Date:** 22 December 2026. **Status:** Proposed, built, for Taylor to veto.

The web's offline banner says changes made offline are kept on the device and sent when the connection returns. On Android only some writes wait today: adding a task, ticking a task or checklist item, and marking a chore done. Editing, deleting, Convert and every other module still need a connection.

Choice: the first line of the Android banner names what waits ("Adding a task, ticking tasks or checklist items and marking a chore done are kept on this device and sent when the connection returns. Other changes need a connection."). The other four lines match the web. Each time another screen starts queueing its writes, that line grows to name it; when all do, it takes the web's wording.

A queued change the server refuses stays on screen with the server's reason and a Dismiss button, so nothing is lost without being seen.

Not done: queueing from the other screens. Each needs its own sender (the server already de-duplicates by change ID), so they come one at a time.

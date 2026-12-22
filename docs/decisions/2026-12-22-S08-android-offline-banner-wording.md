# Android offline banner does not promise a queue yet

**Date:** 22 December 2026. **Status:** Proposed, built, for Taylor to veto.

The web's offline banner says changes made offline are kept on the device and sent when the connection returns, which is true there. On Android the sealed offline queue and its flush on reconnect are built and tested, but no screen puts its writes in the queue yet.

Choice: until screens do, the first line of the Android banner says "Changes you make while offline are still being built to wait on this device. For now, try again when the connection returns." The other four lines match the web. When the first screens queue their writes, the line changes to the web's wording.

Not done: queueing writes from each Android screen. Each screen needs its own sender (the server already de-duplicates by change ID), so they come one at a time, starting with Tasks.

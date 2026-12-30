# Alerts when the app is closed: plan

Status: proposal for review. Nothing here is built. Spec: delivery section (§12.7, channels), OPEN-08 (decided 13 December 2026: Android keeps its own connection, with UnifiedPush as an option; no Firebase, no relay the project runs), the Android background-limits risk row. Checked against main on 24 December 2026.

## What the code does today (confirmed)

- Server: a per-device outbox (`notify`), a Web Push sender with self-made VAPID keys (`push`, a delivery loop every interval, `PUT /v1/push/subscription`, `GET /v1/push/key`), and one server-sent-events stream (`GET /v1/events`) that carries only "group X has a newer change" hints. Neither ntfy nor UnifiedPush exists on the server.
- Web: no service worker, no call to `PushManager.subscribe`, no notification permission request. So a closed browser tab gets nothing, although the server could send.
- Android: no notification code at all (no NotificationManager, no foreground service, no WorkManager, no POST_NOTIFICATIONS permission). A closed app gets nothing.
- Android also lacks a way to fetch its own outbox. The only live channel is the hint stream, which says something changed, not what to tell the person.

## Web: Web Push (the only option that works with the tab closed)

Build: a small service worker; a "Turn on alerts on this device" switch under My notifications that asks permission, calls `PushManager.subscribe` with the server's key and saves it with `PUT /v1/push/subscription`; the worker shows the notification from the payload and opens the right screen on tap. The sender already exists.

Outside services: the browser vendor's push service carries every message. That is Google's service for Chrome and Edge, Mozilla's for Firefox, and Apple's for Safari and home-screen apps on iPhone and iPad. FamLogic runs no relay, and no account or developer key is needed. What each of them can see: that this device got a message, when, and how large; not the contents, which are encrypted for the device (RFC 8291). What is inside the message is only the group, and the category and record id at the preview levels that allow it; never message text. Setting preview to hidden sends just the group.
Limits: iPhone needs the app added to the Home Screen first; a browser that is fully closed can still receive on desktop and Android, but battery savers may delay it. Nothing to decide except to build it.

## Android: option A, a persistent connection (decided, works for everyone)

Build: a foreground service with a visible low-priority notification ("FamLogic is listening"), POST_NOTIFICATIONS permission, an outbox read-and-confirm call on the server (new contract endpoints, optional fields only) so the app can turn a hint into the right notification, notification channels for urgent safety, normal and quiet, and a restart after reboot. Urgent safety alerts use the highest channel priority.
Outside services: none. The phone talks only to the family's own server.
Costs: some battery, a permanent notification, and some makers' phones stop background apps unless the person turns off battery optimisation for FamLogic; the app should say so in plain words and link to the setting.

## Android: option B, UnifiedPush (optional, for families who run a distributor)

Build: the server learns a second kind of subscription (an endpoint address and keys from the distributor app) and sends the same encrypted Web Push message to it; the Android app registers with whatever distributor app is installed.
Outside services: the distributor's server. With a self-hosted ntfy that is the family's own server; with the public ntfy.sh it is a third party who sees the device's address, timing and size but not the contents (the message stays encrypted). Off by default; the person picks the distributor, so FamLogic never chooses a third party for them.

## ntfy as its own channel (spec IDEA-362, for desktops and others)

A subscription type where the server posts to a topic on an ntfy server the group names. Self-hosted: none beyond the family's. Public ntfy.sh: the topic name is the only secret, so it needs a long random topic, and the message should carry no preview beyond what the device's disclosure rule allows. Small to build after UnifiedPush since both post to an address.

## Order suggested

1. Web Push on the web (server done; the least new work, no decision needed).
2. Android persistent connection and the outbox read-and-confirm call (decided; the Android thread owns it).
3. UnifiedPush, then ntfy.

## What may need the owner

Nothing for 1 and 2: they match decisions already made and send nothing outside the family except Web Push through the browser vendors' push services, which is how Web Push works. 3 sends encrypted messages to a distributor the person chooses; the one real choice is whether the app may ever suggest the public ntfy.sh server, or only a self-hosted one. Recommended: never suggest it, let the person type any address.

# Trying the calendar

This guide walks through every calendar feature that works today, using only made-up people. Do it on a copy of FamLogic you started with [Install.md](Install.md), never on a server holding real family data.

## Set up

1. Start the server and create the owner and the Cedar group as the install guide shows.
2. Make a second person: Groups, Invite, choose a role, and open the link in a private window.

## Events and repeats

1. Open Calendar, choose a calendar, and add an event. Try Month, Week, Day and Agenda.
2. Make it repeat weekly. Change one date, then cancel another. The rest should not change.

## Sharing

1. Open the calendar's Sharing and give the second person View. Sign in as them: they see events but cannot add.
2. Raise them to Contribute, then Edit. Check what each level adds.
3. Make a private calendar. The second person must not see it or its events anywhere, including feeds and CalDAV.

## Invitations and reminders

1. In the event editor, invite the second person. As them, answer from the strip above the calendar. Try one date of a repeating event.
2. Add a reminder. It arrives within five minutes of its time, once.

## Download, feeds and following

1. Download an event or a calendar as .ics and open it in another calendar app.
2. Feeds: make a private link, subscribe a calendar app, then stop the link and confirm the app stops updating.
3. Follow a calendar: paste a public .ics link. Private and home-network addresses must be refused.

## Calendar apps (CalDAV)

1. Calendar apps: make an app password. In DAVx5, iPhone or Thunderbird, use your server address and your username with that password.
2. Change an event in the app and see it in FamLogic, and the other way round. A view-only calendar must refuse changes.
3. Stop the app password and confirm the app is locked out.

## Guests without an account

1. In an event, choose Guests without an account and make a link with a short expiry.
2. Open it in a private window. Answer, add guests, and download the .ics.
3. Revoke the link: the page must say it is not available.

## Not built yet

RSVP deadlines, proposed times, conflict hints, the birthday layer, hour-grid week and day views, drag to move, and Android calendar screens.

Report anything that differs from this guide as an issue, with the step number.

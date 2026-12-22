# Checks that need a real phone or TV

An emulator or a unit test cannot prove these. Each is a short list of steps to follow once there is an app to install. Until a step has been done on real hardware, its QA check stays unmarked.

## Launcher (S25, QA-LAUNCHER)

Use a spare Android phone or tablet and a test group with a child account (the Cedar test group).

1. Install the Launcher debug build (`org.famlogic.launcher.dev`). Press Home and choose it as the default home app. Check that Home returns to FamLogic after every other app.
2. Sign in as a guardian, register the device for the child and set a rule: close the games app after 30 minutes a day. Sign out.
3. Choose the child on the device. Open the games app from the drawer, from a recent-apps card and from a notification. Check that each way is stopped once the time is used, and that the closed screen says why.
4. Set a bedtime two minutes ahead. Check that the calm page appears, that the dialer and an emergency call still open, and that the screen dims where the phone allows.
5. Turn on airplane mode. Check that the last rules still hold, and that minutes used while offline are counted once the phone is back online.
6. Check true screen time: use an allowed app for ten minutes and compare the minutes shown with the phone's own Digital Wellbeing figure. A difference of more than a minute is a bug (usage is estimated from launch times today).
7. Ask for more time on the child's phone and approve it from a guardian's. Check that it opens within a minute and ends on time.

## Shared screens (S24, QA-DISPLAY, TV-01)

Use a TV with a browser or an Android TV, and a Group Admin account.

1. On the TV open `https://<your server>/#/screen`. Check the code is readable from across the room.
2. In Groups, Family Display, choose the screen, enter the code. Check the TV shows its pages within five seconds.
3. Press the remote's left and right keys, and Enter. Check that pages change and that Enter pauses and resumes.
4. Set a time rule and a night mode for ten minutes ahead. Check the page switch and the dimming happen on time in the TV's own time zone.
5. Choose Lock and unpair. Check the TV goes back to a code within a minute and shows nothing private.
6. Turn the server off for ten minutes. Check the TV keeps running its pages and shows a quiet note, then recovers.

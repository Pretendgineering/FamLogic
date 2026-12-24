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
8. Look (style guide, 24 December 2026): the app list rows are raised with a faint shadow, Pin and Favourite are easy to hit with a thumb, section headings read as small capitals, and the Apps and Folder tiles on Home have the round icon and serif name like the other tiles. Check in light, dark and one other theme, and in the big view.

## Shared screens (S24, QA-DISPLAY, TV-01)

Use a TV with a browser or an Android TV, and a Group Admin account.

1. On the TV open `https://<your server>/#/screen`. Check the code is readable from across the room.
2. In Groups, Family Display, choose the screen, enter the code. Check the TV shows its pages within five seconds.
3. Press the remote's left and right keys, and Enter. Check that pages change and that Enter pauses and resumes.
4. Set a time rule and a night mode for ten minutes ahead. Check the page switch and the dimming happen on time in the TV's own time zone.
5. Choose Lock and unpair. Check the TV goes back to a code within a minute and shows nothing private.
6. Turn the server off for ten minutes. Check the TV keeps running its pages and shows a quiet note, then recovers.
7. Look (style guide, 24 December 2026): from across the room the page text is easy to read, the tiles are raised cards, "Who is here?" and the page name sit under the tiles and not over them, and dates read like "Sun, Dec 27". On an Android TV also open the server address screen with the remote: the field and the buttons show a clear outline on whatever is selected, and Cannot reach the server shows two buttons.

## Immich on a picture frame (S24, QA-MEDIA)

Use a real Immich with a shared album of at least 200 pictures, a server you can restart, and a paired screen.

1. As a Server Admin, in Server Admin Mode, open the Server page and confirm "Addresses for Immich pictures" is empty. In Family Display, add the Immich shared link. Check it says the address is not allowed yet and the server's log shows no call to Immich.
2. Allow the Immich host (its name or address, no port). Add the link again. Check it is added and no page, error or log line shows the share key.
3. In the screen's settings tick Photos and the Immich source. Check the first picture shows within a few seconds and further pictures follow while it plays. Press the remote's keys and check the day bar stays visible.
4. Check a screen that was not given the source shows nothing from it, and that an album you did not tick on the first screen is not shown.
5. While the frame is playing, untick the source for the screen. Check the next picture is not from Immich within a minute and the last one disappears.
6. Tick it again, then take the host off the Server page list. Check pictures stop and that the Immich address cannot be added again until it is listed.
7. Repeat the allow and revoke steps by deleting the source. Check unrelated FamLogic albums keep playing throughout.
8. Look at the server's responses and logs for the share key; there must be none.

## Identifying at a shared screen (S24, QA-DISPLAY)

Use a paired TV or screen and two accounts in the Cedar test group (one adult, one child).

1. Under Family Display, set a PIN as each account (4 to 8 digits). Check "1234" is refused. In the screen's settings turn on the PIN option and save.
2. At the screen choose "Who is here?". Check both first names are offered and nobody without a PIN is.
3. Enter a wrong PIN five times. Check the sixth try with the right PIN is refused for about five minutes, from any screen.
4. Enter the right PIN. Check only that person's own open tasks show, with nothing from other people, and that a child sees no more than on their own phone.
5. Leave the screen alone for the idle time. Check it returns to the shared view and none of the person's tasks remain. Touch it during the countdown and check the time is extended, but never past ten minutes.
6. Press Done and check the same. Remove the PIN on a phone while identified and check the screen returns to the shared view within seconds.

## Android TV app (S24, TV-01)

Use an Android TV or Google TV device (or a TV box) and the debug build of FamLogic TV (`org.famlogic.v1.tv.foss.dev`).

1. Install the APK and open FamLogic from the TV's app row. Check it shows in the row with its banner, and asks for the server address, readable from across the room.
2. Type the address with the remote and connect. Check the screen shows a code, and pair it from Family Display.
3. Press left and right and the centre button on the remote. Check pages change and the centre button pauses and resumes. Check the day bar stays visible while pages rotate.
4. Press Menu or Settings. Check the server address can be changed. Turn the server off for ten minutes. Check the TV shows the page's quiet note or the retry screen, then recovers.
5. Leave the TV on overnight with a night mode. Check the dimming runs on time and the TV does not go to its own screensaver while a page shows.
6. Choose Lock and unpair in Family Display. Check the TV goes back to a code and shows nothing private.

## Map and location sharing (S19, QA-MAP)

Use two real phones signed in to two accounts of one test group (one will share, one will look), with location turned on in each phone's settings. Use made-up names only.

1. On the sharing phone open Groups, Map. Check that sharing is off, that no location prompt has appeared, and that the screen says nobody can see where you are.
2. Turn on "Share my position with this group", choose the other account and a precision, and save. Check that the screen now explains why FamLogic needs the location, and that nothing is asked until you press "Allow location".
3. Press "Allow location" and choose "While using the app". Check that the banner "Sharing is on" appears, that "Position sent at" shows within a minute, and that the other phone shows "Sharing now" with the right place and battery.
4. Walk about 100 metres. Check the other phone's position moves within two minutes and is blurred to the precision you chose (a rough area when approximate, only the city when city).
5. Leave the Map screen and turn the screen off for five minutes. Check the other phone shows "Last seen" and not a live position: this slice reads location only while the Map screen is open.
6. Press "Pause for an hour". Check the other phone stops getting positions and the sharing phone says so, then resume.
7. Add a private zone around where you are standing using "Use where I am now for the zone". Check the other phone sees nothing, or only the words you chose, while you are inside, and the usual precision once you leave.
8. In the phone's own settings, remove the location permission, then reopen Map. Check the screen offers "Allow location" again and sends nothing, with no crash.
9. Turn the phone's location switch off. Check the screen says it could not find where the phone is, and nothing wrong is shown to the other phone.
10. Sharing while the app is closed (background location) is a separate choice and is not built yet; when it is, add its steps here: it must ask separately, show a permanent notification while it runs, and stop at once when sharing is switched off.

## Launcher: new day's rules (S25)

1. On a managed child phone, give tomorrow's kind of day a stricter bedtime than today's. Leave the phone on past midnight with the launcher open. The bedtime shown follows the new day within a minute of midnight.
2. Turn the phone's data off, cross midnight, then turn it on. The new day's rules arrive without opening the app again.
3. Change the phone's time zone to one whose date differs. The rules refresh and the bedtime follows the new local day.
4. Restart the phone after midnight. The launcher shows the new day's rules on first open.

## Launcher: Apps and Folder tiles (S25)

1. As the Launcher, edit Home and add an Apps tile. Pressing it opens the app list. At the larger sizes it shows how many apps are open and the favourites.
2. Add a Folder tile, name it, and tick three apps, one of them an app a grown-up has closed. Pressing the folder lists the three. The closed app shows why it is closed and offers to ask; pressing it never opens it.
3. On a device that can only hide shortcuts, the closed app is left out of the folder.
4. Uninstall one of the folder's apps. It disappears from the folder without an error.

## Picture frame tile on Android Home (S24)

1. Add a Picture frame tile on a phone signed in as a member who can see at least two albums. It shows one picture and changes to the next after the chosen seconds, with no fade or slide.
2. Set it to show the whole picture, then to shuffled. The picture is no longer cropped, and the order changes.
3. Sign in as a member who can see no albums. The tile says "No pictures to show".
4. Turn off the connection. The tile says "Loading" for a picture it cannot fetch and carries on when the connection is back.


## Upcoming events widget on another launcher (XC-ANDROID)

1. On a phone with another launcher, add the FamLogic Upcoming events widget. It asks whether to show event titles. Leave it ticked: the next events appear with Today, Tomorrow or the day, and the time in the phone's style.
2. Add a second widget and untick the box. It shows only the times, and the first widget is unchanged.
3. Sign out of FamLogic. At the next update both widgets say to sign in and show no events.
4. Sign in as a member who may not see a calendar's events. Those events never appear.
5. Turn the phone dark. The widget turns dark. Remove a widget and add another: it asks again.

## Tasks and chores widget on another launcher (XC-ANDROID)

1. Add the FamLogic Tasks and chores widget. It asks whether to show task titles. Leave it ticked: your open tasks and chores appear, overdue first, then by due time, with those that have no due time last.
2. Add a second widget and untick the box. It shows only when each is due and whether it is a task or a chore.
3. Tick a task off in FamLogic. At the next update it leaves the widget. A task assigned to someone else, a checklist and a routine never appear.
4. Sign out of FamLogic. At the next update the widget says to sign in and shows nothing. Turn the phone dark: the widget turns dark. Tap the widget: FamLogic opens.

## Shopping lists widget on another launcher (XC-ANDROID)

1. Add the FamLogic Shopping lists widget. It asks whether to show the items. Leave it ticked: what is still to buy on the shopping checklist appears in list order, and a ticked item is not shown.
2. Add a second widget and untick the box. It says only how many items are left to buy.
3. Tick an item off in FamLogic. At the next update it leaves the widget. With nothing left it says Nothing to buy.
4. Sign out of FamLogic. At the next update the widget says to sign in and shows nothing. Tap the widget: FamLogic opens.

## Routines widget on another launcher (XC-ANDROID)

1. Add the FamLogic Routines widget. It asks whether to show routine titles. Leave it ticked: routines under way show how many steps are done, then the routines you may start show ready to start. A reference routine never appears.
2. Add a second widget and untick the box. It shows only how far each is.
3. Finish a routine in FamLogic. At the next update it leaves the under-way lines. Sign out: the widget says to sign in and shows nothing. Tap it: FamLogic opens.

## Quick Add widget on another launcher (XC-ANDROID)

1. Add the FamLogic Quick Add widget. It says only Quick add. Tap it: FamLogic opens with Quick add ready. With FamLogic already open, tapping it brings the same screen forward and does not open a second copy.
2. Sign out and tap it: FamLogic asks you to sign in first, and Quick add opens once Home is showing.

## Timers widget on another launcher (XC-ANDROID)

1. Start a timer in FamLogic, then add the FamLogic Timers widget. It asks whether to show timer names. Leave it ticked: the timer appears with its name and counts down by itself.
2. Add a second widget and untick the box. It shows only the time left.
3. Pause the timer in FamLogic. At the next update the widget says Paused with the time left. Cancel it: it leaves the widget at the next update.
4. Let a timer run out with the widget on screen. Known limit: the widget keeps counting past zero until it next updates or FamLogic is opened.

## Daily Timeline widget on another launcher (XC-ANDROID)

1. With a timeline assigned to you, add the FamLogic Daily Timeline widget. It asks whether to show what is planned. Leave it ticked: it shows Now and Next with the block's label and the next one's start time.
2. Add a second widget and untick the box. It says only that something is planned now and when the next one starts.
3. Known limit: the widget updates about every 30 minutes and when FamLogic opens, so it can be a little behind when a block ends. Remove your timeline assignment: at the next update the widget says there is no timeline for today.

## Cameras on a shared screen (S24 and S33)

1. Register a camera that gives a still picture. Give the kitchen screen a Cameras tile, tick Cameras for that screen, and allow the camera for that screen under Cameras, Who can view. The kitchen screen shows the camera's name and a picture that updates at the chosen interval.
2. The living room screen, with the same tile but no permission for the camera, says "No cameras to show".
3. Take the camera's permission back for the kitchen screen. Within one update the picture is gone and the camera's name too.
4. Turn the camera off. The tile says there is no picture right now and recovers when the camera is back.
5. Leave the screen's page. Nothing from the camera stays in the browser's storage or cache.

## Car screen rules (S25)

Not yet tried on a real car or head unit. When one is available: set the car screen's profile in Screen time, then check that with no driver chosen only the most restricted view shows; that choosing a driver and confirming parked opens maintenance, fuel and the driver card; that moving at walking pace or faster closes them again; that a notification shows a count without its words. QA-LAUNCH car checks stay unmarked until then.

Parked-only screens: with a vehicle chosen in the car profile, confirm parked as a chosen driver. Maintenance, Fuel and Driver card appear with that vehicle's lines only (a private line such as the VIN never shows). Start moving or reconnect the head unit: all three disappear at once and do not come back until parked is confirmed again. A sign-in that may not see fuel shows no Fuel section and no hint of one.

Trips: save a trip on a phone with one person told. On the car screen, parked with a driver chosen, the trip shows Go, tell nobody and a second button naming the person. Go, tell nobody: that person sees nothing. Start another and use the second button: they see that you left, and your ETA if you chose it, and never a position. While driving the section says it is closed unless the car profile opens Rides. I have arrived ends the trip.

- Send to screens (S24-T22): on a real TV or tablet screen, send a message from Family Display and see it appear large within about ten seconds; start quiet time and see the dim clock; end it early and see the screen return. Not yet done on real hardware.

- Picture PIN (S24-T23): set a picture PIN under My PIN for shared screens, then on a real TV or tablet choose that person and press the pictures with a finger and with the TV remote; check the pictures are big and distinct across a room and the wrong-tries lock still applies. Not yet done on real hardware.

- Picture icons in the app list (S25-T12): on a real phone with a child's launcher, open the app list and see each app's own icon, bigger in Easy Viewing; a closed app is dimmed and says Closed in words; the list scrolls smoothly with 100 or more apps. Not yet done on real hardware.

- Screen theme on a TV (S24-T24): on a real TV, choose a theme and light or dark for a profile, see the paired screen wear it, then press Menu and see the server-address screen wear the same theme; unplug the network and see the cannot-reach-server screen wear it too. Read both from across the room. Not yet done on real hardware.
- App placement (S25-T13): on a real managed phone, hide an app and put another on Home from Screen time; check the hidden app leaves the app list and search, the Home app leads the list with "On Home", the dialer stays reachable even if hidden, and taking the placement away returns the person's own choices. Not yet done on real hardware.

- Kids' tablet screen (S24-T25): on a real tablet paired as a shared screen that names two children, check each child sees only their own name and their own tasks after their PIN or pictures, a grown-up and the other child are not offered, and the tablet returns to its shared view when left alone. Not yet done on real hardware.
- Device on-ramp (S25-T14): on a real phone, a naturally landscape tablet and a TV box, with a fresh install (and again after clearing the app's data), check you are asked what the device is before the server address and sign-in, then after sign-in asked about the Home app, and that Android's confirm box appears. Press Home and see which app opens. At the top of Groups (Settings), This device, choose the Home app (to another launcher and back) and change what the device is. Turn the device through all four sides on Home, the app list and Car Home: the picture must always read upright with nothing turned by hand. Not passed: never run on a device.

- TV first-time setup (S24-T26): on a real TV with a remote, a fresh install shows "Set up this TV"; type the address with the remote, press OK on Connect, and see the pairing code; enter it on the web under Family Display and see the day view. Check every button is reachable with the arrows and the text reads from across the room. Not passed: never run on a TV.

- Device setup polish (S25-T14): on a real phone, landscape tablet and TV box, check each device type is one whole card you can press, two across on the tablet, with the FamLogic name and Step n of m. Pick A child's tablet, sign in as a grown-up, and add the tablet for a child (and check the server's refusal reads clearly when you add one for yourself). Pick A TV or shared family screen, type the server address, and check the pairing code shows straight away inside the launcher, then enter it on the web and see the day view. Not passed: never run on a device.

- Hand-over of a child's tablet (S25-T14): on a real tablet, sign in as a grown-up, add the tablet for a child, and check you are signed out and the sign-in screen appears. Then turn the network off before the sign-out and check it waits and says so; close the app right after adding and reopen it, and check it still signs you out. On another device, open My devices and check the tablet's sign-in is gone. Not passed: never run on a device.

## Updating the app from your server (S35, 06BD)

Use a phone with an installed FamLogic test build (`org.famlogic.app.dev`) signed with the same key as the build on your server (any build from a release made by the release workflow), and a server whose image carries a higher build. Nothing here can be proven in a unit test: the checks and the hand-off are tested, but what Android does with them is not.

1. Install an older release from GitHub (not through Obtainium). Open Settings, Updates. It should say a newer version is on your server and show the notes. It should not offer anything if the server's version is the same.
2. Tap Update. Android should ask once for "Install unknown apps" for FamLogic; allow it and go back. The download bar should move, then Android should show its own confirmation, or none. Note which: Android 12 and later may skip it when FamLogic installed itself, and an app installed by the browser or Obtainium is not that case.
3. After it finishes, open the app: the version should be the new one and the data still there (signed in, same group).
4. Turn on "Install updates automatically". Plug the phone in and leave it idle with the screen off. Release a still newer build to the server, wait a day or run the job from the developer tools, and check whether the update installed without a prompt. Write down the Android version and which installer installed the app: that decides whether Android stays quiet.
5. Install the same older release with Obtainium. Open Settings, Updates: it should say Obtainium looks after updates and show no Update button. Tap "Update here instead" and update; then check Obtainium still shows the app as installed without complaint.
6. Build a server whose app is older than the phone's. Settings, Updates should say the server has an older version and offer nothing. The same screen on the launcher app should behave the same way for its own package.
7. Damage test: change one byte of the APK in the server's `/apps` folder (keep the size). Tap Update: it should say the file did not match and change nothing.
8. Take away the connection halfway through a download: it should say it cannot reach the server, and leave no half file behind.


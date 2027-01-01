# 3. Apps: the main app, and one Launcher app with tablet, display and TV modes

> **Names.** "FamLogic" means the original app, this repository (`Pretendgineering/FamLogic`). "FamLogic Rebuild" means the clean rebuild, `Pretendgineering/famlogic-rebuild`, kept as read-only reference. Below, "the prototype" means FamLogic and "the rebuild" means FamLogic Rebuild.

Marks: **[fact]** read in code/decisions; **[inferred]** my reading; **[proposal]** my suggestion. Paths are in `Pretendgineering/FamLogic` unless noted.

## What the owner wants
- Two apps: **the main app** (a person's phone/tablet app) and **the Launcher app**, a device's home screen that runs as a **tablet, a display or a TV**, chosen at **first-time setup** and **changeable in settings** (30 Dec).
- 24 Dec: first-time setup must be a nice on-ramp where you choose the device type (TV, kids' tablet, etc.) as part of sign-in. Changing the launcher must be **easy to find** (the owner could not find the setting in the prototype even after clearing the app's data). **Don't carry over the prototype's auto-rotate bug (off by 90 degrees).**
- From the standing design notes (`CLAUDE.md`): phone turned sideways on Home, things stay where they are on the glass, contents turn upright; no different sideways layout.

## A. What the prototype has today [fact]
- **One Gradle module `android/app`, three flavors** (`app/build.gradle.kts`): `foss` (main app, id `io.github.pretendgineering.famlogic`), `google` (same id, adds Play services extras), and `tv` = **FamLogic Launcher** (id suffix `.tv`, version suffix `-launcher`, source sets `src/foss` + `src/tv`). So a launcher install lives beside the app. Release assets: `famlogic.apk`, `famlogic-google.apk`, `famlogic-launcher.apk`, `famlogic-tv.apk` (legacy name; TVs update in place), plus Pebble `.pbw` files. About 30,000 lines of Kotlin, mostly in `main`; the launcher activity `src/tv/.../TvActivity.kt` is a single ~2,000+ line file.
- **The Launcher already has modes** (`LauncherModes.kt`): `tv`, `display` (shared screen), `kids` (a child's tablet), `tablet` (one person's own), `phone`. First start suggests one from the device (`LauncherDevice.suggest`: leanback/TV UI -> TV; touchscreen >= 600dp -> tablet, which asks whose it is; else phone) and offers the rest in order (`ModePicker` in `TvActivity.kt`). A TV set up before modes existed becomes TV silently.
- **Changing mode**: `Settings -> Look and Feel -> This Device -> Change mode` (`Settings.kt` `LauncherModeCard`) and a mode list inside the TV's Settings; it calls `LauncherDevice.forgetEverything` (server removes the device, local sign-in/settings/tiles/cached pictures wiped) and starts setup again. That is why it is hard to find and heavy: it is buried and destructive. [fact + inferred cause]
- **Server side** (`launcher_mode.go`, `launcher_apps.go`, `display_access.go`, `screen_time.go`): a display/kids tablet is a `Member` with `Display=true` and `LauncherApps{Mode, ForChildren, Installed, Places, Home, Screen}`. `PUT /api/launcher/{id}/mode` (parents/admin only), `reset` returns a pairing code that restores the same display's mode, children, apps and settings. Per-display access levels edit/view/off for calendar, todos, chores, routines, meals, Steward (`displayParts`). Kids' tablet = sees the display's shared things plus its own children's chores/routines/lists/events, never a grown-up's or another child's. Screen time rules, bedtime, ask-for-more-time exist.
- **Pairing**: main app joins by invite link/QR or sign-in; displays join with a 6-character code from the console (`Devices -> Pair a family display`); younger children by one-time code.
- **Launcher + app on the same phone**: when signed in as the same person the Launcher shares location and gets alerts and the app stops doing both (no duplicates) [fact, wiki Family-display].
- **Rotation** [fact + inferred]: the main app has `Upright.kt` / `RotationController.kt` implementing "stay put on glass, content turns upright" for Home (keeps natural orientation via `SCREEN_ORIENTATION_NOSENSOR`, follows the accelerometer, ignores upside-down). The Launcher's `TvActivity` is declared `android:screenOrientation="landscape"` in `src/tv/AndroidManifest.xml`. **My inference of the 90-degree bug**: a tablet in Tablet/Kids/Phone mode held upright is forced into landscape, so the screen looks rotated 90 degrees, and two different rotation mechanisms disagree. I did not reproduce it; verify on a real tablet.

## B. What the rebuild learned [fact; `Pretendgineering/famlogic-rebuild`: `docs/decisions/2026-12-24-S25-device-onramp.md`, `2026-12-23-S24-android-tv.md`, `2026-12-30-S25-parent-pin.md`, `docs/RealPhoneChecks.md`, `docs/status/S24-displays.md`, `S25-launcher.md`]
- **Device on-ramp (24 Dec)**: before sign-in (so it survives clearing app data) the Launcher asks once what the device is: *my phone or tablet; the same, easy to read; a child's tablet; a TV or shared screen*. Then offers making FamLogic the Home app (Android confirms). A **"This device" card at the top of the first Settings page** shows both and changes either. Changing the type clears the child's-tablet choice and its held rules. A grown-up can add a new child's tablet from the tablet itself and is then signed out before the child signs in (hand-over survives app close or lost network). The choice to use a child's tablet without rules is only offered to a Group Admin. Setup shows the app's house mark. **Nothing about the choice is stored on the server for permissions: permissions never depend on device type.** **No hand rotation or screen lock anywhere, enforced by a test.**
- **Display vs person**: a shared screen is a device with its own unidentified-viewer permissions, paired by an 8-digit code a Group Admin enters (the screen can also show a join QR, approval always needed), locked and unpaired from the same console screen; optional personal PIN / picture PIN to identify at the screen and complete one's own tasks (off by default).
- **TV**: the rebuild's TV app is a thin full-screen web view of the server's `#/screen` page (one code path with the web screen, to stay consistent) with D-pad keys mapped; "needs a real TV" for remote keys, wake, recovery.
- **Kids' tablet**: guardian rules (default, daily total, bedtime, school hours, always-open apps, per-app minutes), launcher as HOME app with a single gate for every way to open an app, closed-app screen with reasons and ask buttons, offline rules from last snapshot, a **family parent PIN** (5 min unlock, 5 wrong tries lock 5 min, each use audited) to change the device or arrange apps, "What does Sam see?" preview, picture icons on by default for younger children, wake-up clock sunrise, car mode (not carried as default; see writeup 4).
- Gradle layout there: `app`, `launcher`, `tv`, `core` (API client + design system), `feature/*`. The owner's rule: "consistency across platforms is the top rule."

## C. Target for the prototype [proposal]

### C1. Two apps, clear jobs
| | Main app (`famlogic`) | Launcher (`famlogic-launcher`) |
|---|---|---|
| Is | A person's FamLogic on their own phone or tablet, normal app icon | A device's home screen / shared screen; can be HOME |
| Signs in as | A person (password, invite, or code for a younger child) | A person (My tablet/phone, Kids' tablet via child) or a **device** (Display, TV) paired by code |
| Modes | none | **Tablet, Display, TV** (see C2) |
| Shares | everything the person has | same screens, via shared code |
Keep both as flavors of the same codebase for now (today's setup). Splitting into Gradle modules (`core`, `app`, `launcher`) is a later cleanup, not a first step.

### C2. The three modes the owner named, and where the prototype's five fit
- **Tablet** = prototype `tablet` + `kids` (+ `phone`): a sub-question "Whose is it?": *me* / *a child (one or several)* / *the family (shared)*. The kids' options and the parent PIN live under this branch. This keeps the owner's three-mode picture and the existing server `Mode=kids` value (don't rename stored values; map in the app).
- **Display** = prototype `display`: a shared screen on the counter/wall. Not a person; paired by code.
- **TV** = prototype `tv`: remote-driven, leanback, apps row along the bottom.
Suggested default from hardware, as today (`LauncherMode.suggest`), but always shown for confirmation. [Decided, see E.]

### C3. First-time setup flow (one flow, same on all three) [proposal; drawn from the rebuild's on-ramp]
1. Welcome with the house mark. 2. "What is this device?" Tablet / Display / TV (hardware suggestion first). 3. Server address (TV: typed without `http://`, app probes https then http; Android needs cleartext allowed in debug/home network only, release needs https per the owner's earlier answer). 4. Join: Tablet: sign in or invite, then "whose?"; Display/TV: show the pairing code and QR, a grown-up approves in the console. 5. Offer "make FamLogic the Home app" (explain it can be undone in Android settings). 6. Land on that mode's home.
This must happen **before sign-in** and persist what the user chose, so clearing data repeats it from step 1 rather than leaving a broken half state.

### C4. Changing mode: easy to find, safe
- A **"This device" card at the top of Settings** (first page), plus on TV/Display a clear "Device" entry in the remote-friendly settings. Shows current mode and Change. Also reachable from the setup screen's footer ("Not the right device type?").
- Changing a mode does what the prototype does now (sign this device out of its role, forget local data, server removes the display record or keeps it for re-pair) but **say plainly what will be lost** before it does, and for Kids/Display require the parent PIN or a Group Admin sign-in so a child can't change it. Keeping the same display name on re-pair restores its settings (already works).
- The owner's reported failure: after clearing the app's data they could not find the setting. Cause [inferred]: the picker appears only when no mode is stored, and "This Device -> Change mode" is only reachable after sign-in inside Look and Feel. Fix = steps 2 and above.

### C5. Rotation (do not carry the bug) [proposal]
- One rule per mode, in one place, tested:
  - **Phone/Tablet (own or child)**: follow the device normally (sensor). Home (main app and Launcher) uses the existing "stay put, contents turn upright" behaviour from `Upright.kt` only where `CLAUDE.md` says (phone Home). No `landscape` lock on tablet modes.
  - **TV and Display**: landscape fixed (the screen's natural orientation on a TV); on a wall tablet in Display mode follow sensor and lay out for both.
- Replace the hard `screenOrientation="landscape"` on `TvActivity` with a runtime request chosen by mode. Add a JVM test that asserts which orientation each mode requests, and a **real-tablet check** (rotate 4 ways in each mode). Rebuild did "no hand rotation anywhere, enforced by a test" (`S25-T14`): copy that idea.

### C6. Code shape [proposal]
- Done 31 Dec 2026: `TvActivity.kt` (3,186 lines) is now a small activity plus one file per screen in the `launcher` package (`src/launcher`). It is split by what each part shows, not by mode, because a kids' tablet, a family display and a TV share the same board. Keep one `LauncherDevice` for mode state.
- Server: keep `LauncherApps.Mode` and endpoints. **Don't make permissions depend on the mode** (rebuild rule): a Kids mode only chooses the *preset and rules* of the child's membership; Display access uses the display policy (editor/view/off per part) which maps onto writeup 1 as a "device" principal with a Display preset (view calendar etc.), never an admin.
- Pairing/QR: reuse the prototype's code pairing; rebuild added a 10-minute single-use join QR shown on a screen with mandatory approval, worth taking.

## D. Testing [proposal]
- JVM (Robolectric) screenshot tests for each mode's setup and home, with large text and dark; unit tests for `suggest`, mode persistence after clearing, the change-mode confirmation, and orientation per mode.
- Server tests for mode PUT permissions (parents only), reset/re-pair restoring settings, kids-tablet visibility rules (never another child's or grown-up's data).
- **Needs a real phone/tablet/TV** (nothing in either repo proves these): HOME-app handover, rotation, remote keys, kids' app blocking and screen time, wake/sleep, recovery after server off. The rebuild's checklist is `docs/RealPhoneChecks.md` (in the rebuild repo).

## E. Decided (31 Dec 2026)
1. **Four builds from two apps**: FamLogic and FamLogic Launcher, each in a standard edition and a Google Edition. In the build these are two independent choices (`app`: phone or launcher; `edition`: foss or google), so section A's three flavors no longer apply.
2. The Launcher is set up as a **Kids' tablet**, a **Family Display** or **Android TV**, and nothing else. "My tablet" and "My phone" are removed: a person uses the FamLogic app. So the Launcher is always a shared device, its modes live in `src/launcher`, and nothing in `src/main` knows the Launcher exists. This replaces choice E2.1 below.
3. **Version numbers**: the middle number goes past 99 (0.100.0, 0.101.0...). 1.0 means ready for anyone to use.

4. **Built 31 Dec 2026:** the Launcher asks what the device is for in that order and only suggests an answer for a TV. Which way up the screen is belongs to the mode alone (`LauncherMode.turns`, applied in one place, `TvActivity.followMode`): a TV stays wide, everything else follows how it's held, and the board stacks its panels when upright. The landscape lock that section A suspected is gone. Tests cover each mode; a real tablet still has to confirm it.
5. **Built 1 Jan 2027 (step 7):** setup is three pages: what the device is for, joining the family, and the Home app (`Setup.kt`). "This device" heads the Launcher's Settings with the mode and the Home app, each with a button to change it (`ThisDevice.kt`, `HomeApp.kt`). A test reads the Launcher's source and fails if anything but `TvActivity` turns the screen. Joining still uses the display code; the rebuild's join QR is not built.
6. **Still needs real devices:** turning a tablet all four ways in both tablet modes, a TV updating in place, choosing and un-choosing the Home app, and the remote.

## E2. Decided (30 Dec 2026, owner said yes)
1. **Tablet / Display / TV**, with the kids' tablet as part of Tablet mode (the "whose is it?" question). Keep the stored `kids` value on the server.
2. **Device modes live only in the Launcher.** The main app has no mode setup, only a hint to get the Launcher for this device.

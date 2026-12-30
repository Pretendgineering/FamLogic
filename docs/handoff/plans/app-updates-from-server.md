# App updates from the server: plan

Status: proposal for review. Nothing is built or published yet. Spec: REQ-08 (server-hosted update checks and downloads must not assume silent installation), 06BD Updates, `device.install` (match package and trusted signer, never silently switch variants).

## What the owner gets

- Open the FamLogic app on a phone and it says "A newer version is available from your server" with release notes in plain words and an Update button.
- The server always offers the app version that was built with it, so the server and app can't drift apart.
- Updates ask first. A switch in the app, off by default, lets the person turn on automatic updates.

## 1. Where the server gets the app file

The release workflow already builds the four APKs. Change the order so the Android jobs run first, then build the server image with the signed APKs copied inside (`/apps/`) and a small `apps.json` next to them: package id, product, edition, versionName, versionCode, size, SHA-256 of the file, SHA-256 of the signing certificate, and release notes text. Reason: the app and server of one release are then the same unit, nothing is downloaded at install time, and it works on a home network with no internet. Cost: about 15 MB per APK, 60 MB for all four, in the image.

Not chosen: the server fetching from GitHub (needs internet, can drift, makes the server a proxy for outside files) and a separate download step in the installer (two things to keep in step).

A plain `docker compose build` from source has no APKs, and the server then says "this server has no app files" and offers nothing. A Server Admin can also turn serving off.

## 2. What the server offers, and to whom

- `GET /v1/app-update?package=<id>&versionCode=<n>`: for a signed-in device. Answers with whether a newer build of that same package exists, its version, size, hash, notes, and a download link. It only ever answers for the asked package id, so a FOSS app is never offered the Google edition and the launcher is never offered the app.
- `GET /v1/app-update/file/<package>`: downloads the APK, signed-in devices only, with range support. Rate limited. Contract first in `contracts/openapi.yaml`, clients regenerated.
- Every member may check. Whether a member's app may install is the person's own choice on their device, not a server permission. A Server Admin sees on the Server page which app builds the server carries and can switch serving off.
- Compatibility: `apps.json` says the oldest app the server still talks to, so an old app is told "update needed" instead of failing oddly.

## 3. How the app checks the file before installing

1. The server's answer is only a hint. The real protection is Android: it refuses to update an app with an APK signed by a different key, so a wrong or tampered file cannot replace FamLogic.
2. Before asking Android, the app checks: SHA-256 equals the hash in the answer (catches a damaged download); the file's package id equals its own; its versionCode is higher than the installed one; and its signing certificate equals the certificate of the app already installed (read from the installed package and from the downloaded file). Any mismatch deletes the file and says "this file did not match, nothing was changed".
3. On plain `http` (debug builds at home) a person on the same network could swap both the answer and the file; check 2 still stops them, because they cannot sign with our key. Release builds will require https as already decided.
4. The server never installs anything on its own, and the app never installs a file it did not download itself from the server the person signed in to.

## 4. Installing, asking first, and Obtainium

- The app declares `REQUEST_INSTALL_PACKAGES` and `UPDATE_PACKAGES_WITHOUT_USER_ACTION`. The first time, a plain-words screen explains why and opens Android's "Install unknown apps" setting for FamLogic. Without that permission the app still shows "update available" and gives the file link to open in the browser.
- Default: the app shows the Update button; tapping it downloads, checks and hands the file to Android, which may still show its own confirmation (older Android always does). A progress and result line, and a plain failure line, follow Copy.md.
- "Install updates automatically" is a switch, off by default. When on, the app installs without asking, but only when the phone is idle and charging, never in the middle of a person using it, and Android decides whether it can stay silent. Confirmed against the Android docs: no prompt appears only on Android 12 and later, when the installer is updating itself or is the app's installer of record, and the app targets a recent enough API level (ours do); otherwise Android asks, and the app handles that.
- The app updates itself. The launcher is a separate app: FamLogic can update the launcher quietly only if FamLogic installed the launcher in the first place; otherwise the launcher updates itself the same way, with the same switch.
- Obtainium: Obtainium keeps working unchanged because the GitHub pre-releases stay. The app reads who installed it (`getInstallSourceInfo`). If that is Obtainium, the app says "Obtainium looks after updates for this app" and shows the version the server has, but its Update button is hidden unless the person asks to switch over, so two updaters never fight. Both route to the same file with the same signature.
- A device the person manages for someone else (a child's tablet) uses a Server Admin or guardian setting later; not in this first build.

## 5. Order of work, each a separate pull request

1. Release workflow: Android first, APKs and `apps.json` into the image; workflow fails if `apps.json` disagrees with the release version (the version check from PR 648 extends to it). No publishing.
2. Server: contract, serving, Server page line, tests (right package only, other edition refused, unknown version, serving off, signed-out refused).
3. Android: check, notes screen, permission explanation, download, the four checks, install, switch for automatic updates, Obtainium detection; unit tests for the checks, and an emulator run that installs a newer APK over an older one.
4. Docs: Install guide section, spec 06BD built note, review records.

## Needs an owner answer

- Is the switch for automatic updates per person on their own phone (my proposal), or can a group admin turn it on for devices they manage?
- Is it fine that dev builds carry all four APKs (60 MB larger image)? Alternative: only the app and launcher of one edition chosen at build time.

## Not decided here, only noted

The TV app (android/tv) would join the same list when it ships. An update never happens before a successful backup is a rule for server updates (06BD) and is separate from this.

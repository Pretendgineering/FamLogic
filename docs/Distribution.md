# Distribution plan

How families get the FamLogic apps, now and later. Signing and the release build are in [Releasing](Releasing.md).

## Where things stand

- Every version bump on `main` publishes a GitHub release with two apps, each in a standard edition and a Google Edition: FamLogic (`famlogic.apk`, `famlogic-google.apk`) and FamLogic Launcher (`famlogic-launcher.apk`, `famlogic-launcher-google.apk`). All are signed with the one release key. `famlogic-tv.apk` is a copy of `famlogic-launcher.apk`, only so TVs that update by that name keep updating.
- People install by hand from the release page, and stay updated with Obtainium.
- No app store lists FamLogic yet.

## The options

| Route | Effort | Who it suits | Catches |
|---|---|---|---|
| GitHub releases + Obtainium | Done | Anyone comfortable sideloading | Two apps to install (Obtainium, then FamLogic) |
| IzzyOnDroid | Small | F-Droid users | Ships our own signed APK, so installs from GitHub and Izzy update each other |
| F-Droid (main repo) | Medium | F-Droid users | Builds from source and signs with F-Droid's key unless we set up reproducible builds; the Google build can't go there |
| Google Play | Large | Most families | Developer account, a review per release, and Play policy on background location, which needs a written justification and a video |
| Served by your own FamLogic | Small to medium | Self-hosters who'd rather not send family to GitHub | Needs the server reachable from phones (it already is) |

## Recommended order

1. **IzzyOnDroid.** Request inclusion with the GitHub repo. Nothing to change in the build: Izzy picks up `famlogic.apk` from each release. Add the Izzy badge to the README.
2. **Served by your own FamLogic** (below). The best fit for a self-hosted family app: the person setting up the server sends one link to everyone.
3. **F-Droid main repo**, once the build is reproducible (pinned toolchain, no build timestamps), so F-Droid can publish our signature. Only the FOSS build qualifies.
4. **Google Play**, last, and only the Google build. Steps when the time comes:
   1. Create a Play developer account (one-off fee, identity check).
   2. Write the privacy policy page (no ads, no selling, no training; data stays on the family's server) and host it on the project site.
   3. Fill in the Data safety form: location, messages and photos go only to the server the family chooses.
   4. Background location declaration: explain that location sharing and fences are the app's core purpose, with a short screen recording of turning it on.
   5. Upload with Play App Signing, keeping our key as the upload key so sideloaded and Play installs can update each other (Play supports this when you provide the existing key).
   6. Start in internal testing, then closed testing (Play requires a set number of testers for a while for new personal accounts), then production.
   7. Add a CI step that uploads each release's `.aab` to the internal track.

## Served by your own FamLogic

Two ways to do it. Either one gives a family a page like `https://famlogic.example.com/get` with the apps and plain install steps.

### A. Built into the server (preferred)

- A new public page at `/get` (no login): the three apps with their version, size and certificate fingerprint, a QR code of the page itself, and step-by-step sideload and Obtainium instructions with pictures.
- The server checks the latest GitHub release once a day (off by default for families who keep the server offline; on when the admin switches **Serve the apps** on in Settings).
- It downloads each new APK into the data folder, checks its signature matches the release key's fingerprint before offering it, and keeps the previous version too.
- Links are plain downloads from the family's own server, so phones never contact GitHub.
- Obtainium can track the page directly (its "HTML" source finds the newest `.apk` link), so updates still arrive by themselves.
- The join QR code and the invite page link to `/get` for anyone who doesn't have the app yet.

### B. A small separate container

For people who'd rather keep the FamLogic server untouched, or serve the apps to several families from one place.

- A tiny image (static file server plus a fetch script on a timer, a few MB) with one volume.
- Every few hours it checks the latest release, downloads new APKs, verifies the signing certificate against a fingerprint set in its environment, and swaps them in.
- It serves the same install page as option A, with the same Obtainium instructions.
- Put it behind the same reverse proxy as FamLogic, for example at `apps.example.com`.

Option A is less to run and is the one to build first; B can reuse its page and checks later.

## The install page's steps (both options)

1. On the phone, open the page and tap **FamLogic** (or **FamLogic for Google phones**).
2. When Android asks, allow your browser to install apps.
3. Open the downloaded file and tap **Install**.
4. For updates without thinking about it: install Obtainium, tap **Add app**, and paste this page's address.
5. On a TV: install **Downloader** from the TV's store, enter this page's address, and pick **FamLogic Launcher**.

## Open questions

- Whether `/get` should show the TV app to everyone or only from a display pairing.
- Whether Play is worth the review overhead for a self-hosted app.

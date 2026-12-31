# Splitting FamLogic into a prototype repo and a clean v1.0 repo

> **Record only.** This is the 13 December 2026 plan, with the names used then. Since 31 December 2026 the original app is `Pretendgineering/FamLogic` (called `famlogic-prototype` below) and the rebuild is `Pretendgineering/famlogic-rebuild` (called `famlogic` below). Don't follow the steps as written.

Owner decision, 13 December 2026: the current repository becomes **`Pretendgineering/famlogic-prototype`**, and a new **`Pretendgineering/famlogic`** holds the clean v1.0 rebuild described in `docs/FamLogic-Rebuild.md`. No prototype code moves to the new repo.

## Why the order matters

GitHub treats repository names case-insensitively, so `famlogic` and `FamLogic` are the same name. After a rename, GitHub redirects the old URL to the renamed repo, **but only until a new repo takes the old name**. From then on, every link to `github.com/Pretendgineering/FamLogic` opens the new repo. That includes links built into prototype apps already installed:

| Where | What it points at |
|---|---|
| `android/.../WatchSettings.kt` lines 41–42 | `releases/latest/download/famlogic-watch.pbw` and `famlogic-face.pbw` |
| `android/.../Settings.kt` line 620 | `SOURCE_URL` |
| `pebble/app/package.json`, `pebble/face/package.json` | `releases/latest` |
| `README.md` line 32, `docs/Releasing.md` line 72 | Latest release and the Obtainium source |
| `docs/Pebble-App-Store.md` line 27 | Pebble store listing source |
| `server/web/index.html` lines 20, 198 | Source link |
| `server/wiki/Home.md`, `Roadmap.md`, `Architecture.md` | Source, commit history and licence links |
| `server/geocode.go`, `nearby.go`, `weather_alerts.go` | User-Agent sent to map and weather services |

The rebuild will eventually use the same Android app IDs and signing key, so phones can upgrade in place. Until cutover, prototype users' Obtainium entries must therefore never see a rebuild APK as the latest release.

The steps below handle this. First the rename, which is safe on its own because GitHub forwards the old links while no repo has the old name. Then a last prototype release with updated links. Then the new repo, which publishes only pre-releases until cutover.

---

## Step 0 · Save the specification

The specification exists only in a temporary cloud session.

- [x] Commit `docs/FamLogic-Rebuild.md` and this file to the branch `claude/exciting-carson-o8gso2` and push. The release workflows run only on pushes to `main` (and on pull requests), so pushing a branch publishes nothing.
- [x] They also reach prototype `main` with the step 2 pull request, as a record. Their working home is the new repo (step 3).

## Step 1 · Rename the current repo

- [x] GitHub → `Pretendgineering/FamLogic` → **Settings → General → Repository name** → `famlogic-prototype` → **Rename**.
- [ ] Check what carried over automatically: releases, Actions secrets (`FAMLOGIC_KEYSTORE_B64`, `FAMLOGIC_KEYSTORE_PASSWORD`, `FAMLOGIC_KEY_ALIAS`, `FAMLOGIC_KEY_PASSWORD`), issues, and the `ghcr.io/pretendgineering/famlogic` package.
- [ ] Leave the image name alone. `server.yml` builds `ghcr.io/<owner>/famlogic` from a literal name, so prototype installs using `famlogic:latest` keep updating.
- [ ] On every computer with a clone:
  ```sh
  git remote set-url origin https://github.com/Pretendgineering/famlogic-prototype.git
  git remote -v
  ```
- [ ] Re-point each Obtainium entry to `https://github.com/Pretendgineering/famlogic-prototype`.
- [ ] Update the source URL on the Pebble app store listings (`docs/Pebble-App-Store.md`).
- [ ] Optional: set the repo description to “FamLogic prototype (0.x), maintenance only.”

## Step 2 · Last prototype release with updated links (after renaming, before step 3)

On prototype `main`, as an ordinary release. The new links work as soon as step 1 is done:

- [ ] Replace `github.com/Pretendgineering/FamLogic` with `github.com/Pretendgineering/famlogic-prototype` in every file listed in the table above.
- [ ] Bump the version (for example 0.99.20 and `versionCode` 154 in `android/app/build.gradle.kts`, plus the server version) and push to `main`. CI builds the server image and the signed APKs.
- [ ] Check that the release page has `famlogic.apk`, `famlogic-google.apk`, `famlogic-launcher.apk`, `famlogic-tv.apk`, `famlogic-watch.pbw` and `famlogic-face.pbw`.
- [ ] Update the household's phones, TVs and watches to this release.

Installed copies older than this release keep the old links. They keep working through GitHub's redirect until step 3; after that, step 4's pre-release-only rule keeps them safe.

## Step 3 · Create the new `famlogic` repo

This is the moment the old URL stops redirecting. Do it only after steps 1 and 2, once the household's devices run the step 2 release.

- [ ] **New repository** → owner `Pretendgineering`, name `famlogic`. Choose private while building, or public from the start; the prototype is AGPLv3 and the v1.0 goal is a public release. No template, and leave GitHub's starter files unticked.
- [ ] First commit, with no workflows yet:
  - `LICENSE`: GNU AGPLv3, same as the prototype
  - `README.md`: one paragraph saying what FamLogic is, that v1.0 is being built, and a link to `famlogic-prototype` for the current app
  - `docs/FamLogic-Rebuild.md` and `docs/Repo-Split-Plan.md`, from the branch saved in step 0
  - `CLAUDE.md`: the prototype's standing design preferences, plus the “ready-to-adopt project instruction” from §3 of the specification
  - `.gitignore`
- [ ] **Settings → Branches**: protect `main` (pull requests required, no force pushes).
- [ ] Install the Claude GitHub App on the new repo (github.com/apps/claude → configure → repository access), so Claude Code sessions can use it. Start new Claude Code sessions on `Pretendgineering/famlogic`. Sessions set up for the old name may now point at the new repo.

## Step 4 · Keep the rebuild away from prototype users (until cutover)

| Thing | Rebuild during development | Why |
|---|---|---|
| Android app IDs | `io.github.pretendgineering.famlogic.dev` and `…famlogic.tv.dev` | Install alongside the prototype; no accidental upgrades |
| Signing | Debug or a separate test key; **don't add the `FAMLOGIC_KEY*` secrets yet** | A stray build can't install over a household's prototype |
| GitHub releases | **Pre-releases only.** No asset named `famlogic-watch.pbw` or `famlogic-face.pbw` in a full release | Old prototype apps and Obtainium follow `releases/latest`, which skips pre-releases |
| Server image | `ghcr.io/pretendgineering/famlogic-v1` (or tags like `edge`), never `famlogic:latest` | `famlogic:latest` stays the prototype until cutover |
| Ports, volumes, data | A different host port (not 8080), its own volume and vault, synthetic Cedar and Lake fixtures only | Never point both versions at one writable vault (spec §10.3) |
| Workflows | Add CI (tests) first; add publishing only when M2 needs a device build | Nothing publishes by accident |

## Step 5 · Cutover (later, needs its own approval)

Only after the release gates in 05C pass and Taylor approves the release:

- [ ] Run the migration rehearsal and dry run from the spec (05A, 05B, §10.3).
- [ ] Switch the rebuild to the production app IDs (`io.github.pretendgineering.famlogic`, `.tv`) and add the `FAMLOGIC_KEY*` signing secrets to the new repo, so phones upgrade in place.
- [ ] Give the new repo write access to the `famlogic` package (package settings → Manage Actions access), then publish v1.0 as `famlogic:latest` and as a full GitHub release.
- [ ] Publish a last prototype release only if its links need to point anywhere new. Then disable the prototype's publishing workflows and archive `famlogic-prototype` (**Settings → Archive**).

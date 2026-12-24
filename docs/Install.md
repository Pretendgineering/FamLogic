# Installing FamLogic at home

This guide takes you from a computer with Docker to a running FamLogic server that is backed up and that you have proved you can restore. Follow it in order. It uses the Docker Compose file in `deploy/`.

**Where this stands.** FamLogic 1.0 is still being built and nothing is released. Use this guide to try an install, to rehearse backup and restore, and to keep a test household. Do not put real family data on it until the owner approves the 1.0 release. Until a test image is published, the server image is built on your computer from this repository. Once one is published, the one-line install below uses it.

## Quick install (published test image)

When a test build has been published, one line installs it, and the same line updates it later:

```sh
curl -fsSL https://raw.githubusercontent.com/Pretendgineering/FamLogic/main/deploy/install.sh | sh
```

It needs Docker with the Compose plugin. It makes `~/famlogic`, makes a random setup password (saved in `~/famlogic/.env`, readable only by you), starts the image `ghcr.io/pretendgineering/famlogic-v1` on port 8090, waits until it is ready and tells you the address. Running it again pulls the newest image and restarts, keeping your data and keys. Read the script first if you like: it is `deploy/install.sh`. Then carry on at step 4 below (steps 1 to 3 build from source and are not needed). The image runs on x86-64 and ARM64.

**Android test apps.** Each test build is a GitHub pre-release with the apps attached (`famlogic-app-foss-…apk`, `famlogic-app-google-…apk`, and the same for the launcher) and a `SHA256SUMS` file. To get updates automatically, add `https://github.com/Pretendgineering/FamLogic` in Obtainium, turn on "Include prereleases", and set the APK filter to `famlogic-app-foss` (or the one you want). These are debug builds with application IDs ending in `.dev`, signed with one development key, so they may talk plain `http` to a server on your home network. They can be installed next to the old prototype app. Release builds (after 1.0 is approved) require `https`; see [`RemoteAccess.md`](RemoteAccess.md).

## What you need

- A computer or home server that stays on, with Docker Engine 24 or newer and the Docker Compose plugin (`docker compose version` works). x86-64 and ARM64 (a Raspberry Pi 4 or newer, or an ARM NAS) are both supported: the server is plain Go with no C code, CI builds it for ARM64 on every change, runs its tests and the restore drill on a real ARM64 machine, and the published image has an ARM64 build. It has not been run on a Raspberry Pi or NAS of your own yet.
- Git, to fetch the code and later to update it.
- About 2 GB of free disk for the build, and room for your data.
- A place away from that computer to keep backups and the recovery kit (another computer, a USB drive, a cloud drive you trust).

## 1. Get the code

```sh
git clone https://github.com/Pretendgineering/FamLogic.git
cd FamLogic/deploy
```

## 2. Choose a setup password

First-run setup is guarded by a password so nobody else on your network can claim the server first. Pick at least 12 characters. It is asked for once, during setup, and never again. Without it the server still starts, but setup stays turned off.

```sh
export FAMLOGIC_SETUP_PASSWORD="choose at least 12 characters"
```

## 3. Start it

```sh
docker compose up --build -d
docker compose ps          # State should say running (healthy) after about 30 seconds
curl http://localhost:8090/readyz
```

The first build takes several minutes. FamLogic listens on port 8090 (set `FAMLOGIC_HOST_PORT` to use another; avoid 8080, which the old prototype uses). Your data lives in two Docker volumes: `famlogic_v1_data` (the database, vault and daily backups) and `famlogic_v1_keys` (the encryption keys). They are kept apart on purpose. The server's log is also kept as one file a day in the `logs` folder of the data volume for 14 days, with passwords and keys taken out (the image has no shell, so read them from the volume on the host).

## 4. Set up the first account

Open `http://<the computer's address>:8090` in a browser, enter the setup password, and create the first admin and the first group. Setup works once.

## 5. Save the recovery kit

Right after you create the account, the page asks you to save the recovery kit. The kit holds the keys that open your backups, locked with a passphrase you choose. **Without it, a backup cannot be opened after a disk failure.**

1. Choose a passphrase of at least 12 characters, type it twice, and type your account password to confirm it is you. The kit file downloads.
2. Move the file somewhere safe, then choose it on the next screen. FamLogic checks that it opens and holds this server's keys, and only then lets you carry on.

Keep the file and the passphrase in two different places, away from this computer. Write the passphrase down; nobody can recover it for you.

If you closed the page before finishing, or set the server up before this step existed, make the kit from the command line instead:

```sh
read -rs FAMLOGIC_KIT_PASSPHRASE; export FAMLOGIC_KIT_PASSPHRASE   # type 12 or more characters, then Enter
docker compose exec -T -e FAMLOGIC_KIT_PASSPHRASE server /famlogic kit export > recovery-kit.json
```

## 6. Backups

**Daily backups are automatic.** The server writes a sealed backup into the data volume's `backups` folder once a day (it catches up if it was off) and keeps the newest 14. Change that with `FAMLOGIC_BACKUP_KEEP` in the compose environment; `0` turns it off. These backups sit on the same disk as the data, so they protect against mistakes, not a dead disk.

**Send copies away from the computer.** Open Groups, then This server, then Copies of your backups: add a folder on another disk, a mounted network share or a USB drive, an SFTP server (a NAS, another computer), or S3-compatible storage (Backblaze B2, Wasabi, MinIO and others). Copies are sealed before they leave, so the place holding them cannot read them. For SFTP, create the folder on the server first; FamLogic records the server's key when you add it and refuses a different one later. For storage over the internet use an https address. FamLogic copies the newest backup there every day, opens the copy to prove it works, and keeps the newest 14. To mount a drive in Docker, add it under `volumes:` in `deploy/docker-compose.yml`, for example `- /mnt/backup:/backups/usb`, then use `/backups/usb` as the folder. Or copy one by hand at least weekly (this is the copy that saves you):

```sh
docker compose exec -T server /famlogic backup --stdout > famlogic-$(date +%F).flbk
```

Move that file to your other place. It is sealed with the backup key, so it is useless without the kit. To take one at any time into the data volume instead: `docker compose exec server /famlogic backup`.

A backup holds the database and the vault and attachment folders (the readable notes, uploaded files and profile photos). It does not hold the encryption keys (the recovery kit has those) or the settings in `.env` (keep a copy of that file with the kit). Backups made before the vault existed hold the database only and still restore. The restore drill (run in CI on x86-64 and ARM64) makes a shared task note in the vault, an uploaded photo and an album photo, backs up, restores onto an empty host and checks each comes back; the installer drill in CI does the same with a photo. The recovery kit is separate and is only needed once, unless you rotate keys.

**Check your backups from the browser.** Sign in as the first admin, open Groups, and use the This server card (it asks for your password again). It shows the newest backup, whether the recovery kit is saved, disk space and anything that needs attention, and Check newest backup opens the newest backup and tests it. Do that after the first daily backup. The server also does it by itself about once a month and warns on that card if a month goes by without a check.

## 7. Try a restore before you need one

The Docker commands in this guide are run on every change by the `install guide steps run in Docker` check, using made-up data. Do this once now, and again after big changes. It never touches your running install.

**Quick proof, no Docker needed** (builds the server and uses made-up data on two empty folders):

```sh
cd ..                       # the repository root
tools/ops/restore-drill.sh
```

It ends with `RESTORE DRILL PASSED`.

**A real rehearsal with your own backup**, as a second stack with its own volumes and port:

```sh
cd deploy
export FAMLOGIC_HOST_PORT=8091 FAMLOGIC_KIT_PASSPHRASE   # the passphrase from step 5
docker compose -p famlogic-drill run --rm -T -e FAMLOGIC_KIT_PASSPHRASE server kit import < recovery-kit.json
docker compose -p famlogic-drill run --rm -T server restore - < famlogic-YYYY-MM-DD.flbk
docker compose -p famlogic-drill up -d
```

Open `http://<address>:8091` and sign in with your usual account. Then remove it: `docker compose -p famlogic-drill down -v`.

## 8. Restoring for real (the disk or computer is gone)

On the new computer, do steps 1 and 3 first only as far as installing Docker and fetching the code, then:

```sh
cd FamLogic/deploy
export FAMLOGIC_KIT_PASSPHRASE                                  # type your passphrase
docker compose run --rm -T -e FAMLOGIC_KIT_PASSPHRASE server kit import < recovery-kit.json     # puts the keys back
docker compose run --rm -T server restore - < famlogic-YYYY-MM-DD.flbk
docker compose up --build -d
```

Restore refuses to run until the keys are in place, and refuses to overwrite an existing database; restore only onto a fresh install. After a restore, reminders and notifications stay on hold so the revived server does not send out old alerts. Sign in, check that your people and records look right, then release the hold from the This server card (Release reminders and notifications), or:

```sh
docker compose exec server /famlogic release-outbound
```

## 9. Updating

```sh
cd FamLogic
docker compose -f deploy/docker-compose.yml exec -T server /famlogic backup --stdout > before-update.flbk
git pull
docker compose -f deploy/docker-compose.yml up --build -d
docker compose -f deploy/docker-compose.yml logs --tail 20 server     # shows the new version and database schema
```

The server upgrades its database on start and takes a recovery point first (kept in the data volume's `db/recovery` folder). Updates only go forward: a newer database refuses to start on an older program. To go back after a bad update, stop it, check out the earlier version with `git checkout <earlier version>`, restore the `before-update.flbk` backup onto a fresh data volume (step 8), and start it. Read the notes of any update before pulling it.

## Apps from your server

The published image carries the Android apps of the same release, and a Server Admin sees them under This server, Apps from this server, where serving can be switched off. A phone asks the server only about the app it already has, and is never offered another edition or the launcher. A server started from source carries no apps. The app's own update screen is still being built; until then use Obtainium or download the files from the GitHub release.

## 10. Reaching it from outside the house

By default FamLogic speaks plain `http` on your home network, which is fine for a browser and for debug builds of the Android app on that network. Anything outside the house, and every Android release build, needs `https`. Put a reverse proxy that handles certificates (Caddy, Traefik, nginx Proxy Manager, or a tunnel you trust) in front of port 8090, bind FamLogic to the computer only (`ports: ["127.0.0.1:8090:8090"]` in `deploy/docker-compose.yml`), and set `FAMLOGIC_PUBLIC_URL` to the public address, for example `https://famlogic.example.test`. The step-by-step guide is [`RemoteAccess.md`](RemoteAccess.md).

Never forward port 8090 straight from your router without `https`.

## TrueNAS and other NAS systems

Anything that runs Docker Compose can run FamLogic from `deploy/docker-compose.yml`. On TrueNAS SCALE, use its Custom App (YAML) screen with the same service, with these changes: build the image on a computer with Docker (`docker compose -f deploy/docker-compose.yml build`) and push it to your own private registry, or load it with `docker save` and `docker load`, because the Custom App screen cannot build from the repository; replace the two named volumes with host paths on two **separate** datasets (one for `/data`, one for `/keys`), so a snapshot or replication of the data dataset never carries the keys; and make both folders writable by user 65532, which is who the server runs as. Other NAS software with a Compose or container screen works the same way. This has not been tried on a real TrueNAS machine, so treat the steps as a starting point and tell us what differs.

## Trying FamLogic first with the demo

The demo is a made-up family (Jules, Sam, Robin and Pat of Cedar) on a throwaway server, for looking around before you commit, and for screenshots. It uses its own volumes and port 8091, so it cannot touch a real install:

```sh
docker compose -f deploy/demo/docker-compose.yml up --build
```

Open `http://localhost:8091`. The page says it is a demo and shows the sign-in names; the password for all four is `demo-password-cedar` (made up, protects nothing). The demo starts from the same four people and a few tasks every time it starts: `docker compose -f deploy/demo/docker-compose.yml restart` puts it back. It sends no notification, reads no outside calendar, takes no backups and cannot be released from its hold. It refuses to start on a data folder that has files in it but is not a demo folder, so setting `FAMLOGIC_DEMO` by mistake on a real install changes nothing. Stop it and remove its volumes with `docker compose -f deploy/demo/docker-compose.yml down -v`.

## Day to day

| Task | Command (from `FamLogic/deploy`) |
|---|---|
| See what is happening | `docker compose logs -f server` |
| Check health | `curl http://localhost:8090/readyz` |
| Stop, keeping data | `docker compose down` |
| Start again | `docker compose up -d` |
| Delete everything, data and keys included | `docker compose down -v` (cannot be undone) |

## If something goes wrong

- **Setup says it is turned off.** `FAMLOGIC_SETUP_PASSWORD` was unset or shorter than 12 characters when the server started. Set it and run `docker compose up -d` again.
- **The server will not start and names a missing key.** The `famlogic_v1_keys` volume is gone or empty. Import the kit (step 8, first command) onto an empty key volume.
- **`cannot start` mentions a migration or a newer database.** You are running an older program on newer data. Update to the newer version, or restore a backup taken before the update.
- **Port already in use.** Set `FAMLOGIC_HOST_PORT` to a free port.

## How close is this to a real home install?

Ready: building and running, first-run setup with the recovery kit step, daily backups, off-box copy, clean restore onto a fresh host and rehearsal of it, updating with an automatic recovery point. Still to come under the operations slice: the kit step on the Android setup screen, the rest of the admin console (updates, connected devices, restore drills), backup bandwidth limits and monthly isolated restore tests, a published image so no local build is needed, a TrueNAS path, and the guided remote access walk-through. Backups cover the database, the vault and the attachment folder.

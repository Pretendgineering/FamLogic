# FamLogic

A self-hosted family hub: location sharing, chat, chores and more, on your own server. No cloud, no ads, no Google required.

## Features

- **Map:** family map, SOS, check-ins, fences, trips ([guide](server/wiki/Thereabouts.md))
- **Chat:** family, group and one-to-one chat with photos and voice ([guide](server/wiki/Chitchat.md))
- **Chores:** chores with optional stars, stored as Markdown (Obsidian-friendly)
- **Family feed:** the day's timeline, one swipe from Home
- **Assistant:** a family assistant, and scoped API keys for your own AI agent ([guide](server/wiki/Vault-Guide.md))
- **Roles:** parents, grandparents, older and younger children, each with their own controls. A younger child sees only the chores given to them by name: "everyone" on a chore leaves younger children out (so their list isn't full of the family's jobs), and chores for them are assigned directly
- **Devices:** Android phones and tablets, Pebble watches, Index 01 ring, web console

Coming: calendar, lists, routines, meals, TV launcher. See the [roadmap](server/wiki/Roadmap.md).

## Install

**Server** (Docker, amd64 or arm64):

```sh
curl -O https://raw.githubusercontent.com/pretendgineering/famlogic/main/docker-compose.yml
# set ADMIN_PASSWORD in docker-compose.yml
docker compose up -d
```

Open `http://<server>:8080` and log in. For phones away from home, use a VPN (Tailscale, WireGuard) or HTTPS behind a reverse proxy (read timeout 60 s+).

**App:** install `famlogic.apk` (or `famlogic-google.apk`) from the [latest release](https://github.com/Pretendgineering/FamLogic/releases/latest). Obtainium works for updates.

**Family:** in the console, **Family → Invite someone**, and send the link or QR code.

## Settings

| Variable | Default | |
|---|---|---|
| `ADMIN_PASSWORD` | *(required)* | Console admin password |
| `FAMILY_NAME` | `Family` | |
| `PUBLIC_URL` | auto | Set if invite links come out wrong |
| `PUID`, `PGID` | `65532` | Run as your user (for a host vault folder) |
| `VAULT_DIR` | `/data/vault` | Markdown notes folder (also choosable in Settings; this wins if set) |
| `OVERPASS_URL` | OpenStreetMap | Where "find shops and schools near home" asks (`off` to switch it off) |
| `VOICE` | on | `off` disables speech |
| `BACKUP_DAYS` | `7` | Daily backups in `/data/backups` |
| `REPORT_TO` | built into the image | Where "Report a problem" goes (an email address) |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `SMTP_FROM` | *(optional)* | Mail settings for sending reports (port `587` by default). Without them, the server delivers straight to the report address's mail server |

More options: [Architecture](server/wiki/Architecture.md#server-settings).

**Update:** `docker compose pull && docker compose up -d`. Everything lives in `/data`.

**Backup and restore:** Settings → Server → Download backup gives one zip of everything (people and settings, chats with photos and voice clips, the feed, and the notes vault). Restore a backup there too: the server keeps what was there in `/data/backups/before-restore-…` and restarts. To move the vault to a folder outside the container: download a backup, set `VAULT_DIR` to the new mount, restart, then restore. (A zip saved as `/data/restore.zip` is also restored at the next start.)

## Build

```sh
cd server && go test ./... && go run .
cd android && ./gradlew assembleFossRelease
```

## Docs

For developers: [Style guide](docs/Style-Guide.md), the [weekly look-over](docs/Maintenance.md), [Releasing](docs/Releasing.md) and the [Pebble App Store listing](docs/Pebble-App-Store.md), and how modules connect: [Connected design](docs/Connected-Design.md).


The [wiki](server/wiki/Home.md). Every server also writes it into the notes vault as `_FamLogic/`, so it opens in Obsidian.

## License

[AGPLv3](LICENSE). Third-party fonts, models and data are credited in [Architecture](server/wiki/Architecture.md#credits).

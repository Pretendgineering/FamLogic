# FamLogic

A self-hosted family hub: location sharing, chat, chores and more, on your own server. No cloud, no ads, no Google required.

## Features

- **Map:** live family map, SOS, check-ins, fences and trips ([guide](server/wiki/Map.md))
- **Chat:** family, group and one-to-one chat with photos and voice ([guide](server/wiki/Chat.md))
- **Calendar:** day, week and month views, recurring events, and two-way sync with your phone's calendar
- **Chores, lists and routines:** with optional stars and rewards, all kept as Markdown notes (Obsidian-friendly)
- **Meals:** a week planner, recipes and a pantry
- **Home care and vehicles:** upkeep reminders for the house and the cars
- **Family meetings:** a simple agenda and slides ([guide](server/wiki/Meetings.md))
- **Steward:** a family assistant you can type or talk to. Run a model on your own server or a computer at home, use your ChatGPT plan, or pick a cloud provider ([guide](server/wiki/Steward.md))
- **Roles:** parents, grandparents and children, each with age-appropriate controls
- **Alerts that can wait:** put a chore, reminder or question off for an hour or until tomorrow, right from the notification
- **Morning summary:** your own day in one notification, at the time you choose: events, chores and to-dos due, and dinner
- **Checklists that reset:** a packing or cleaning list can untick itself every so often, or the day after it's all done
- **Tasks that wait:** a chore or to-do can wait for another one, and shows up as something to do once that's done
- **Undo:** a few seconds to take back a tick, a change or a removal in chores, lists and the calendar
- **Devices:** Android phones and tablets, a TV home screen ([guide](server/wiki/Family-display.md)), Pebble watches ([guide](server/wiki/Pebble.md)) and a web console

See the [roadmap](server/wiki/Roadmap.md) for what's next.

## Install

**Server** (Docker, amd64 or arm64):

```sh
curl -O https://raw.githubusercontent.com/pretendgineering/famlogic/main/docker-compose.yml
# set ADMIN_PASSWORD in docker-compose.yml
docker compose up -d
```

Open `http://<server>:8080` and log in. For phones away from home, use a VPN (Tailscale, WireGuard) or HTTPS behind a reverse proxy (read timeout 60 s+).

**Apps:** install them from the [latest release](https://github.com/Pretendgineering/FamLogic/releases/latest). Obtainium works for updates. There are two, each in two editions:

| | Standard (no Google code) | Google Edition (quicker location, driving detection) |
|---|---|---|
| **FamLogic**, on a person's phone or tablet | `famlogic.apk` | `famlogic-google.apk` |
| **FamLogic Launcher**, the home screen of a kids' tablet, a family display or a TV | `famlogic-launcher.apk` | `famlogic-launcher-google.apk` |

**Family:** in the console, **Family → Invite someone**, and send the link or QR code. Grown-ups and older children can join right on the link's page, in a browser, and sign in to the app later.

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
cd android && ./gradlew assembleRelease # all four; assemblePhoneFossRelease for just FamLogic
```

## Docs

For developers: [Style guide](docs/Style-Guide.md), the [weekly look-over](docs/Maintenance.md), [Releasing](docs/Releasing.md), the [testing checklist](docs/Testing-checklist.md) and the [Pebble App Store listing](docs/Pebble-App-Store.md), and how modules connect: [Connected design](docs/Connected-Design.md).

The [wiki](server/wiki/Home.md). Every server also writes it into the notes vault as `_FamLogic/`, so it opens in Obsidian.

## License

[AGPLv3](LICENSE). Third-party fonts, models and data are credited in [Architecture](server/wiki/Architecture.md#credits).

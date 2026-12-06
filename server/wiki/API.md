# API

FamLogic's HTTP API, used by the Android app, the web console, the Pebble bridge and (soon) AI agents.


```
 phone ──POST /api/location──▶  server (one JSON file)  ◀──GET /api/admin/members── web console
 phone ◀──GET /api/members────          ▲
                                        └── tiles come straight from the tile server to each phone/browser
```

| Endpoint | Auth | Purpose |
|---|---|---|
| `GET /api/invites/<code>` | invite code | What a code is for: `join`, or `reset` for an existing person |
| `POST /api/join` `{code, name, username, password}` | invite code | Join, or redeem a reset link. Returns a device token |
| `POST /api/signin` `{username, password}` | password | Sign this device in. Other devices stay signed in (up to 6; the one unused longest goes). Phones' locations win over tablets' |
| `POST /api/me/password` `{currentPassword, newPassword, username?}` | `Bearer <token>` | Set or change your password |
| `POST /api/me/circles/<id>` `{sharing}` | `Bearer <token>` | Share or stop sharing your location with one group |
| `POST /api/me/circles/join` `{code}` | `Bearer <token>` | Join another group with an invite code |
| `POST /api/places` `{circleId, name, lat, lon, radius, kind?, category?}`, `POST`/`PATCH`/`DELETE /api/places/<id>` | `Bearer <token>` | Add, change or delete a fence in one of your groups. `kind`: `grocery` or `fuel` asks the person who left a question (a `place_prompt` event) |
| `GET /api/geocode?q=<address>` | `Bearer <token>` | Address search for fences (results: `[{name, lat, lon}]`) |
| `GET /api/members/<id>/trail` | `Bearer <token>` | Someone's trail, if they keep one and you can see their location |
| `GET /api/events/wait?since=<cursor>&wait=50` | `Bearer <token>` | Waits until there's a new alert (or `wait` seconds), then returns `{events, cursor}`. The app keeps one open for instant alerts |
| `POST /api/sos` `{loc?}`, `POST /api/sos/end` | `Bearer <token>` | Raise or end an SOS |
| `POST /api/checkin` `{note, loc?}` | `Bearer <token>` | Check in |
| `POST /api/location?since=<cursor>` `{lat, lon, acc, speed, heading?, battery, charging, time}` (heading: 1-360 degrees while moving) | `Bearer <token>` | Report a fix; the reply carries new alerts `{events, cursor}` |
| `GET /api/members?since=<cursor>` | `Bearer <token>` | Everyone's latest position, map settings, your feature settings (including `kid`: what you may use, `home` and `pinSet`), and new alerts |
| `PATCH` or `POST /api/me` `{name?, paused?, shareLowBattery?, home?, big?, pictures?, voice?}` | `Bearer <token>` | Rename yourself / pause / feature switches / arrange your home screen (adults; parents arrange children's) |
| `DELETE /api/me` | `Bearer <token>` | Leave |
| `DELETE /api/admin/members/{id}/devices/{dev}` | admin session | Sign out one device (the console's Devices page lists each one) |
| `PUT /api/admin/family {name}` | admin session | The family's name (else `FAMILY_NAME`) |
| `POST /api/admin/invites {name, access: "display"}` | admin session | Pair a family display: a code for the display's app; it signs in as a display (no location, posts nothing, sees the day) |
| `/api/admin/*` | console login cookie | Admin pages (invites, members, roles, modules, backups). `GET /api/admin/backup` downloads everything as a zip; `POST /api/admin/restore` (the zip as the body) restores it and restarts the server. `GET /api/admin/session` says who's logged in |
| `/api/chat`, `/api/chat/{id}/messages`, … | `Bearer <token>` or a parent's console session | Chat: see [Architecture](Architecture.md#chat-built-in-0160) |
| `POST /api/chat/{id}/messages` `{text, replyTo?, clientKey?}` or multipart (`photo` or `audio` + `audioMs`, `text`, `replyTo`, `clientKey`) | `Bearer <token>` | Send a message, a photo or a voice message (AAC .m4a, Ogg or WAV, up to 4 MB). `clientKey` (up to 64 characters, any text the app picks for this send) makes a retry safe: the same key from the same person in the same chat within 10 minutes gives back the message already saved, without saving or notifying it again |
| `POST /api/chat/{id}/messages/{mid}/react` `{kind}`; `POST /api/chat/{id}/typing`; `GET /api/chat/search?q=` | `Bearer <token>` | React with a nudge (`""` takes it back); say you're typing (shown for 6 s in `typing` on the messages); search the chats you can read |
| `POST /api/chat/{id}/moderate` `{action}` | a parent | `approve`, `pause`, `resume`, `block`, `unblock` or `delete` a chat with a child in it (the main admin: `/api/admin/chat/{id}/moderate`, any chat but the family chat) |
| `DELETE /api/chat/{id}/messages/{mid}` (or `POST …/delete`) | `Bearer <token>` | Delete your own message, or (parents) any message in a chat with a child in it |
| `POST /api/voice/transcribe` (body: 16 kHz mono 16-bit WAV, up to a minute) | `Bearer <token>` | Speech to text on the server: `{text}` (`""` if nothing was understood). Feature `voice-stt` |
| `POST /api/voice/speak` `{text, voice?}` | `Bearer <token>` | Reads text aloud (`voice`: `female`, `male` or empty): `audio/wav`; 422 if nothing's left to say once emoji and the like are removed. Feature `voice-tts` |
| `GET /api/modules` | `Bearer <token>` | The family's modules: `{modules:[{id, name, plain, description, available, enabled, partOf?}]}`. `tasks` is one switch for `todos`, `chores` and `routines` (each has `partOf:"tasks"` and is on or off with it); a client may send any of them |
| `PUT` or `POST /api/modules` `{enabled:{id:bool}}` | `Bearer <token>` (an admin) | Switch modules on or off for the whole family, from the app |
| `GET /api/v1/vault/guide` | none | The notes vault's formatting guide for people and AI agents (`text/markdown`) |
| `GET /api/admin/vault` | admin session | Where the vault is, whether FamLogic can write there, the user it writes as, and the number of notes |
| `POST /api/pin/check` `{pin}` | `Bearer <token>` | Checks the family's parent PIN (204 or 403; locks after repeated wrong tries) |
| `PUT /api/admin/pin` `{pin}` (or `PUT /api/family/pin` from an admin's phone) | admin | Sets the parent PIN (4–8 digits; `""` removes it). `GET /api/admin/pin` says whether one is set |
| `GET`/`POST /api/budget/bills`, `PATCH`/`DELETE /api/budget/bills/{id}`, each with `?whose=` | `Bearer <token>` | Bills. No `whose` (or `family`): the family's, `Budget/Bills.md`, grown-ups only. `whose=me`: the asker's own (`Budget/People/<Name>.md`, `who_id`), only theirs; a child needs Budget at `view` to look and `add` to change. `whose=<id>`: a child's own, for an admin in Admin Mode only (404 otherwise, and always for another grown-up's). Replies carry `whose`, `canWrite`, `canFamily`, `canOwn` |
| `GET`/`PUT /api/members/{id}/kid` `{preset?, modules?, features?, home?, big?, pictures?}` | a parent (`/api/admin/members/{id}/kid` for admins) | A child's (or grandparent's) settings: preset `younger`, `older` or `teen` (`teen` only for an older child: calendar `full` and a budget of their own; the older-child defaults have calendar and their own budget `view`); each module (`thereabouts`, `chat`, `calendar`, `todos`, `chores`, `meals`, `ledger`…) `off`, `view`, `add` or `full`; features (`sos`, `checkin`, `requests`, `nudges`, `trips`, `pause`, `chat_start`, `chat_photos`, `chat_delete`, `chat_mute`) on or off; home tiles (`map:big`, `chat:half`…); bigger buttons and picture icons. Grandparents take only `home`, `big` and `pictures`. A new preset starts afresh |
| `POST /api/members/{id}/unlock` `{minutes}` | a parent (`/api/admin/members/{id}/unlock` for admins) | Opens settings on that person's device for a while (default 10 minutes) |
| `PATCH /api/chat/{id}` `{emoji, color}` | parents (family chat), people in a group | The chat's icon |
| `GET /api/chores` | `Bearer <token>`, a key with `chores`, or the console | Chores: `{chores:[{id, title, who:[ids], every, due, when, stars, notes, done:[{date, by}], finished, file}], stars:{id:n}, today, canEdit, level}`. Chores are Markdown notes in the vault's `Chores/` folder |
| `POST /api/chores` `{title, who, every?, due?, when?, stars?, notes?}`; `PATCH`/`DELETE /api/chores/{id}` (or `POST …/delete`) | parents, keys, children with `full` (children with `add`: their own, without stars) | Add, change or retire a chore (retiring sets `archived: true`; the note stays) |
| `POST /api/chores/{id}/done` `{date?, by?}` | anyone it's for; parents and keys for anyone | Tick it off: stars go to `by`, parents are told, the feed records it, a repeating chore moves to its next date |
| `POST /api/chores/{id}/undo` `{date?}` | grown-ups and keys; a child for their own tick | Take a tick back (and its stars) |
| `POST /api/members/{id}/stars` `{add}` or `{set}` | parents, keys with `chores` | Give or spend stars |
| `GET /api/rewards`; `POST /api/rewards {title, cost}`; `DELETE /api/rewards/{id}` | anyone with Chores; parents and keys change the list | Rewards stars can buy, and asks (everyone's for parents, your own for children) |
| `POST /api/rewards/{id}/ask`; `POST /api/rewards/asks/{id}/approve` or `/decline` | the child asks; a parent answers | Approving takes the stars (409 if there aren't enough) and goes on the feed |
| `GET /api/lists`; `POST /api/lists {title, kind: list or todos, who?}`; `DELETE /api/lists/{id}` | `Bearer <token>`, keys with `lists`, the console | Odds & Ends: lists and to-dos (Markdown in `Lists/`, `To-dos/`); someone's to-dos are seen by them and grown-ups |
| `POST /api/lists/{id}/items {text, who?, due?, section?}`; `POST /api/lists/{id}/items/{item} {done}`; `DELETE …/items/{item}`; `POST /api/lists/{id}/clear` | anyone can tick; adding needs `add` | Items are found by their text, so notes edited in Obsidian still line up. Lists and items have `canDelete`: deleting an item or retiring a list is for whoever added it, or an admin in Admin Mode (`X-Admin-Mode: 1`; not another grown-up's own things; 403 otherwise); `clear` takes away only the ticked items you may delete |
| `PUT /api/lists/{id}/sharing` `{view: [ids], edit: [ids]}` | the owner of their own list | Share your own list: `view` people may look; `edit` people may also tick, add and change items (not reassign, delete yours or re-share). Gives exactly that to anyone, admins included; Admin Mode adds nothing. Answers `{list, viewOnly}`, `viewOnly` naming those a role keeps to looking. Lists you have through a share carry `access`: `view` or `edit` |
| `POST /api/lists/{id}/items {text, …, url?, points?}`; `PATCH …/items/{item} {url?, points?}`; `PUT /api/lists/{id}/points {points}` | `Bearer <token>` | Item links (http/https only) and points: a parent sets points (0–1000) on an item or a finishing bonus on a list. Ticking pays an item's points once to whoever it's for (else the ticker; never a display); unticking takes them back. The bonus is paid when every item is done, and taken back if one is unticked. `GET /api/lists` says `canPoints` |
| `POST /api/lists/{id}/items/{item}/list` | `Bearer <token>` | Make an item a list of its own (title = the item, same person, its points become the list's bonus) and take it off; for whoever may make a list and delete the item. Returns `{list, from}` |
| `POST /api/routines/{id}/items/{item} {done, for?}` | `Bearer <token>` | On a routine for two or more people each ticks their own (`doneBy` on each step; `done` is the asker's own). `for`: a grown-up or display ticking for one person; without it, someone the routine isn't for ticks the step for everyone |
| `GET /api/me/access` | `Bearer <token>` | `{summary: [sentences]}`: what I can see and do, in plain words. `GET /api/admin/members` also returns `summaries` by member id, and the kid settings answer a `summary` |
| `GET /api/events?from=<ms>&to=<ms>` (default: the next 31 days); `GET /api/events/{id}`; `POST /api/events {title, start, end?, who?, where?, notes?, every? or rrule?}`; `PATCH`/`DELETE /api/events/{id}` | `Bearer <token>`, keys with `calendar`, the console; changing needs `add` | Calendar: events are notes in `Calendar/`; GET expands repeats into occurrences. Each family event has `canDelete`: deleting (and, from a calendar app, taking showings out with EXDATE or an earlier end) is for whoever added it, or an admin in Admin Mode (`X-Admin-Mode: 1`); anyone else gets 403 |
| CalDAV at `/dav/` (and `/.well-known/caldav`) | your username and password (Basic auth) | Two-way sync with phones and computers (DAVx5, iPhone, Thunderbird): one family calendar; extras like alarms are kept in `DATA_DIR/caldav/` |
| `GET /api/routines`; `POST /api/routines {title, who?, starts?, ends?, allDay?, days?, items}`; `PUT /api/routines/{id}`; `POST /api/routines/{id}/items/{item} {done}` | `Bearer <token>`, keys with `lists` | Routines: routines in `Routines/` (and `Schedules/` notes); `now` says whose routine is on; ticks clear when a routine comes round. A routine that repeats (days, or a time) is `allDay` (front matter `all_day: true`) or has both `starts` and `ends`; an end before the start is after midnight and must be before the family's day ends (400 otherwise). Routines saved before 0.87 without an end keep working until they're changed |
| `GET /api/family/time`; `PUT /api/family/time {timeZone?, clock?, dayEnds?}` | `Bearer <token>` (grown-ups to change) | The family's zone, clock style and when its day ends (`dayEnds`: "" for midnight, or HH:MM up to 06:00). Before then it's still the day before, for chores (today), routines and routines started by hand |
| `GET /api/meals?week=2026-W49`; `PUT /api/meals/{week} {date, meal, dish}`; `POST /api/recipes {title, ingredients, method}`; `POST /api/recipes/{id}/shop` | `Bearer <token>`, keys with `lists` | Meals: the week's meals (`Meals/<week>.md`) and recipes (`Meals/Recipes/`); shop puts the ingredients on Shopping |
| `GET /api/pantry`; `POST /api/pantry {name, brand, category, qty, unit, barcode, health, cost, store}`; `PUT`/`DELETE /api/pantry/{id}`; `GET /api/pantry/lookup?barcode=…` | `Bearer <token>`, keys with `meals` | Meals's stock: what's in, by category, with prices over time; buying the same thing again tops it up. Lookup asks Open Food Facts for the name, brand and health facts |
| `GET`/`PUT /api/wrapup {time}` | `Bearer <token>` (parents set it) | When grown-ups get the evening wrap-up (`20:30`, or empty for none) |
| `GET /api/places/nearby?lat=&lon=&r=` | `Bearer <token>` (grown-ups) | Named shops, fuel stations and schools near a point, from OpenStreetMap (`OVERPASS_URL`, or `off`) |
| `POST /api/reminders {placeId, text, onLeave?, repeat?, who?}`; `GET /api/reminders?all=1`; `DELETE /api/reminders/{id}` | `Bearer <token>` | Fence reminders: `who` is member ids or `everyone` (grown-ups only); `all=1` lists the ones a grown-up may see: their own, the ones they set for others, and (Admin Mode or the console login) children's; never another grown-up's own. `canDelete`: deleting is for whoever set it, or an admin in Admin Mode for a child's or the family's (403 otherwise) |
| `PUT /api/admin/vault {path, copy}` | the console | Use another folder for the notes, then restart |
| `POST /api/report {kind: bug or feature, text, app?, device?}`; `GET /api/report` | `Bearer <token>` | Report a problem or send an idea: saved on the server (`reports/`), emailed to the address built into the image if one is set, and the admin is told. Only the words and versions are sent |
| `GET /api/feed?from=<ms>&to=<ms>` | `Bearer <token>`, a key with `feed` | The family feed (default the last 24 hours, at most 8 days): `{items:[event]}` newest first, the same visibility as alerts |
| `GET /api/assistant`; `POST /api/assistant {text}`; `DELETE /api/assistant` | `Bearer <token>` (grown-ups, or everyone if the admin allows) | Talk to Steward: the server asks the family's model (Settings → AI Integration), which acts as you through the same handlers and permissions. Feature `assistant` (and `assistant-kids`) |
| `GET`/`PUT /api/admin/assistant {enabled, url, model, key?, everyone}`; `POST /api/admin/assistant/test` | admin session | The model Steward talks through: any OpenAI-compatible address (Ollama, a Hermes server, a cloud provider). The key is never sent back |
| `GET /api/checkplans`; `POST /api/checkplans {memberId, placeId, days, from, until}`; `DELETE /api/checkplans/{id}` | parents set them; a child sees their own | Check-in times: a reminder at `from`, parents told (`checkin_missed`) if the child hasn't arrived or checked in by `until` |
| `POST /api/requests {to, kind: "coming"}` | `Bearer <token>` | "On my way": you show as driving to them (`rideTo`) until you're within 150 m or 90 minutes pass |
| `GET /api/v1/people` | a key with `people` | Everyone's id, name, role, access, stars and voice (no locations) |
| `GET /api/v1/openapi.json` | none | The OpenAPI description of what keys can use |
| `GET`/`POST /api/admin/keys` `{name, scopes, days?}`, `DELETE /api/admin/keys/{id}` | admin session | Steward keys: list (with the recent-use log), make one (the key is returned once), revoke |

**API keys** (`Authorization: Bearer fl_…`) work only while the family's `agents` module (Steward) is on, and only for their scopes.

Device tokens are stored only as SHA-256 hashes, and member passwords as PBKDF2-SHA256 hashes. The console cookie is HMAC-signed, `HttpOnly` and `SameSite=Strict`. Wrong passwords (console and app) are slowed down to stop guessing, and a member's username locks for 15 minutes after 5 wrong tries.

The common-password list in `server/commonpasswords.txt` comes from [SecLists](https://github.com/danielmiessler/SecLists) (MIT License, © 2018 Daniel Miessler).

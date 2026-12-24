// Browser checks for Family Display: a profile is made, a screen is registered with its own limits, and the
// preview shows only what that screen may show, with the reason for what is left out. The API is mocked in memory.
import { createServer } from 'node:http';
import { readFileSync, existsSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const here = path.dirname(fileURLToPath(import.meta.url));
const dist = path.join(here, '..', 'dist');
const shots = process.env.SHOTS_DIR;
if (shots) mkdirSync(shots, { recursive: true });
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css' };
const server = createServer((req, res) => {
  let f = path.join(dist, decodeURIComponent(req.url.split('?')[0]));
  if (!existsSync(f) || !path.extname(f)) f = path.join(dist, 'index.html');
  res.writeHead(200, { 'content-type': types[path.extname(f)] ?? 'application/octet-stream' });
  res.end(readFileSync(f));
});
await new Promise((r) => server.listen(0, '127.0.0.1', r));
const base = `http://127.0.0.1:${server.address().port}/`;
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
const page = await (await browser.newContext({ viewport: { width: 390, height: 1400 }, deviceScaleFactor: 1 })).newPage();
const lines = [];
page.on('console', (m) => lines.push(m.text()));
let profiles = [];
let screens = [];
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
const canned = (id) => ({ id, canEdit: true });
const albums = [];
let pinSet = false;
let pinSent = null;
let pinStyle = 'digits';
const notices = [];
const immichSources = [];
const albumPhotos = [];
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
  if (u.pathname === '/v1/unread') return json({ counts: {} });
  if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
  if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (u.pathname === '/v1/groups/g1/timelines') return json({ timelines: [{ id: 'tl1', name: 'School day', audience: 'group', ownerId: 'm1', zone: 'UTC', rev: 1, canEdit: true, blocks: [] }] });
  if (u.pathname === '/v1/groups/g1/permissions' || u.pathname.includes('/permissions')) return json({ entries: [{ area: 'display', action: 'view', allowed: true }] });
  if (u.pathname === '/v1/groups/g1/display-profiles' && req.method() === 'GET') return json({ profiles });
  if (u.pathname === '/v1/groups/g1/display-profiles' && req.method() === 'POST') {
    const b = req.postDataJSON();
    profiles.push({ ...canned('dp1'), version: 1, ...b });
    return json(profiles.at(-1), 201);
  }
  if (u.pathname === '/v1/groups/g1/display-notices' && req.method() === 'GET') return json({ notices });
  if (u.pathname === '/v1/groups/g1/display-notices' && req.method() === 'POST') {
    const b = req.postDataJSON();
    notices.push({ id: 'sn' + notices.length, kind: b.kind, text: b.text, displayIds: b.displayIds ?? [], sentBy: 'Robin', endsAt: new Date(Date.now() + b.minutes * 60000).toISOString() });
    return json(notices.at(-1), 201);
  }
  if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin' }, { membershipId: 'm2', displayName: 'Casey' }] });
  if (u.pathname === '/v1/groups/g1/displays' && req.method() === 'GET') return json({ displays: screens });
  if (u.pathname === '/v1/groups/g1/displays' && req.method() === 'POST') {
    const b = req.postDataJSON();
    screens.push({ ...canned('ds1'), name: b.name, room: b.room ?? '', profileId: b.profileId, viewer: b.viewer });
    return json(screens.at(-1), 201);
  }
  if (u.pathname === '/v1/groups/g1/display-profiles/dp1/preview') {
    const p = profiles[0];
    const modules = screens[0]?.viewer.modules ?? [];
    const pg = p.pages[0];
    const keep = pg.items.filter((i) => i.tile === 'clock' || modules.includes(i.tile));
    const hidden = pg.items.filter((i) => !keep.includes(i)).map((i) => ({ itemId: i.id, tile: i.tile, reason: `This screen is not set to show ${i.tile}.` }));
    return json({ displayId: 'ds1', viewer: screens[0].viewer, profile: p, pages: [{ ...pg, items: keep, hidden }] });
  }
  if (u.pathname === '/v1/groups/g1/displays/ds1/pairing' && req.method() === 'POST') {
    if (req.postDataJSON().code.replace(/\D/g, '') !== '12345678') return json({ error: 'that code does not work' }, 400);
    screens[0].paired = true;
    return route.fulfill({ status: 204 });
  }
  if (u.pathname === '/v1/groups/g1/albums' && req.method() === 'GET') return json({ albums, canMakeShared: true, canMakePrivate: true });
  if (u.pathname === '/v1/groups/g1/albums' && req.method() === 'POST') {
    albums.push({ id: 'al1', revision: 1, name: req.postDataJSON().name, owner: 'm1', private: false, audience: { kind: 'everyone' }, photos: 0, canAdd: true, canRemove: true });
    return json(albums[0], 201);
  }
  if (u.pathname === '/v1/groups/g1/shared-screen-pin') {
    if (req.method() === 'PUT') { pinSet = true; pinSent = req.postDataJSON(); pinStyle = pinSent.style; }
    if (req.method() === 'DELETE') pinSet = false;
    return json(pinSet ? { set: true, style: pinStyle } : { set: false });
  }
  if (u.pathname === '/v1/groups/g1/immich-sources' && req.method() === 'GET') return json({ sources: immichSources });
  if (u.pathname === '/v1/groups/g1/immich-sources' && req.method() === 'POST') {
    const b = req.postDataJSON();
    if (!b.link.includes('allowed.example')) return json({ error: 'the server admin has not allowed this address yet' }, 409);
    immichSources.push({ id: 'im_1', name: b.name, host: 'allowed.example', created: '2026-12-23T10:00:00Z' });
    return json(immichSources[0], 201);
  }
  if (u.pathname === '/v1/groups/g1/albums/al1/photos' && req.method() === 'GET') return json({ photos: albumPhotos });
  if (u.pathname === '/v1/groups/g1/albums/al1/photos' && req.method() === 'POST') {
    albumPhotos.push({ id: 'ph1', revision: 1, albumId: 'al1', fileId: req.postDataJSON().fileId, caption: '', taken: '', added: new Date().toISOString(), canRemove: true });
    albums[0].photos = 1;
    return json(albumPhotos[0], 201);
  }
  if (u.pathname === '/v1/groups/g1/blobs' && req.method() === 'POST') return json({ id: 'blob_up1' }, 201);
  if (u.pathname === '/v1/groups/g1/blobs/blob_up1') return route.fulfill({ status: 200, contentType: 'image/png', body: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64') });
  return route.abort();
});
await page.goto(base + '#/groups/displays');
await page.waitForSelector('text=No shared screens yet');
await page.click('button:has-text("New profile")');
await page.fill('dialog input[maxlength="60"]', 'Kitchen');
await page.selectOption('dialog fieldset >> nth=0 >> select >> nth=3', '4').catch(() => {});
await page.click('dialog button:has-text("Add tile")');
await page.selectOption('dialog fieldset >> nth=0 >> label:has-text("Tile") select', 'board');
await page.click('dialog button:has-text("Add tile")');
await page.selectOption('dialog fieldset >> nth=0 >> label:has-text("Tile") select', 'feed');
await page.click('dialog button:has-text("Add tile")');
check(await page.locator('dialog .tiles li').count() === 3, 'three tiles are on the page');
const offeredTiles = await page.locator('dialog label:has-text("Tile") select option').allTextContents();
check(!offeredTiles.some((t) => /This server|My tasks|This group/.test(t)), 'personal and server tiles are not offered: ' + offeredTiles.join());
if (shots) await page.screenshot({ path: path.join(shots, 'profile-editor-phone.png') });
await page.selectOption('dialog label:has-text("Colour theme") select', 'forest');
await page.click('dialog button:has-text("Save profile")');
await page.waitForSelector('.displays .card >> text=Kitchen');
check(profiles[0].theme === 'forest', 'the colour theme is saved with the profile: ' + profiles[0].theme);
await page.waitForSelector('text=No albums yet');
await page.waitForSelector('text=You have not set one');
await page.fill('input[type="password"]', '2580');
await page.click('button:has-text("Set my PIN")');
await page.waitForSelector('text=You have a PIN');
check(await page.locator('input[type="password"]').inputValue() === '', 'the PIN is not kept in the box');
check(pinSent.style === 'digits', 'a number PIN says it is numbers');
await page.locator('label:has-text("Pictures, for someone")').click();
check(await page.locator('.pictures button').count() === 8, 'eight pictures to choose from');
for (const n of ['Sun', 'Star', 'Heart', 'Fish']) await page.click(`.pictures button[aria-label="${n}"]`);
await page.waitForSelector('text=So far: Sun, Star, Heart, Fish.');
await page.click('button:has-text("Change my PIN")');
await page.waitForSelector('text=You have a picture PIN');
check(pinSent.pin === '1346' && pinSent.style === 'pictures', 'pictures are saved as the digits they stand for: ' + JSON.stringify(pinSent));
await page.fill('input[maxlength="80"] >> nth=0', 'Holiday');
await page.click('button:has-text("Make an album")');
await page.waitForSelector('.albums .card >> text=Holiday');
await page.click('button:has-text("Pictures in Holiday")');
await page.setInputFiles('dialog input[type="file"]', { name: 'beach.png', mimeType: 'image/png', buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64') });
await page.click('dialog button:has-text("Add pictures")');
await page.waitForSelector('dialog img');
check(await page.locator('dialog button:has-text("Remove this picture")').count() === 1, 'a picture can be removed');
if (shots) await page.screenshot({ path: path.join(shots, 'albums-phone.png') });
await page.click('dialog button:has-text("Done")');
await page.waitForSelector('.albums .card >> text=1 picture');
await page.fill('.albums:has-text("Immich pictures") input[maxlength="80"]', 'Grandparents');
await page.fill('.albums:has-text("Immich pictures") input >> nth=1', 'https://elsewhere.example/share/abcdefgh12345');
await page.click('button:has-text("Add the link")');
await page.waitForSelector('text=has not allowed this address');
await page.fill('.albums:has-text("Immich pictures") input >> nth=1', 'https://allowed.example/share/abcdefgh12345');
await page.click('button:has-text("Add the link")');
await page.waitForSelector('.albums .card >> text=On allowed.example');
check(!(await page.content()).includes('abcdefgh12345'), 'the key is not shown after it is added');
await page.click('button:has-text("Add a screen")');
await page.fill('dialog input[maxlength="60"] >> nth=0', 'Kitchen TV');
await page.fill('dialog input[maxlength="60"] >> nth=1', 'Kitchen');
await page.locator('dialog label:has-text("Calendar") input').uncheck();
await page.locator('dialog label:has-text("Bulletin Board") input').check();
await page.locator('dialog label:has-text("Photos") input').check();
await page.locator('dialog label:has-text("Holiday") input').check();
await page.locator('dialog label:has-text("Grandparents (Immich)") input').check();
if (shots) await page.screenshot({ path: path.join(shots, 'screen-editor-phone.png') });
await page.locator('dialog label:has-text("People can enter their own PIN") input').check();
await page.waitForSelector('dialog >> text=Who is offered here');
await page.locator('dialog fieldset:has-text("Who is offered here") label:has-text("Casey") input').check();
await page.click('dialog button:has-text("Save screen")');
await page.waitForSelector('.displays .card >> text=Kitchen TV');
check(JSON.stringify(screens[0].viewer.identifyPeople) === '["m2"]', 'a screen can name the only people it offers: ' + JSON.stringify(screens[0].viewer));
check(JSON.stringify(screens[0].viewer.albums) === '["al1","im_1"]', 'the screen is given the album it was ticked for: ' + JSON.stringify(screens[0].viewer));
await page.click('button:has-text("Pair a screen to Kitchen TV")');
await page.fill('dialog input', '0000 0000');
await page.click('dialog button:has-text("Pair screen")');
await page.waitForSelector('dialog >> text=That code does not work');
await page.fill('dialog input', '1234 5678');
await page.click('dialog button:has-text("Pair screen")');
await page.waitForSelector('.displays .card >> text=A screen is paired');
check(await page.locator('button:has-text("Lock and unpair Kitchen TV")').count() === 1, 'a paired screen can be locked');
await page.fill('input[placeholder="Dinner in five minutes"]', 'Dinner in five');
await page.click('button:has-text("Send message")');
await page.waitForSelector('.notices .card >> text=Dinner in five');
check(notices.length === 1 && notices[0].displayIds.length === 0, 'a message goes to every screen unless one is chosen');
await page.click('button:has-text("Start quiet time")');
await page.waitForSelector('.notices .card >> text=Quiet time');
await page.click('button:has-text("Preview Kitchen as someone not signed in")');
await page.waitForSelector('dialog .stage');
check(await page.locator('dialog .pv').count() === 2, 'clock and board show, feed does not');
check(await page.locator('dialog >> text=This screen is not set to show feed').count() === 1, 'the reason a tile is left out is shown');
if (shots) await page.screenshot({ path: path.join(shots, 'preview-phone.png') });
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n') + '\n' + lines.join('\n')); process.exit(1); }
console.log('displays browser checks passed');

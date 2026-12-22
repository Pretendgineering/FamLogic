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
await page.click('dialog button:has-text("Save profile")');
await page.waitForSelector('.displays .card >> text=Kitchen');
await page.click('button:has-text("Add a screen")');
await page.fill('dialog input[maxlength="60"] >> nth=0', 'Kitchen TV');
await page.fill('dialog input[maxlength="60"] >> nth=1', 'Kitchen');
await page.locator('dialog label:has-text("Calendar") input').uncheck();
await page.locator('dialog label:has-text("Bulletin Board") input').check();
if (shots) await page.screenshot({ path: path.join(shots, 'screen-editor-phone.png') });
await page.click('dialog button:has-text("Save screen")');
await page.waitForSelector('.displays .card >> text=Kitchen TV');
await page.click('button:has-text("Pair a screen to Kitchen TV")');
await page.fill('dialog input', '0000 0000');
await page.click('dialog button:has-text("Pair screen")');
await page.waitForSelector('dialog >> text=That code does not work');
await page.fill('dialog input', '1234 5678');
await page.click('dialog button:has-text("Pair screen")');
await page.waitForSelector('.displays .card >> text=A screen is paired');
check(await page.locator('button:has-text("Lock and unpair Kitchen TV")').count() === 1, 'a paired screen can be locked');
await page.click('button:has-text("Preview Kitchen as someone not signed in")');
await page.waitForSelector('dialog .stage');
check(await page.locator('dialog .pv').count() === 2, 'clock and board show, feed does not');
check(await page.locator('dialog >> text=This screen is not set to show feed').count() === 1, 'the reason a tile is left out is shown');
if (shots) await page.screenshot({ path: path.join(shots, 'preview-phone.png') });
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n') + '\n' + lines.join('\n')); process.exit(1); }
console.log('displays browser checks passed');

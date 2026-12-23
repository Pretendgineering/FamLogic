// Browser checks for the Camera tile on Home: nothing loads until the person taps, the picture
// says it is a snapshot with its time, a lost grant hides it, and tile settings list only the
// cameras the person may view. Phone and desktop width; the API is mocked in memory.
import { createServer } from 'node:http';
import { readFileSync, existsSync, mkdirSync } from 'node:fs';
import { deflateSync, crc32 } from 'node:zlib';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const here = path.dirname(fileURLToPath(import.meta.url));
const dist = path.join(here, '..', 'dist');
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css' };
const server = createServer((req, res) => {
  let f = path.join(dist, decodeURIComponent(req.url.split('?')[0]));
  if (!existsSync(f) || !path.extname(f)) f = path.join(dist, 'index.html');
  res.writeHead(200, { 'content-type': types[path.extname(f)] ?? 'application/octet-stream' });
  res.end(readFileSync(f));
});
await new Promise((r) => server.listen(0, '127.0.0.1', r));
const base = `http://127.0.0.1:${server.address().port}/`;
const shots = process.env.CAMERA_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

function png() {
  const w = 320, h = 180;
  const raw = Buffer.alloc((w * 3 + 1) * h);
  for (let y = 0; y < h; y++) raw.fill(60 + Math.floor((y / h) * 120), y * (w * 3 + 1) + 1, (y + 1) * (w * 3 + 1));
  const chunk = (type, data) => {
    const len = Buffer.alloc(4); len.writeUInt32BE(data.length);
    const body = Buffer.concat([Buffer.from(type), data]);
    const crc = Buffer.alloc(4); crc.writeUInt32BE(crc32(body));
    return Buffer.concat([len, body, crc]);
  };
  const head = Buffer.alloc(13); head.writeUInt32BE(w, 0); head.writeUInt32BE(h, 4); head[8] = 8; head[9] = 2;
  return Buffer.concat([Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]), chunk('IHDR', head), chunk('IDAT', deflateSync(raw)), chunk('IEND', Buffer.alloc(0))]);
}
const picture = png();

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  const state = { canView: true, snapshots: 0, saved: null, settings: { camera: 'cam_1' } };
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const m = route.request().method();
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home' && m === 'GET') return json({ version: 1, columns: 4, pageRows: 6, items: [{ id: 'cam-1', tile: 'camera.mine', w: 2, h: 2, col: 0, row: 0, settings: state.settings }], managed: false });
    if (u.pathname === '/v1/groups/g1/home' && m === 'PUT') { state.saved = route.request().postDataJSON(); return json({ version: 2, columns: 4, pageRows: 6, items: state.saved.items, managed: false }); }
    if (u.pathname === '/v1/groups/g1/cameras') return json({ cameras: [{ id: 'cam_1', name: 'Front door', created: '2026-12-20T10:00:00Z', canView: state.canView, status: 'ok' }, { id: 'cam_2', name: 'Garage', created: '2026-12-20T10:00:00Z', canView: false, status: 'ok' }] });
    if (u.pathname === '/v1/groups/g1/cameras/cam_1/snapshot') {
      if (!state.canView) return json({ error: 'no such camera' }, 404);
      state.snapshots++;
      return route.fulfill({ status: 200, contentType: 'image/png', headers: { 'cache-control': 'no-store' }, body: picture });
    }
    return json({ tasks: [], events: [], occurrences: [], items: [], members: [], calendars: [] });
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  await page.getByText('Front door').first().waitFor();
  check(state.snapshots === 0, `${label}: a picture was fetched before anyone asked`);
  check(await page.getByRole('img', { name: 'Picture from Front door' }).count() === 0, `${label}: a picture showed before it was asked for`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll on Home`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-tile-before.png`) });
  await page.getByRole('button', { name: 'Show picture' }).click();
  const img = page.getByRole('img', { name: 'Picture from Front door' });
  await img.waitFor();
  check(await img.evaluate((i) => i.complete && i.naturalWidth === 320), `${label}: the picture did not load`);
  check(await page.getByText(/Snapshot at .*, not live video\./).count() === 1, `${label}: the snapshot words are missing`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-tile-picture.png`) });
  // Settings list only cameras this person may view.
  await page.getByRole('button', { name: 'Arrange' }).click();
  await page.getByRole('button', { name: /Settings/ }).first().click();
  const pick = page.getByLabel(/^Camera /);
  await pick.waitFor();
  const options = await pick.locator('option').allTextContents();
  check(options.includes('Front door') && !options.includes('Garage'), `${label}: settings did not list exactly the cameras the person may view: ${options}`);
  check((await pick.inputValue()) === 'cam_1', `${label}: the chosen camera is not selected`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-tile-settings.png`) });
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  // Losing the grant hides the tile's picture and name.
  state.canView = false;
  await page.reload();
  await page.getByText('You cannot see this camera').waitFor();
  check(await page.getByText('Front door').count() === 0, `${label}: the camera name showed after the grant was lost`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-tile-denied.png`) });
  await ctx.close();
}
// Refreshing on its own: only when the tile's settings choose it, at the interval chosen, and
// it stops while the page is out of view.
{
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const page = await ctx.newPage();
  const state = { snapshots: 0 };
  await page.clock.install();
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, items: [{ id: 'cam-1', tile: 'camera.mine', w: 2, h: 2, col: 0, row: 0, settings: { camera: 'cam_1', refresh: '30' } }], managed: false });
    if (u.pathname === '/v1/groups/g1/cameras') return json({ cameras: [{ id: 'cam_1', name: 'Front door', created: '2026-12-20T10:00:00Z', canView: true, status: 'ok' }] });
    if (u.pathname === '/v1/groups/g1/cameras/cam_1/snapshot') { state.snapshots++; return route.fulfill({ status: 200, contentType: 'image/png', headers: { 'cache-control': 'no-store' }, body: picture }); }
    return json({ tasks: [], events: [], occurrences: [], items: [], members: [], calendars: [] });
  });
  await page.goto(base);
  await page.getByRole('img', { name: 'Picture from Front door' }).waitFor();
  check(state.snapshots === 1, `refresh: expected one picture on arrival, got ${state.snapshots}`);
  await page.clock.runFor(31000);
  await page.waitForTimeout(300);
  check(state.snapshots === 2, `refresh: expected a second picture after 30 seconds, got ${state.snapshots}`);
  await page.clock.runFor(10000);
  await page.waitForTimeout(200);
  check(state.snapshots === 2, `refresh: a picture came sooner than the interval: ${state.snapshots}`);
  // Out of view: nothing more is asked for.
  await page.evaluate(() => { Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => 'hidden' }); document.dispatchEvent(new Event('visibilitychange')); });
  await page.clock.runFor(95000);
  await page.waitForTimeout(300);
  check(state.snapshots === 2, `refresh: pictures were asked for while the page was hidden: ${state.snapshots}`);
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Camera tile checks passed: nothing before a tap, snapshot words, settings list, lost grant hides it, refresh only when chosen and not while hidden, phone and desktop width');

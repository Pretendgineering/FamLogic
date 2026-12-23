// Browser checks for camera alerts on the Cameras screen: a Group Admin connects Frigate, matches a
// camera to its name there, sees when Frigate cannot be reached and disconnects it; a person who may
// view a camera turns alerts on or off and picks the kinds of object; a person who may not sees no
// alert choices. Phone and desktop width; the API is mocked in memory.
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


const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  for (const admin of [true, false]) {
    const who = admin ? 'admin' : 'member';
    const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
    const page = await ctx.newPage();
    const state = { connected: false, offline: false, connect: null, matches: {}, matchPuts: [], prefs: { enabled: true, labels: ['person'] }, prefPuts: [], disconnected: false };
    await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
    await page.route('**/v1/**', (route) => {
      const u = new URL(route.request().url());
      const m = route.request().method();
      const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
      if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
      if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: admin, archived: false, suspended: false, deletionState: '' }] });
      if (u.pathname === '/v1/unread') return json({ counts: {} });
      if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
      if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
      if (u.pathname === '/v1/groups/g1/cameras' && m === 'GET') return json({ cameras: [
        { id: 'cam_1', name: 'Front door', created: '2026-12-20T10:00:00Z', canView: true, status: 'ok', ...(admin ? { host: '192.168.1.20' } : {}) },
        { id: 'cam_2', name: 'Garage', created: '2026-12-20T10:00:00Z', canView: false, status: 'ok', ...(admin ? { host: '192.168.1.21' } : {}) },
      ] });
      if (u.pathname === '/v1/groups/g1/cameras/frigate') {
        if (!admin) return json({ error: 'you cannot do that here' }, 403);
        if (m === 'PUT') { state.connect = route.request().postDataJSON(); state.connected = true; }
        if (m === 'DELETE') { state.connected = false; state.disconnected = true; return route.fulfill({ status: 204 }); }
        return json(state.connected ? { connected: true, host: '192.168.1.5', status: state.offline ? 'offline' : 'ok', matches: Object.entries(state.matches).map(([cameraId, frigateName]) => ({ cameraId, frigateName })) } : { connected: false, matches: [] });
      }
      if (/\/cameras\/cam_\d\/frigate$/.test(u.pathname) && m === 'PUT') {
        const body = route.request().postDataJSON();
        state.matchPuts.push([u.pathname.split('/')[5], body.name]);
        if (body.name) state.matches[u.pathname.split('/')[5]] = body.name; else delete state.matches[u.pathname.split('/')[5]];
        return route.fulfill({ status: 204 });
      }
      if (u.pathname === '/v1/groups/g1/cameras/alerts') {
        if (m === 'PUT') { state.prefs = route.request().postDataJSON(); state.prefPuts.push(state.prefs); }
        return json(state.prefs);
      }
      return json({ tasks: [], events: [], occurrences: [], items: [], calendars: [] });
    });
    await page.goto(base + '#/groups/cameras');
    await page.getByRole('heading', { name: 'Front door' }).waitFor();
    check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label} ${who}: sideways scroll`);

    // Anyone who may view a camera chooses their own alerts.
    await page.getByRole('heading', { name: 'My alerts' }).waitFor();
    check(await page.getByLabel('Person').isChecked() && !(await page.getByLabel('Car').isChecked()), `${label} ${who}: the default is people only`);
    await page.getByLabel('Car').check();
    await page.waitForFunction(() => true);
    check(JSON.stringify(state.prefs.labels.slice().sort()) === JSON.stringify(['car', 'person']), `${label} ${who}: car was not sent: ${JSON.stringify(state.prefs)}`);
    await page.getByLabel('Person').uncheck();
    check(JSON.stringify(state.prefs.labels) === JSON.stringify(['car']), `${label} ${who}: clearing person was not sent`);
    if (shots) await page.screenshot({ path: path.join(shots, `${label}-${who}-my-alerts.png`), fullPage: true });
    await page.getByLabel('Alert me when a camera sees something').uncheck();
    await page.getByLabel('Car').waitFor({ state: 'detached' });
    check(state.prefs.enabled === false, `${label} ${who}: turning alerts off was not sent`);
    await page.getByLabel('Alert me when a camera sees something').check();
    check(state.prefs.enabled === true, `${label} ${who}: turning alerts on was not sent`);

    if (admin) {
      await page.getByRole('heading', { name: 'Camera alerts from Frigate' }).waitFor();
      if (shots) await page.screenshot({ path: path.join(shots, `${label}-admin-frigate-off.png`), fullPage: true });
      await page.getByLabel('Frigate address').fill('http://192.168.1.5:5000');
      await page.getByLabel('Frigate username (if it asks)').fill('alerts');
      await page.getByLabel('Frigate password').fill('made-up-pass');
      await page.getByRole('button', { name: 'Connect Frigate' }).click();
      await page.getByText('Connected to 192.168.1.5.').waitFor();
      check(state.connect?.address === 'http://192.168.1.5:5000' && state.connect?.username === 'alerts' && state.connect?.password === 'made-up-pass', `${label}: Frigate was not sent as typed`);
      check(await page.getByText('made-up-pass').count() === 0 && (await page.locator('input').evaluateAll((l) => l.map((i) => i.value))).every((v) => !v.includes('192.168.1.5') && !v.includes('made-up-pass')), `${label}: the login or full address stayed on screen`);
      await page.getByLabel('Front door: name in Frigate').fill('front');
      await page.getByLabel('Front door: name in Frigate').press('Enter');
      await page.waitForFunction(() => true);
      check(JSON.stringify(state.matchPuts) === JSON.stringify([['cam_1', 'front']]), `${label}: the match was not sent: ${JSON.stringify(state.matchPuts)}`);
      check(await page.getByLabel('Front door: name in Frigate').inputValue() === 'front', `${label}: the match was not kept on screen`);
      if (shots) await page.screenshot({ path: path.join(shots, `${label}-admin-frigate-matched.png`), fullPage: true });
      // When Frigate cannot be reached, the admin is told.
      state.offline = true;
      await page.reload();
      await page.getByText('Frigate could not be reached. The server will keep trying.').waitFor();
      if (shots) await page.screenshot({ path: path.join(shots, `${label}-admin-frigate-offline.png`), fullPage: true });
      await page.getByRole('button', { name: 'Disconnect Frigate' }).click();
      await page.getByRole('button', { name: 'Disconnect', exact: true }).click();
      await page.getByLabel('Frigate address').waitFor();
      check(state.disconnected, `${label}: disconnect was not sent`);
    } else {
      check(await page.getByRole('heading', { name: 'Camera alerts from Frigate' }).count() === 0, `${label}: a member sees the Frigate controls`);
      check(await page.getByText('192.168.1.5').count() === 0, `${label}: a member was shown Frigate's host`);
    }
    await ctx.close();
  }
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Camera alert checks passed: my alerts and kinds, admin connect, match, offline note and disconnect, member view, phone and desktop width');

// Browser checks for the Cameras screen: a Group Admin adds a camera and chooses who may view
// it; a person with a viewing grant asks for a picture and is told it is a snapshot, not live;
// a person without one sees nothing; taking the grant back removes the picture. Phone and
// desktop width; the API is mocked in memory.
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

// A made-up grey 320 by 180 picture, drawn here so the check needs no file.
function png() {
  const w = 320, h = 180;
  const raw = Buffer.alloc((w * 3 + 1) * h);
  for (let y = 0; y < h; y++) {
    raw[y * (w * 3 + 1)] = 0;
    for (let x = 0; x < w; x++) raw.fill(60 + Math.floor((y / h) * 120), y * (w * 3 + 1) + 1 + x * 3, y * (w * 3 + 1) + 4 + x * 3);
  }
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
  for (const admin of [true, false]) {
    const who = admin ? 'admin' : 'member';
    const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
    const page = await ctx.newPage();
    const state = { cameras: [{ id: 'cam_1', name: 'Front door', created: '2026-12-20T10:00:00Z', canView: !admin, status: 'ok', host: '192.168.1.20' }], viewers: [], granted: [], screens: [], revoked: false, added: null, snapshots: 0, removed: false };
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
      if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: admin, suspended: false }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
      if (u.pathname === '/v1/groups/g1/cameras' && m === 'GET') return json({ cameras: state.removed ? [] : state.cameras.map((c) => ({ ...c, canView: state.revoked ? false : c.canView })) });
      if (u.pathname === '/v1/groups/g1/cameras' && m === 'POST') { state.added = route.request().postDataJSON(); state.cameras.push({ id: 'cam_2', name: state.added.name, created: '2026-12-23T10:00:00Z', canView: false, status: 'unknown', host: '192.168.1.21' }); return json(state.cameras[1], 201); }
      if (u.pathname === '/v1/groups/g1/cameras/cam_1/viewers' && m === 'GET') return json({ viewers: state.granted.map((id) => ({ membershipId: id, grantedAt: '2026-12-23T10:00:00Z' })) });
      if (/\/cameras\/cam_1\/viewers\/m\d$/.test(u.pathname)) {
        const id = u.pathname.split('/').pop();
        if (m === 'PUT') { state.granted.push(id); if (id === 'm1') state.cameras[0].canView = true; }
        else { state.granted = state.granted.filter((x) => x !== id); if (id === 'm1') state.cameras[0].canView = false; }
        return route.fulfill({ status: 204 });
      }
      if (u.pathname === '/v1/groups/g1/displays' && m === 'GET') return json({ displays: [{ id: 'd1', name: 'Kitchen', room: 'Kitchen' }, { id: 'd2', name: 'Living room', room: '' }] });
      if (u.pathname === '/v1/groups/g1/cameras/cam_1/displays' && m === 'GET') return json({ displayIds: state.screens });
      if (/\/cameras\/cam_1\/displays\/d\d$/.test(u.pathname)) {
        const id = u.pathname.split('/').pop();
        state.screens = m === 'PUT' ? [...state.screens, id] : state.screens.filter((x) => x !== id);
        return route.fulfill({ status: 204 });
      }
      if (u.pathname === '/v1/groups/g1/cameras/cam_1' && m === 'DELETE') { state.removed = true; return route.fulfill({ status: 204 }); }
      if (u.pathname === '/v1/groups/g1/cameras/cam_1/snapshot') {
        if (state.revoked) return json({ error: 'no such camera' }, 404);
        state.snapshots++;
        return route.fulfill({ status: 200, contentType: 'image/png', headers: { 'cache-control': 'no-store' }, body: picture });
      }
      return json({ tasks: [], events: [], occurrences: [], items: [], calendars: [] });
    });
    await page.goto(base + '#/groups/cameras');
    await page.getByRole('heading', { name: 'Front door' }).waitFor();
    check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label} ${who}: sideways scroll`);

    if (admin) {
      check(await page.getByText('192.168.1.20').count() === 1, `${label}: an admin is not shown the host`);
      check(await page.getByRole('button', { name: 'Show picture' }).count() === 0, `${label}: an admin saw a picture button without a grant`);
      check(await page.getByText('You do not have a viewing grant for this camera.').count() === 1, `${label}: the no-grant line is missing`);
      if (shots) await page.screenshot({ path: path.join(shots, `${label}-admin-list.png`), fullPage: true });
      // Choosing who may view.
      await page.getByRole('button', { name: 'Who can view' }).click();
      await page.getByLabel('Casey').check();
      await page.getByLabel('Robin').check();
      check(state.granted.includes('m1') && state.granted.includes('m2'), `${label}: grants were not sent`);
      // Shared screens are granted one by one, apart from any person.
      await page.getByText('A shared screen shows this camera only if you switch it on here').waitFor();
      await page.getByLabel('Kitchen, Kitchen').check();
      check(state.screens.length === 1 && state.screens[0] === 'd1', `${label}: the kitchen screen grant was not sent`);
      check(await page.getByLabel('Living room').isChecked() === false, `${label}: the living room screen was ticked`);
      if (shots) await page.screenshot({ path: path.join(shots, `${label}-admin-who.png`) });
      await page.getByRole('button', { name: 'Done' }).click();
      // Now the admin holds a grant, and a picture says it is a snapshot.
      await page.getByRole('button', { name: 'Show picture' }).click();
      const img = page.getByRole('img', { name: 'Picture from Front door' });
      await img.waitFor();
      check(await img.evaluate((i) => i.complete && i.naturalWidth === 320), `${label}: the picture did not load`);
      check(await page.getByText(/Snapshot taken at .* This is not live video\./).count() === 1, `${label}: the snapshot caption is missing`);
      if (shots) await page.screenshot({ path: path.join(shots, `${label}-admin-picture.png`), fullPage: true });
      // Taking the grant back while a picture is on screen removes it at the next ask.
      state.revoked = true;
      await page.getByRole('button', { name: 'Refresh picture' }).click();
      await page.getByText('You can no longer see this camera.').waitFor();
      check(await page.getByRole('img', { name: 'Picture from Front door' }).count() === 0, `${label}: the picture stayed after the grant was taken back`);
      state.revoked = false;
      // Adding a camera: the password goes to the server and is never shown again.
      await page.getByLabel('Name', { exact: true }).fill('Garage');
      await page.getByLabel('Picture address').fill('http://192.168.1.21/snap.jpg');
      await page.getByLabel('Username (if the camera asks)').fill('viewer');
      await page.getByLabel('Password', { exact: true }).fill('made-up-pass');
      await page.getByRole('button', { name: 'Add camera' }).click();
      await page.getByRole('heading', { name: 'Garage' }).waitFor();
      check(state.added?.snapshotUrl === 'http://192.168.1.21/snap.jpg' && state.added?.password === 'made-up-pass', `${label}: the new camera was not sent as typed`);
      check(await page.getByText('made-up-pass').count() === 0 && await page.getByLabel('Password', { exact: true }).inputValue() === '', `${label}: the password stayed on screen`);
      if (shots) await page.screenshot({ path: path.join(shots, `${label}-admin-added.png`), fullPage: true });
      await page.getByRole('button', { name: 'Remove' }).first().click();
      await page.getByRole('button', { name: 'Remove camera' }).click();
      await page.getByText('Garage').first().waitFor({ state: 'detached' }).catch(() => {});
      check(state.removed, `${label}: remove was not sent`);
    } else {
      check(await page.getByText('192.168.1.20').count() === 0, `${label}: a member was shown the host`);
      check(await page.getByRole('heading', { name: 'Add a camera' }).count() === 0 && await page.getByRole('button', { name: 'Who can view' }).count() === 0, `${label}: a member sees admin controls`);
      await page.getByRole('button', { name: 'Show picture' }).click();
      await page.getByRole('img', { name: 'Picture from Front door' }).waitFor();
      if (shots) await page.screenshot({ path: path.join(shots, `${label}-member-picture.png`), fullPage: true });
      // Leaving the screen drops the picture; coming back shows none until asked.
      await page.goto(base + '#/groups');
      await page.goto(base + '#/groups/cameras');
      await page.getByRole('heading', { name: 'Front door' }).waitFor();
      check(await page.getByRole('img', { name: 'Picture from Front door' }).count() === 0, `${label}: a picture was kept after leaving`);
      // Groups lists Cameras while the person may see one, and drops it when there is none to see.
      await page.goto(base + '#/groups');
      await page.getByRole('link', { name: /^Cameras/ }).waitFor();
      state.removed = true;
      await page.reload();
      await page.getByRole('heading', { name: 'Groups' }).first().waitFor();
      await page.waitForTimeout(600);
      check(await page.getByRole('link', { name: /^Cameras/ }).count() === 0, `${label}: Cameras still listed for a member with nothing to see`);
      state.removed = false;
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
console.log('Camera checks passed: admin list, who can view, picture with snapshot caption, grant taken back, add and remove, member view, phone and desktop width');

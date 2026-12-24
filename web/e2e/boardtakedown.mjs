// Browser checks for taking a Bulletin Board notice down and putting it back within 30 days, and for
// the "Send a notification" switch on the post form (on by default, sent as notify:false when off).
// Phone and desktop width; the API is mocked in memory.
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
const shots = process.env.BOARD_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });


const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
const notice = (id, text, extra = {}) => ({ id, board: 'b1', title: '', text, author: 'm2', priority: 'normal', pinned: false, posted: '2026-12-10T10:00:00Z', required: false, acknowledged: false, acknowledgedBy: [], canRemove: false, ...extra });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  let live = [notice('n1', 'Recycling is Thursday', { canRemove: true })];
  let taken = [notice('n9', 'Old bake sale', { title: 'Bake sale', canRemove: true })];
  let posted = null;
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const m = route.request().method();
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, suspended: false }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
    if (u.pathname === '/v1/groups/g1/boards') return json({ boards: [{ id: 'b1', name: 'Kitchen', private: false, audience: { kind: 'everyone' }, canPost: true, canRemove: false }], canMakeShared: false, canMakePrivate: false });
    if (u.pathname === '/v1/groups/g1/boards/b1/notices' && m === 'GET') return json({ notices: live, canInteract: true });
    if (u.pathname === '/v1/groups/g1/boards/b1/notices' && m === 'POST') { posted = route.request().postDataJSON(); live = [notice('n5', posted.text, { canRemove: true }), ...live]; return json(live[0], 201); }
    if (u.pathname === '/v1/groups/g1/boards/b1/notices/taken-down') return json({ notices: taken, canInteract: true });
    if (u.pathname === '/v1/groups/g1/boards/b1/notices/archive') return json({ notices: [], canInteract: true });
    if (u.pathname === '/v1/groups/g1/notices/n1' && m === 'DELETE') { taken = [live[0], ...taken]; live = live.filter((x) => x.id !== 'n1'); return route.fulfill({ status: 204 }); }
    if (u.pathname === '/v1/groups/g1/notices/n9/restore') { live = [...taken.filter((x) => x.id === 'n9'), ...live]; taken = taken.filter((x) => x.id !== 'n9'); return route.fulfill({ status: 204 }); }
    return json({ tasks: [], events: [], occurrences: [], items: [], calendars: [], polls: [] });
  });
  await page.goto(base + '#/board');
  await page.getByText('Recycling is Thursday').waitFor();
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  const sw = page.getByLabel('Send a notification');
  check(await sw.isChecked(), `${label}: the notification switch is not on by default`);
  await page.getByText('Taken down in the last 30 days').waitFor();
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-taken-down.png`), fullPage: true });
  await page.getByRole('button', { name: /Put back Bake sale/ }).click();
  await page.getByRole('button', { name: /Put back/ }).waitFor({ state: 'detached' });
  check(await page.getByText('Old bake sale').count() === 1, `${label}: a notice put back is not in the live list`);
  await page.getByRole('button', { name: /Take down notice Recycling/ }).click();
  await page.getByRole('button', { name: /Put back/ }).waitFor();
  check(await page.getByRole('button', { name: /Put back/ }).count() === 1, `${label}: the taken-down notice did not appear in the list`);
  await sw.uncheck();
  const box = page.locator('textarea').first();
  await box.fill('Quiet notice');
  await page.getByRole('button', { name: /^Post/ }).click();
  await page.getByText('Quiet notice').first().waitFor();
  check(posted && posted.notify === false, `${label}: switching the notification off was not sent`);
  check(await sw.isChecked(), `${label}: the switch did not go back on after posting`);
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Board take-down checks passed: Take down, Put back, notification switch default and off, phone and desktop width');

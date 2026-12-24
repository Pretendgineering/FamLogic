// Browser checks for the Bulletin Board archive: expired notices are not in the live list, a button
// shows them read-only with their expiry date, and hiding them leaves the live list as it was. Phone
// and desktop width; the API is mocked in memory.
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
  for (const archived of [true, false]) {
    const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
    const page = await ctx.newPage();
    await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
    await page.route('**/v1/**', (route) => {
      const u = new URL(route.request().url());
      const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
      if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
      if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
      if (u.pathname === '/v1/unread') return json({ counts: {} });
      if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
      if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
      if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, suspended: false }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
      if (u.pathname === '/v1/groups/g1/boards') return json({ boards: [{ id: 'b1', name: 'Kitchen', private: false, audience: { kind: 'everyone' }, canPost: false, canRemove: false }], canMakeShared: false, canMakePrivate: false });
      if (u.pathname === '/v1/groups/g1/boards/b1/notices') return json({ notices: [notice('n1', 'Recycling is Thursday')], canInteract: false });
      if (u.pathname === '/v1/groups/g1/boards/b1/notices/archive') return json({ notices: archived ? [notice('n2', 'Pizza night is over', { title: 'Pizza night', expires: '2026-12-15T18:00:00Z' })] : [], canInteract: false });
      return json({ tasks: [], events: [], occurrences: [], items: [], calendars: [], polls: [] });
    });
    await page.goto(base + '#/board');
    await page.getByText('Recycling is Thursday').waitFor();
    check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
    check(await page.getByText('Pizza night is over').count() === 0, `${label}: an expired notice was in the live list`);
    await page.getByRole('button', { name: 'Expired notices' }).click();
    if (archived) {
      await page.getByText('Pizza night is over').waitFor();
      check(await page.getByText(/Expired .*(15 December|December 15)/).count() === 1, `${label}: the expiry date is missing`);
      check(await page.getByRole('button', { name: /Take down notice/ }).count() === 0, `${label}: an archived notice offered Take down to someone who may not`);
      if (shots) await page.screenshot({ path: path.join(shots, `${label}-archive.png`), fullPage: true });
    } else {
      await page.getByText('No expired notices').waitFor();
    }
    await page.getByRole('button', { name: 'Hide expired notices' }).click();
    check(await page.getByText('Pizza night is over').count() === 0 && await page.getByText('Recycling is Thursday').count() === 1, `${label}: hiding the archive changed the live list`);
    await ctx.close();
  }
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Board archive checks passed: live list without expired notices, archive with expiry dates, empty archive, hide, phone and desktop width');

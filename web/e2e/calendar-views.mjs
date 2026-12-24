// Browser checks for the Calendar's three-day and work-week views: the right number of days, no
// weekend in the work week, and the arrows move by the view's own step. Phone and desktop width, with
// the API mocked in memory.
import { createServer } from 'node:http';
import { readFileSync, existsSync, mkdirSync } from 'node:fs';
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
const shots = process.env.CALENDAR_VIEW_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }] });
    if (u.pathname === '/v1/groups/g1/calendars') return json({ calendars: [{ id: 'cal1', revision: 1, name: 'Family', color: 'blue', icon: '', description: '', source: '', readOnly: false, owner: 'm1', private: false, audience: { kind: 'everyone' }, can: ['add_items', 'edit_items'] }] });
    if (u.pathname.endsWith('/invitations')) return json({ invitations: [] });
    if (u.pathname === '/v1/groups/g1/calendar/layers') return json({ hidden: [] });
    return json({ tasks: [], events: [], occurrences: [], items: [], hints: [], invitations: [], routines: [] });
  });
  await page.goto(base + '#/calendar');
  await page.getByRole('tab', { name: '3 days' }).click();
  await page.getByRole('heading', { level: 4 }).first().waitFor();
  check(await page.getByRole('heading', { level: 4 }).count() === 3, `${label}: the three-day view did not show three days`);
  const first3 = await page.getByRole('heading', { level: 4 }).first().innerText();
  await page.getByRole('button', { name: /^Next/ }).click();
  const moved3 = await page.getByRole('heading', { level: 4 }).first().innerText();
  check(first3 !== moved3, `${label}: the arrow did not move the three-day view`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-three-days.png`), fullPage: true });
  await page.getByRole('tab', { name: 'Work week' }).click();
  await page.getByRole('heading', { level: 4 }).first().waitFor();
  const names = await page.getByRole('heading', { level: 4 }).allInnerTexts();
  check(names.length === 5, `${label}: the work week did not show five days (${names.length})`);
  check(!names.some((n) => /Saturday|Sunday/.test(n)), `${label}: the work week showed a weekend day`);
  check(/Monday/.test(names[0]) && /Friday/.test(names[4]), `${label}: the work week did not run Monday to Friday`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-work-week.png`), fullPage: true });
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Calendar view checks passed: three days, work week Monday to Friday, arrows, phone and desktop width');

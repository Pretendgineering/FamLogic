// Browser checks for the Feed Activity windows by kind: a Group Admin gives events, notices or tasks a window of their own;
// the choice is sent with the group's window and the list is loaded again. Phone and desktop width; the API is mocked in memory.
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
const shots = process.env.FEEDWINDOWS_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });



for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, timezoneId: 'UTC' });
  const page = await ctx.newPage();
  const state = { activityDays: 90, kindDays: {}, puts: [] };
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
    if (u.pathname === '/v1/groups/g1/feed/posts') return json({ posts: [], canPost: false, canInteract: false });
    if (u.pathname === '/v1/groups/g1/feed/activity') return json({ items: [] });
    if (u.pathname === '/v1/groups/g1/feed/memories') return json({ enabled: false, posts: [] });
    if (u.pathname === '/v1/groups/g1/feed/settings') {
      if (route.request().method() === 'PUT') { const b = route.request().postDataJSON(); state.puts.push(b); state.activityDays = b.activityDays; if (b.kindDays) state.kindDays = Object.fromEntries(Object.entries(b.kindDays).filter(([, d]) => d)); }
      return json({ activityDays: state.activityDays, options: [7, 30, 90, 180, 365], canChange: true, ...(Object.keys(state.kindDays).length ? { kindDays: state.kindDays } : {}) });
    }
    return json({ tasks: [], events: [], occurrences: [], items: [], calendars: [] });
  });
  await page.goto(base + '#/feed');
  await page.getByRole('button', { name: 'Activity' }).click();
  await page.getByLabel('Notices from the last').waitFor();
  await page.getByLabel('Notices from the last').selectOption('7');
  await page.waitForFunction(() => document.querySelector('select') !== null);
  await page.waitForTimeout(400);
  const put = state.puts.at(-1);
  check(put && put.activityDays === 90 && put.kindDays?.notice === 7, `${label}: the notice window was not sent with the group's window: ${JSON.stringify(put)}`);
  check(await page.getByLabel('Notices from the last').inputValue() === '7', `${label}: the choice did not stay`);
  await page.getByLabel('Events from the last').selectOption('365');
  await page.waitForTimeout(400);
  check(JSON.stringify(state.puts.at(-1).kindDays) === JSON.stringify({ notice: 7, event: 365 }), `${label}: the earlier choice was lost: ${JSON.stringify(state.puts.at(-1))}`);
  await page.getByLabel('Notices from the last').selectOption('0');
  await page.waitForTimeout(400);
  check(state.puts.at(-1).kindDays.notice === 0 && await page.getByLabel('Notices from the last').inputValue() === '0', `${label}: Same as above did not clear it`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-windows.png`), fullPage: true });
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('feed window checks passed');

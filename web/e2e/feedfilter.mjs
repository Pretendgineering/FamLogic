// Browser checks for the Feed filter: a person can look at one person's posts and jump to a date further back than the first page;
// older pages load until the date is on screen. Phone and desktop width; the API is mocked in memory.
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
const shots = process.env.FEEDFILTER_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });


const PAGE = 20;
// 45 posts, newest first, one a day back from 2026-12-22; Jules (m2) wrote every third one.
const posts = Array.from({ length: 45 }, (_, i) => {
  const d = new Date(Date.UTC(2026, 11, 22 - i, 9));
  return { id: `p${i}`, revision: 1, author: i % 3 === 0 ? 'm2' : 'm3', text: `Post number ${i}`, pinned: false, posted: d.toISOString(), canRemove: false, comments: 0, reactions: [] };
});

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, timezoneId: 'UTC' });
  const page = await ctx.newPage();
  let fetched = 0;
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, suspended: false }, { membershipId: 'm2', displayName: 'Jules', isGroupAdmin: true, suspended: false }, { membershipId: 'm3', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
    if (u.pathname === '/v1/groups/g1/feed/posts') {
      const before = u.searchParams.get('before');
      const rest = before ? posts.filter((p) => p.posted < before) : posts;
      const page = rest.slice(0, Number(u.searchParams.get('limit') ?? PAGE));
      fetched++;
      return json({ posts: page, canPost: false, canInteract: false });
    }
    if (u.pathname === '/v1/groups/g1/feed/activity') return json({ items: [] });
    if (u.pathname === '/v1/groups/g1/feed/settings') return json({ activityDays: 90, options: [7, 30, 90], canChange: false });
    if (u.pathname === '/v1/groups/g1/feed/memories') return json({ enabled: false, posts: [] });
    return json({ tasks: [], events: [], occurrences: [], items: [], calendars: [] });
  });
  await page.goto(base + '#/feed');
  await page.getByText('Post number 0', { exact: true }).waitFor();
  check(await page.getByText('Post number 30', { exact: true }).count() === 0, `${label}: the first page already reached post 30`);
  // One person.
  await page.getByLabel('From person').selectOption('m2');
  check(await page.getByText('Post number 3', { exact: true }).count() === 1 && await page.getByText('Post number 4', { exact: true }).count() === 0, `${label}: the person filter did not keep only that person's posts`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-by-person.png`), fullPage: true });
  // Jump far back.
  const before = fetched;
  await page.getByLabel('From', { exact: true }).fill('2026-11-10');
  await page.getByText('Post number 42', { exact: true }).waitFor();
  check(fetched > before, `${label}: older pages were not loaded for the date`);
  check(await page.getByText('Post number 45', { exact: true }).count() === 0, `${label}: a post from before the date showed`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-jumped.png`), fullPage: true });
  // Clear everything.
  await page.getByRole('button', { name: 'Show everything' }).click();
  check(await page.getByLabel('From person').inputValue() === '', `${label}: the person was not cleared`);
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('feed filter checks passed');

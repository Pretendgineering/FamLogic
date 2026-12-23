// Browser checks for Feed Memories: posts from earlier years on today's date show above the Feed,
// a person can hide one post, one person's posts or the day, turn Memories off and on, and what
// they hid is theirs alone. Phone and desktop width; the API is mocked in memory.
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
const shots = process.env.MEMORY_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

const year = new Date().getFullYear();
const post = (id, author, yearsBack, text) => ({ id, revision: 1, author, text, pinned: false, posted: `${year - yearsBack}-${String(new Date().getMonth() + 1).padStart(2, '0')}-${String(new Date().getDate()).padStart(2, '0')}T12:00:00Z`, canRemove: false, comments: 0, reactions: [] });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, timezoneId: 'UTC' });
  const page = await ctx.newPage();
  const all = [post('p1', 'm2', 1, 'First day of school'), post('p2', 'm3', 2, 'Beach picnic'), post('p3', 'm2', 3, 'Snow day')];
  const state = { enabled: true, hiddenPosts: [], hiddenPeople: [], hiddenDates: [], puts: [] };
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
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, suspended: false }, { membershipId: 'm2', displayName: 'Jules', isGroupAdmin: true, suspended: false }, { membershipId: 'm3', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
    if (u.pathname === '/v1/groups/g1/feed/posts') return json({ posts: [], canPost: false, canInteract: false });
    if (u.pathname === '/v1/groups/g1/feed/activity') return json({ items: [] });
    if (u.pathname === '/v1/groups/g1/feed/settings') return json({ activityDays: 90, options: [7, 30, 90], canChange: false });
    if (u.pathname === '/v1/groups/g1/feed/memories') {
      const posts = state.enabled && !state.hiddenDates.length ? all.filter((p) => !state.hiddenPosts.includes(p.id) && !state.hiddenPeople.includes(p.author)) : [];
      return json({ enabled: state.enabled, posts });
    }
    if (u.pathname === '/v1/groups/g1/feed/memories/settings') {
      if (m === 'PUT') { const b = route.request().postDataJSON(); state.puts.push(b); Object.assign(state, b); }
      return json({ enabled: state.enabled, hiddenPosts: state.hiddenPosts, hiddenPeople: state.hiddenPeople, hiddenDates: state.hiddenDates });
    }
    return json({ tasks: [], events: [], occurrences: [], items: [], calendars: [] });
  });
  await page.goto(base + '#/feed');
  await page.getByRole('heading', { name: 'On this day' }).waitFor();
  check(await page.getByText('First day of school').count() === 1 && await page.getByText('Beach picnic').count() === 1 && await page.getByText('Snow day').count() === 1, `${label}: the three memories are not all shown`);
  check(await page.getByText('1 year ago,').count() === 1 && await page.getByText('3 years ago,').count() === 1, `${label}: how long ago is not shown`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-memories.png`), fullPage: true });
  // Hide one post.
  await page.getByRole('button', { name: 'Hide this memory' }).first().click();
  await page.getByText('First day of school').waitFor({ state: 'detached' });
  check(state.puts.at(-1).hiddenPosts.includes('p1'), `${label}: the hidden post was not sent`);
  // Hide a person: both of Casey's and Jules's... only the chosen author's posts go.
  await page.getByRole('button', { name: 'Hide memories from Casey' }).click();
  await page.getByText('Beach picnic').waitFor({ state: 'detached' });
  check(await page.getByText('Snow day').count() === 1, `${label}: another person's memory was hidden too`);
  check(state.puts.at(-1).hiddenPeople.includes('m3'), `${label}: the hidden person was not sent`);
  // Show it all again.
  await page.getByRole('button', { name: 'Show what I hid again' }).click();
  await page.getByText('Beach picnic').waitFor();
  check(state.hiddenPosts.length === 0 && state.hiddenPeople.length === 0, `${label}: hidden things were not cleared`);
  // Hide the day, then it is empty but can be brought back.
  await page.getByRole('button', { name: 'Hide this day every year' }).first().click();
  await page.getByText('Nothing to show today from earlier years.').waitFor();
  await page.getByRole('button', { name: 'Show what I hid again' }).click();
  await page.getByText('Snow day').waitFor();
  // Off, then on.
  await page.getByRole('button', { name: 'Turn Memories off' }).click();
  await page.getByText('Memories are off.').waitFor();
  check(await page.getByText('Snow day').count() === 0, `${label}: a memory showed with Memories off`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-memories-off.png`) });
  await page.getByRole('button', { name: 'Turn them on' }).click();
  await page.getByText('Snow day').waitFor();
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Memories checks passed: shown with how long ago, hide a post, a person or the day, show again, off and on, phone and desktop width');

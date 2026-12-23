// Browser checks for the Search tile on Home: type and press Enter to open Universal Search with
// that query, and the latest searches are listed and open the same way. Phone and desktop width;
// the API is mocked in memory.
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
const shots = process.env.SEARCHTILE_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  const asked = [];
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, items: [{ id: 's1', tile: 'search', w: 2, h: 2, col: 0, row: 0 }], managed: false });
    if (u.pathname === '/v1/search/recent') return json({ searches: [{ id: 'r1', text: 'dentist', filters: {} }, { id: 'r2', text: 'toyota', filters: {} }] });
    if (u.pathname === '/v1/search/modules') return json({ modules: [{ module: 'tasks', label: 'Tasks', kinds: [] }] });
    if (u.pathname === '/v1/search/suggest') return json({ suggestions: [] });
    if (u.pathname === '/v1/search/saved') return json({ searches: [] });
    if (u.pathname === '/v1/search') { asked.push(u.searchParams.get('q')); return json({ hits: [], counts: {}, partial: false }); }
    return json({ tasks: [], events: [], occurrences: [], items: [], members: [], calendars: [] });
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  await page.getByRole('button', { name: 'toyota' }).waitFor();
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll on Home`);
  const fits = await page.evaluate(() => {
    const i = document.getElementById('home-search');
    const t = i.closest('.face') ?? i.parentElement.parentElement;
    return i.getBoundingClientRect().right <= t.getBoundingClientRect().right + 1;
  });
  check(fits, `${label}: the search box runs out of its tile`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-search-tile.png`) });
  // Type and press Enter by keyboard.
  await page.getByLabel('Search', { exact: true }).first().fill('oil change');
  await page.keyboard.press('Enter');
  await page.waitForSelector('section[aria-label=Search]');
  check(page.url().includes('#/search?q=oil%20change'), `${label}: Enter did not open Search with the words: ${page.url()}`);
  await page.waitForFunction(() => true);
  check(asked.includes('oil change'), `${label}: the words were not searched: ${JSON.stringify(asked)}`);
  await page.goBack();
  await page.waitForSelector('section[aria-label=Home]');
  // A latest search opens the same way.
  await page.getByRole('button', { name: 'dentist' }).click();
  await page.waitForSelector('section[aria-label=Search]');
  check(page.url().includes('q=dentist'), `${label}: a latest search did not open: ${page.url()}`);
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) { console.error('Search tile checks failed:\n- ' + failures.join('\n- ')); process.exit(1); }
console.log('Search tile checks passed: type and Enter, latest searches, phone and desktop width');

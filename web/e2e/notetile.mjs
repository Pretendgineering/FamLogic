// Browser checks for the Note tile backed by a Board note: it shows the note live (title and
// text, no copy), follows an edit, is hidden when access is lost, and tile settings offer the
// board's notes. Phone and desktop width; the API is mocked in memory.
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
const shots = process.env.NOTE_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

const notice = (text) => ({ id: 'n1', revision: 1, boardId: 'b1', author: 'm1', title: 'Wi-Fi password', text, priority: 'normal', pinned: false, posted: '2026-12-22T10:00:00Z', canRemove: true, required: false, acknowledged: false, acknowledgedBy: [] });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  const state = { text: 'cedar-lake-2026', denied: false, saved: null };
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const m = route.request().method();
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home' && m === 'GET') return json({ version: 1, columns: 4, pageRows: 6, items: [{ id: 'note-1', tile: 'note', w: 2, h: 2, col: 0, row: 0, settings: { notice: 'b1/n1' } }], managed: false });
    if (u.pathname === '/v1/groups/g1/home' && m === 'PUT') { state.saved = route.request().postDataJSON(); return json({ version: 2, columns: 4, pageRows: 6, items: state.saved.items, managed: false }); }
    if (u.pathname === '/v1/groups/g1/boards') return json({ boards: [{ id: 'b1', name: 'Family' }], canMakeShared: true, canMakePrivate: true });
    if (u.pathname === '/v1/groups/g1/boards/b1/notices') return state.denied ? json({ error: 'no' }, 403) : json({ notices: [notice(state.text)], canInteract: true });
    return json({ tasks: [], events: [], occurrences: [], items: [], members: [], calendars: [] });
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  await page.getByText('cedar-lake-2026').waitFor();
  check(await page.getByText('Wi-Fi password').count() === 1, `${label}: the note title is not shown`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll on Home`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-note-tile.png`) });
  // A change to the note on the board shows on the tile with no second copy.
  state.text = 'cedar-lake-2027';
  await page.reload();
  await page.getByText('cedar-lake-2027').waitFor();
  // Settings offer the board's notes, and the tile keeps pointing at the chosen one.
  await page.getByRole('button', { name: 'Arrange' }).click();
  await page.getByRole('button', { name: /Settings/ }).first().click();
  const pick = page.getByLabel('Show a Board note');
  await pick.waitFor();
  check((await pick.locator('option').allTextContents()).some((t) => t.includes('Wi-Fi password')), `${label}: the board note is not offered`);
  check((await pick.inputValue()) === 'b1/n1', `${label}: the chosen note is not selected`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-note-settings.png`) });
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await page.getByRole('button', { name: 'Done' }).click();
  await page.waitForFunction(() => true);
  // Losing access hides the note rather than showing it stale.
  state.denied = true;
  await page.reload();
  await page.getByText('This note is private').waitFor();
  check(await page.getByText('cedar-lake-2027').count() === 0, `${label}: the note showed after access was lost`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-note-hidden.png`) });
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) { console.error('Note tile checks failed:\n- ' + failures.join('\n- ')); process.exit(1); }
console.log('Note tile checks passed: shows a Board note live, follows its edit, picker in settings, hidden when access is lost, phone and desktop width');

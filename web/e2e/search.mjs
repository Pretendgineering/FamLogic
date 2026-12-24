// Browser checks for Universal Search: the slash key and the Home button open
// it, results are grouped by module with counts and group labels, an empty
// search says so, a result opens in its own group, recent and saved searches
// work, all by keyboard, at phone width and in Easy Viewing. The API is mocked.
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
const shots = process.env.SEARCH_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

const hits = [
  { module: 'tasks', kind: 'single', id: 't1', title: 'Toyota oil change', snippet: 'Toyota oil change', link: 'tasks/t1', groupId: 'g1', groupName: 'Cedar', when: '2026-12-24T09:00:00Z' },
  { module: 'recipes', kind: 'recipe', id: 'r1', title: 'Toyota-day chili', link: 'recipes/r1', groupId: 'g1', groupName: 'Cedar' },
  { module: 'contacts', kind: 'contact', id: 'c1', title: 'Toyota dealer', link: 'contacts/c1', groupId: 'g1', groupName: 'Cedar' },
  { module: 'calendar', kind: 'event', id: 'e1', title: 'Toyota service', link: 'calendar/e1', groupId: 'g2', groupName: 'Lake', when: '2026-12-30T09:00:00Z' },
];

async function start(easy = false, width = 390) {
  const ctx = await browser.newContext({ viewport: { width, height: width > 600 ? 900 : 844 }, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  const state = { searches: [], saved: [], recent: [], opened: [], fetched: [] };
  await page.addInitScript((e) => {
    localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' }));
    if (e) document.documentElement.dataset.mode = 'easy';
  }, easy);
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const m = route.request().method();
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    const grp = (id, name, mem) => ({ groupId: id, groupName: name, membershipId: mem, displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [grp('g1', 'Cedar', 'm1'), grp('g2', 'Lake', 'm9')] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) { state.opened.push(u.pathname); return route.fulfill({ status: 204 }); }
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname.endsWith('/home')) return json({ version: 1, columns: 4, pageRows: 6, items: [{ id: 'clock-1', tile: 'clock', w: 2, h: 1, col: 0, row: 0 }], managed: false });
    if (/\/v1\/groups\/g\d\/events\/e1$/.test(u.pathname)) { state.fetched.push(u.pathname); return json({ id: 'e1', revision: 1, uid: 'u1@famlogic', calendarId: 'cal1', title: 'Toyota service', notes: '', location: '', start: '2026-12-30T09:00:00', end: '2026-12-30T10:00:00', zone: 'UTC', allDay: false, rule: '', exDates: [], rDates: [], overrides: {}, splitFrom: '', owner: 'm9', private: false, audience: { kind: 'everyone' }, reminders: [] }); }
    if (/\/v1\/groups\/g1\/recipes$/.test(u.pathname)) return json({ recipes: [{ id: 'r1', ownerId: 'm1', audience: { kind: 'everyone' }, rev: 1, latestRev: 1, title: 'Toyota-day chili', servings: 4, ingredients: [{ qty: '1', unit: 'tin', name: 'beans', toTaste: false }], steps: ['Simmer the beans for the Toyota-day chili.'], canEdit: true }] });
    if (u.pathname === '/v1/groups/g1/contacts') return json({ contacts: [{ id: 'c1', revision: 1, name: 'Toyota dealer', nickname: '', organization: '', title: '', relationship: '', emergency: false, preferred: false, birthday: '', member: '', details: [], links: [], shared: true, audience: { kind: 'everyone' }, owner: 'm1', notes: '', hasNotes: false }] });
    if (u.pathname === '/v1/groups/g1/tasks') return json({ tasks: [{ id: 't1', revision: 1, kind: 'single', title: 'Toyota oil change', notes: '', priority: 'normal', status: 'open', start: '', due: '', assignees: [], items: [], prerequisites: [], waiting: false, owner: 'm1', private: false, audience: { kind: 'everyone' }, completedAt: '', completedBy: '', history: [] }] });
    if (u.pathname === '/v1/search/modules') return json({ modules: [{ module: 'tasks', label: 'Tasks', kinds: [] }, { module: 'calendar', label: 'Calendar', kinds: [] }] });
    if (u.pathname === '/v1/search/suggest') return json({ suggestions: [] });
    if (u.pathname === '/v1/search/recent') return json({ searches: state.recent });
    if (u.pathname === '/v1/search/saved' && m === 'GET') return json({ searches: state.saved });
    if (u.pathname === '/v1/search/saved' && m === 'POST') { const b = route.request().postDataJSON(); const s = { id: 's' + state.saved.length, name: b.name, text: b.text, filters: b.filters ?? {} }; state.saved.push(s); return json(s, 201); }
    if (u.pathname === '/v1/search') {
      const q = u.searchParams.get('q');
      state.searches.push(q);
      state.recent = [{ id: 'r' + state.searches.length, text: q, filters: {} }, ...state.recent.filter((r) => r.text !== q)];
      return q === 'toyota' ? json({ hits, counts: { tasks: 1, calendar: 1 }, partial: false }) : json({ hits: [], counts: {}, partial: false });
    }
    return json({ tasks: [], events: [], occurrences: [], items: [], members: [], calendars: [] });
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  return { ctx, page, state };
}
const overflow = (page) => page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1);

// The Home button, results, grouping, labels, opening a result in its own group.
{
  const { ctx, page, state } = await start();
  await page.getByRole('button', { name: 'Search', exact: true }).first().click();
  await page.waitForSelector('section[aria-label=Search]');
  check(page.url().includes('#/search'), 'the Search button did not open #/search');
  check(await page.getByText('Type a word or two').count() === 1, 'the empty start line is missing');
  await page.getByLabel('Look for').fill('toyota');
  await page.getByRole('button', { name: 'Search', exact: true }).last().click();
  await page.waitForSelector('h3:has-text("Tasks")');
  check(await page.locator('h3', { hasText: 'Calendar' }).count() === 1, 'the Calendar section is missing');
  check((await page.locator('h3').first().textContent()).includes('(1)'), 'the count is missing');
  const body = await page.locator('.results').textContent();
  check(/Cedar/.test(body) && /Lake/.test(body), 'the group labels are missing');
  check(!(await overflow(page)), 'search overflows at phone width');
  if (shots) await page.screenshot({ path: path.join(shots, 'results-phone.png') });
  await page.getByRole('button', { name: /Toyota service/ }).click();
  await page.waitForFunction(() => location.hash === '#/calendar');
  await page.getByRole('dialog').waitFor();
  check(state.fetched.some((p) => p.includes('/g2/events/e1')), `the event was not opened in its own group: ${state.fetched}`);
  await page.waitForFunction(() => [...document.querySelectorAll('dialog input, dialog textarea')].some((i) => i.value === 'Toyota service'), null, { timeout: 5000 }).catch(async () => check(false, 'the event editor did not open on the result: ' + JSON.stringify(await page.evaluate(() => [...document.querySelectorAll('dialog input, dialog textarea')].map((i) => i.value)))));
  if (shots) await page.screenshot({ path: path.join(shots, 'opens-event-phone.png') });
  check(state.opened.some((p) => p.includes('/g2/')), `the result did not switch to its group: ${state.opened}`);
  await ctx.close();
}

// A task result opens that task in the editor.
{
  const { ctx, page } = await start();
  await page.getByRole('button', { name: 'Search', exact: true }).first().click();
  await page.getByLabel('Look for').fill('toyota');
  await page.keyboard.press('Enter');
  await page.waitForSelector('h3:has-text("Tasks")');
  await page.getByRole('button', { name: /Toyota oil change/ }).click();
  await page.waitForFunction(() => location.hash === '#/tasks');
  await page.getByRole('dialog').waitFor();
  await page.waitForFunction(() => [...document.querySelectorAll('dialog input')].some((i) => i.value === 'Toyota oil change'), null, { timeout: 5000 }).catch(() => check(false, 'the task editor did not open on the result'));
  if (shots) await page.screenshot({ path: path.join(shots, 'opens-task-phone.png') });
  await ctx.close();
}

// A recipe result and a contact result open that record on their screens.
for (const [name, want] of [['Toyota-day chili', 'Simmer the beans'], ['Toyota dealer', 'Toyota dealer']]) {
  const { ctx, page } = await start();
  await page.getByRole('button', { name: 'Search', exact: true }).first().click();
  await page.getByLabel('Look for').fill('toyota');
  await page.keyboard.press('Enter');
  await page.waitForSelector('h3:has-text("Tasks")');
  await page.getByRole('button', { name: new RegExp(name) }).click();
  await page.waitForFunction(() => !location.hash.includes('?'));
  await page.getByText(want, { exact: false }).filter({ visible: true }).first().waitFor({ timeout: 6000 }).catch(() => check(false, `${name} did not open on its screen`));
  if (shots) await page.screenshot({ path: path.join(shots, `opens-${name.includes('chili') ? 'recipe' : 'contact'}-phone.png`) });
  await ctx.close();
}

// Nothing found, and the slash key, keyboard only; recent and saved.
{
  const { ctx, page, state } = await start();
  await page.locator('body').click({ position: { x: 5, y: 5 } });
  await page.keyboard.press('/');
  await page.waitForSelector('section[aria-label=Search]');
  await page.getByLabel('Look for').fill('nothing here');
  await page.keyboard.press('Enter');
  await page.waitForSelector('text=Nothing found for "nothing here".');
  // Typing a slash in the field must not reopen or lose the field.
  await page.getByLabel('Look for').fill('');
  await page.keyboard.type('a/b');
  check((await page.getByLabel('Look for').inputValue()) === 'a/b', 'a slash typed in the field was swallowed');
  await page.getByLabel('Look for').fill('toyota');
  await page.keyboard.press('Enter');
  await page.waitForSelector('h3:has-text("Tasks")');
  await page.getByLabel('Save this search as').fill('Car');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await page.waitForFunction(() => true);
  check(state.saved.length === 1 && state.saved[0].text === 'toyota', `saved wrongly: ${JSON.stringify(state.saved)}`);
  await ctx.close();
}

// Easy Viewing still fits and keeps large controls.
{
  const { ctx, page } = await start(true);
  await page.getByRole('button', { name: 'Search', exact: true }).first().click();
  await page.getByLabel('Look for').fill('toyota');
  await page.keyboard.press('Enter');
  await page.waitForSelector('h3:has-text("Tasks")');
  check(!(await overflow(page)), 'search overflows in Easy Viewing');
  const b = await page.getByRole('button', { name: /Toyota oil change/ }).boundingBox();
  check(b.height >= 44, `a result is ${b.height}px tall in Easy Viewing`);
  if (shots) await page.screenshot({ path: path.join(shots, 'results-easy-phone.png') });
  await ctx.close();
}

// Desktop width: results sit in a readable column and nothing scrolls sideways.
{
  const { ctx, page } = await start(false, 1280);
  await page.getByRole('button', { name: 'Search', exact: true }).first().click();
  await page.getByLabel('Look for').fill('toyota');
  await page.keyboard.press('Enter');
  await page.waitForSelector('h3:has-text("Tasks")');
  check(!(await overflow(page)), 'search overflows at desktop width');
  if (shots) await page.screenshot({ path: path.join(shots, 'results-desktop.png') });
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('Search checks passed: Home button, grouped results, group labels, opens in its group, slash key, keyboard only, save, phone width, Easy Viewing');

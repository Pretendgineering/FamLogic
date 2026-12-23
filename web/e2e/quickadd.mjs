// Browser checks for the Quick add dialog on Home: a clear line previews and
// saves, an unclear one asks and blocks Save until answered, the whole thing
// works by keyboard alone, at phone width, and in Easy Viewing. The API is
// mocked in memory, so no server is needed.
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
const shots = process.env.QUICKADD_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

const previews = {
  'buy milk tomorrow': { destination: 'task', title: 'Buy milk', date: '2026-12-24', ready: true },
  'dentist friday at 3pm': { destination: 'event', title: 'Dentist', date: '2026-12-25', time: '15:00', ready: true },
  'clean room for Zed': { destination: 'task', title: 'Clean room', ready: false, questions: [{ field: 'person', message: 'Nobody here is called Zed. Who did you mean?', options: ['Robin', 'Casey'] }] },
};

async function start(easy = false) {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  const state = { tasks: [], events: [], invites: [] };
  await page.addInitScript((e) => {
    localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' }));
    if (e) document.documentElement.dataset.mode = 'easy';
  }, easy);
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const m = route.request().method();
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, items: [{ id: 'clock-1', tile: 'clock', w: 2, h: 1, col: 0, row: 0 }], managed: false });
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
    if (u.pathname === '/v1/groups/g1/calendars') return json({ calendars: [{ id: 'cal1', revision: 1, name: 'Family', color: 'blue', icon: '', description: '', source: '', readOnly: false, owner: 'm1', private: false, audience: { kind: 'everyone' }, can: ['add_items', 'edit_items'] }] });
    if (u.pathname === '/v1/groups/g1/quickadd/preview') {
      const text = route.request().postDataJSON().text;
      return previews[text] ? json(previews[text]) : json({ destination: 'task', title: text, ready: true });
    }
    if (u.pathname === '/v1/groups/g1/tasks' && m === 'POST') { state.tasks.push(route.request().postDataJSON()); return json({ id: 't1', revision: 1, ...route.request().postDataJSON() }, 201); }
    if (u.pathname === '/v1/groups/g1/events' && m === 'POST') { state.events.push(route.request().postDataJSON()); return json({ id: 'e1', ...route.request().postDataJSON() }, 201); }
    if (u.pathname.endsWith('/invites') && m === 'PUT') { state.invites.push(route.request().postDataJSON()); return json({ invites: [] }); }
    return json({ tasks: [], events: [], occurrences: [], items: [] });
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  return { ctx, page, state };
}

const overflow = (page) => page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1);

// A clear line: preview, then save as a task.
{
  const { ctx, page, state } = await start();
  await page.getByRole('button', { name: 'Quick add' }).click();
  await page.getByLabel('Say it in your own words').fill('buy milk tomorrow');
  await page.getByRole('button', { name: 'Preview' }).click();
  await page.waitForSelector('text=Add as');
  check(await page.getByLabel('Title').inputValue() === 'Buy milk', 'title not read');
  check(await page.getByLabel('Day').inputValue() === '2026-12-24', 'day not read');
  check(!(await overflow(page)), 'the dialog overflows at phone width');
  if (shots) await page.screenshot({ path: path.join(shots, 'preview-clear-phone.png') });
  const save = page.getByRole('button', { name: 'Save' });
  check(await save.isEnabled(), 'Save was off for a clear line');
  const box = await save.boundingBox();
  check(box.height >= 44, `Save is ${box.height}px tall`);
  await save.click();
  await page.waitForSelector('text=Added the task "Buy milk".');
  check(state.tasks.length === 1 && state.tasks[0].title === 'Buy milk' && /^2026-12-2[45]T/.test(state.tasks[0].due), `task saved wrongly: ${JSON.stringify(state.tasks)}`);
  await ctx.close();
}

// An event saves with its calendar, start, end and zone.
{
  const { ctx, page, state } = await start();
  await page.getByRole('button', { name: 'Quick add' }).click();
  await page.getByLabel('Say it in your own words').fill('dentist friday at 3pm');
  await page.getByRole('button', { name: 'Preview' }).click();
  await page.waitForSelector('text=Add as');
  await page.getByLabel('Add as').selectOption('event');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.waitForSelector('text=Added the event "Dentist".');
  const e = state.events[0];
  check(e && e.calendarId === 'cal1' && e.start === '2026-12-25T15:00:00' && e.end === '2026-12-25T16:00:00' && e.zone, `event saved wrongly: ${JSON.stringify(e)}`);
  await ctx.close();
}

// An unclear line asks, blocks Save, and saves once answered. Keyboard only.
{
  const { ctx, page, state } = await start();
  await page.getByRole('button', { name: 'Quick add' }).focus();
  await page.keyboard.press('Enter');
  await page.getByLabel('Say it in your own words').fill('clean room for Zed');
  await page.keyboard.press('Enter');
  await page.waitForSelector('text=Nobody here is called Zed');
  const save = page.getByRole('button', { name: 'Save' });
  check(await save.isDisabled(), 'Save was on while a person was unanswered');
  check(/who it is for/.test((await page.locator('.preview').textContent()) ?? ''), 'the preview did not say what is still needed');
  if (shots) await page.screenshot({ path: path.join(shots, 'preview-asks-phone.png') });
  await page.getByLabel('Casey').check();
  check(await save.isEnabled(), 'Save stayed off after the person was chosen');
  await save.focus();
  await page.keyboard.press('Enter');
  await page.waitForSelector('text=Added the task "Clean room".');
  check(state.tasks[0]?.assignees?.[0] === 'm2', `assignee not saved: ${JSON.stringify(state.tasks)}`);
  // Escape closes without saving.
  await page.getByRole('button', { name: 'Quick add' }).click();
  await page.keyboard.press('Escape');
  check((await page.locator('dialog[open]').count()) === 0, 'Escape did not close the dialog');
  await ctx.close();
}

// Easy Viewing: same flow, still fits, controls stay large.
{
  const { ctx, page } = await start(true);
  await page.getByRole('button', { name: 'Quick add' }).click();
  await page.getByLabel('Say it in your own words').fill('buy milk tomorrow');
  await page.getByRole('button', { name: 'Preview' }).click();
  await page.waitForSelector('text=Add as');
  check(!(await overflow(page)), 'the dialog overflows in Easy Viewing');
  for (const name of ['Cancel', 'Save']) {
    const b = await page.getByRole('button', { name }).boundingBox();
    check(b.height >= 44, `${name} is ${b.height}px tall in Easy Viewing`);
  }
  if (shots) await page.screenshot({ path: path.join(shots, 'preview-easy-phone.png') });
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('Quick add checks passed: clear line, event, unclear line, keyboard only, phone width, Easy Viewing');

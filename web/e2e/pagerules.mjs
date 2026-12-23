// Browser checks for pages by time of day on Home: rules choose which of the person's own pages opens
// first by weekday, time or kind of day; Automatic goes to the page when Home opens, Suggest offers it,
// Off does nothing; the person can set the rules while arranging, and no tile ever moves. Phone width;
// the API is mocked in memory and the clock is controlled.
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

const shots = process.env.HOME_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

// Monday 21 December 2026 at 07:00 and Saturday 26 December at 12:00, on the person's own clock.
const MONDAY = new Date(2026, 11, 21, 7, 0, 0);
const SATURDAY = new Date(2026, 11, 26, 12, 0, 0);
const items = [{ id: 'clock-1', tile: 'clock', w: 2, h: 1, col: 0, row: 0 }, { id: 'group-1', tile: 'group.summary', w: 2, h: 1, col: 0, row: 6 }];
const school = { mode: 'automatic', rules: [{ page: 1, days: ['mon', 'tue', 'wed', 'thu', 'fri'], from: '06:00', to: '09:00' }] };

async function start(rules, when, kindToday) {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 700 } });
  const page = await ctx.newPage();
  await page.clock.setFixedTime(when);
  const state = { puts: [], version: 1, layout: { columns: 4, pageRows: 6, items, pageNames: ['Today', 'Evening'], ...(rules ? { pageRules: rules } : {}) } };
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/day-profiles/kinds') return json({ profiles: [{ id: 'kind_school', name: 'School day', color: 'blue', icon: 'school' }, { id: 'kind_holiday', name: 'Holiday', color: 'green', icon: 'sun' }], me: 'm1', canMake: false, canAssign: false, canSetMine: false });
    if (u.pathname === '/v1/groups/g1/day-profiles/days') return json({ days: [{ date: '2026-12-21', ...(kindToday ? { profileId: kindToday } : {}), source: kindToday ? 'rule' : 'none', conflict: false }] });
    if (u.pathname === '/v1/groups/g1/home') {
      if (route.request().method() === 'PUT') {
        const body = route.request().postDataJSON();
        state.puts.push(body);
        state.version += 1;
        state.layout = { ...body, pageNames: body.pageNames };
        return json({ version: state.version, columns: body.columns, pageRows: body.pageRows, items: body.items, managed: false });
      }
      return json({ version: state.version, ...state.layout, managed: false });
    }
    return route.abort();
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  await page.waitForTimeout(500);
  return { ctx, page, state };
}
const scrolled = (page) => page.evaluate(() => window.scrollY > 300);

// Automatic: Monday 07:00 opens the second page; a Saturday does not.
{
  const { ctx, page } = await start(school, MONDAY);
  check(await scrolled(page), 'automatic: Monday morning did not open the second page');
  check(await page.getByText('Open Evening?').count() === 0, 'automatic: it offered instead of opening');
  await ctx.close();
}
{
  const { ctx, page } = await start(school, SATURDAY);
  check(!(await scrolled(page)), 'automatic: a Saturday opened the second page');
  await ctx.close();
}
// Off with rules saved does nothing.
{
  const { ctx, page } = await start({ ...school, mode: 'off' }, MONDAY);
  check(!(await scrolled(page)) && await page.getByText('Open Evening?').count() === 0, 'off: something happened');
  await ctx.close();
}
// Suggest: offers the page, which the person may take or leave; nothing moves by itself.
{
  const { ctx, page } = await start({ ...school, mode: 'suggest' }, MONDAY);
  await page.getByText('Open Evening?').waitFor();
  check(!(await scrolled(page)), 'suggest: it opened the page by itself');
  if (shots) await page.screenshot({ path: path.join(shots, 'phone-suggest.png') });
  await page.getByRole('button', { name: 'Not now' }).click();
  check(await page.getByText('Open Evening?').count() === 0 && !(await scrolled(page)), 'suggest: Not now did not leave things as they were');
  await ctx.close();
}
{
  const { ctx, page } = await start({ ...school, mode: 'suggest' }, MONDAY);
  await page.getByRole('button', { name: 'Go to Evening' }).click();
  await page.waitForTimeout(500);
  check(await scrolled(page), 'suggest: Go to did not open the page');
  await ctx.close();
}
// A rule for a kind of day follows the person's own day: School day opens the page, another day does not.
{
  const kindRules = { mode: 'automatic', rules: [{ page: 1, kind: 'kind_school' }] };
  const a = await start(kindRules, MONDAY, 'kind_school');
  check(await scrolled(a.page), 'kind: a school day did not open the page');
  await a.ctx.close();
  const b = await start(kindRules, MONDAY, 'kind_holiday');
  check(!(await scrolled(b.page)), 'kind: a holiday opened the school page');
  await b.ctx.close();
  const c = await start(kindRules, MONDAY, undefined);
  check(!(await scrolled(c.page)), 'kind: a day with no kind opened the page');
  await c.ctx.close();
}
// Setting rules while arranging: saved with the layout, tiles untouched, unfinished rules not sent.
{
  const { ctx, page, state } = await start(undefined, MONDAY);
  check(!(await scrolled(page)), 'no rules: something happened');
  await page.getByRole('button', { name: 'Arrange' }).click();
  await page.getByRole('button', { name: 'Pages by time of day' }).click();
  await page.getByRole('button', { name: 'Add a rule' }).click();
  await page.getByLabel('Pages by time of day', { exact: true }).selectOption('automatic');
  await page.waitForTimeout(800);
  const put = state.puts.at(-1);
  check(put?.pageRules?.mode === 'automatic' && put.pageRules.rules.length === 1 && put.pageRules.rules[0].page === 1 && put.pageRules.rules[0].from === '06:00' && put.pageRules.rules[0].to === '09:00' && put.pageRules.rules[0].days.length === 5, `rules were not saved as set: ${JSON.stringify(put?.pageRules)}`);
  check(JSON.stringify(put?.items) === JSON.stringify(items), 'setting rules moved a tile');
  if (shots) await page.screenshot({ path: path.join(shots, 'phone-rules-editor.png'), fullPage: true });
  // Clearing every condition leaves the rule on screen to finish, and sends none.
  for (const d of ['Mon', 'Tue', 'Wed', 'Thu', 'Fri']) await page.getByRole('group', { name: 'Rule 1 days' }).getByLabel(d).uncheck();
  await page.getByLabel('Rule 1 from').fill('');
  await page.getByLabel('Rule 1 from').dispatchEvent('change');
  await page.waitForTimeout(800);
  check(state.puts.at(-1).pageRules.rules.length === 0, 'an unfinished rule was sent');
  check(await page.getByText('Needs a day, a time or a kind of day').count() === 1, 'an unfinished rule was not marked');
  await page.getByRole('button', { name: 'Remove rule 1' }).click();
  await page.getByLabel('Pages by time of day', { exact: true }).selectOption('off');
  await page.waitForTimeout(800);
  check(state.puts.at(-1).pageRules.mode === 'off' && state.puts.at(-1).pageRules.rules.length === 0, 'turning rules off and removing them did not clear them');
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Page rule checks passed: automatic, suggest, off, kind of day, setting rules while arranging, tiles untouched, phone width');

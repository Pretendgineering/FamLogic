// Browser checks for Budget budgets and goals (S28 task 2): a budget is made with typed amounts that go out as exact minor
// units, its report shows planned, carried in, spent and left, the period can be moved, a goal shows its plan and takes money
// toward it. Phone and desktop width; the API is mocked in memory.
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
const shots = process.env.BUDGETS_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, timezoneId: 'UTC' });
  const page = await ctx.newPage();
  const st = { budgets: [], goals: [], bodies: [], reports: [], n: 0 };
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const m = route.request().method();
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'mo', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Mo', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname.endsWith('/permissions')) return json({ entries: [{ area: 'ledger', action: 'view', allowed: true }] });
    const p = u.pathname.replace('/v1/groups/g1/ledger', '');
    if (p === '/accounts') return json({ accounts: [], totals: [], currencies: [{ code: 'EUR', digits: 2 }, { code: 'USD', digits: 2 }] });
    if (p === '/categories') return json({ categories: [{ id: 'c1', name: 'Food', flow: 'expense', archived: false }, { id: 'c2', name: 'Fun', flow: 'expense', archived: false }] });
    if (p === '/budgets' && m === 'GET') return json({ budgets: st.budgets });
    if (p === '/budgets' && m === 'POST') { const b = route.request().postDataJSON(); st.bodies.push(b); const bd = { id: 'b' + ++st.n, name: b.name, currency: b.currency, period: b.period, rollover: !!b.rollover, lines: b.lines, archived: false }; st.budgets.push(bd); return json(bd, 201); }
    if (p.endsWith('/report')) {
      const day = u.searchParams.get('day'); st.reports.push(day);
      const early = day && day < '2026-12-01';
      return json({ budgetId: 'b1', currency: 'USD', start: early ? '2026-11-01' : '2026-12-01', end: early ? '2026-11-30' : '2026-12-31', planned: { expense: 75000, income: 0 }, actual: { expense: 2500, income: 0 }, unassigned: { expense: 500, income: 0 },
        lines: [{ categoryId: 'c1', flow: 'expense', limit: 30000, carry: 45000, available: 75000, actual: 2500, left: 72500 }] });
    }
    if (p === '/goals' && m === 'GET') return json({ goals: st.goals });
    if (p === '/goals' && m === 'POST') { const b = route.request().postDataJSON(); st.bodies.push(b); const g = { id: 'g' + ++st.n, name: b.name, currency: b.currency, target: b.target, deadline: b.deadline, archived: false, saved: 0, remaining: b.target, permille: 0, reached: false, plan: [3334, 3334, 3333] }; st.goals.push(g); return json(g, 201); }
    if (p.endsWith('/contributions') && m === 'POST') { const b = route.request().postDataJSON(); st.bodies.push(b); const g = st.goals[0]; g.saved += b.amount; g.remaining = g.target - g.saved; g.permille = Math.floor((g.saved * 1000) / g.target); g.plan = [2500, 2500, 2500]; return json(g, 201); }
    return json({});
  });
  await page.goto(base + '#/groups/ledger');
  await page.getByRole('tab', { name: 'Budgets' }).click();
  await page.getByText('No budgets yet.').waitFor();
  await page.getByRole('button', { name: 'Make a budget' }).click();
  await page.getByLabel('Name').fill('December');
  await page.getByLabel('Carry what is left over into the next period').check();
  await page.getByLabel('Category').selectOption('c1');
  await page.getByLabel('Amount for each period').fill('300');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('72').first().waitFor();
  const b = st.bodies.at(-1);
  check(b.lines[0].limit === 30000 && b.rollover === true && b.period === 'month' && b.currency === 'USD', `${label}: the budget went out wrong: ${JSON.stringify(b)}`);
  check(await page.getByText('carried in').count() === 1, `${label}: the carried-in amount is not shown`);
  check(await page.getByText(/Not in any line/).count() === 1, `${label}: the unassigned spending is not shown`);
  await page.getByRole('button', { name: 'Earlier period' }).click();
  await page.waitForFunction(() => document.body.innerText.includes('2026-11-01'));
  check(st.reports.at(-1) === '2026-11-30', `${label}: Earlier period did not ask for the day before the period: ${st.reports.at(-1)}`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll in budgets`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-budget-report.png`), fullPage: true });

  await page.getByRole('tab', { name: 'Goals' }).click();
  await page.getByText('No savings goals yet.').waitFor();
  await page.getByRole('button', { name: 'Add a goal' }).click();
  await page.getByLabel('Name').fill('Bike');
  await page.getByLabel('Target amount').fill('100.01');
  await page.getByLabel('By when, if there is a date').fill('2027-02-28');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('Put by about 33.34 USD a month for 3 months.', { exact: false }).waitFor();
  check(st.bodies.at(-1).target === 10001, `${label}: the goal target was not 10001`);
  await page.getByRole('button', { name: 'Put toward Bike' }).click();
  await page.getByLabel('Amount in USD').fill('25.01');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('25%').waitFor();
  check(st.bodies.at(-1).amount === 2501, `${label}: the contribution was not 2501`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll in goals`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-goals.png`), fullPage: true });
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('budget checks passed');

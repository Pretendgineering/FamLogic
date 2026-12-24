// Browser checks for the Forecast screen (S28 task 8): what falls due per currency against cash on hand, the warnings,
// how accounts run, pay periods, estimates marked as such, the controls sent to the server, and the family's tab at its
// own address.
// Phone and desktop width; the API is mocked in memory.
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
const shots = process.env.FORECAST_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, timezoneId: 'UTC' });
  const page = await ctx.newPage();
  const st = { asks: [], familyAsks: [], pays: [] };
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
    if (u.pathname.endsWith('/permissions')) return json({ entries: [{ area: 'ledger', action: 'view', allowed: true }, { area: 'householdbills', action: 'view', allowed: true }, { area: 'householdbills', action: 'create_shared', allowed: true }] });
    if (u.pathname.endsWith('/permissions')) return json({ entries: [{ area: 'ledger', action: 'view', allowed: true }, { area: 'householdbills', action: 'view', allowed: true }, { area: 'householdbills', action: 'create_shared', allowed: true }] });
    if (u.pathname === '/v1/groups/g1/household-bills/forecast') {
      st.familyAsks.push(u.search);
      return json({ from: '2026-12-20', to: '2027-02-18', period: 'month', items: [{ date: '2026-12-22', kind: 'bill', name: 'Electric', currency: 'USD', amount: 12000, estimated: false, overdue: false, billId: 'f1' }], currencies: [{ currency: 'USD', obligations: 12000, estimated: 0, known: false, available: 0, left: 0, short: false }], accounts: [], periods: [{ currency: 'USD', start: '2026-12-01', end: '2026-12-31', obligations: 12000, count: 1 }] });
    }
    if (u.pathname.startsWith('/v1/groups/g1/household-bills')) return json({ bills: [], occurrences: [], subscriptions: [] });
    const p = u.pathname.replace('/v1/groups/g1/ledger', '');
    if (p === '/accounts') return json({ accounts: [{ id: 'a1', name: 'Bank', kind: 'checking', currency: 'USD', opening: 0, archived: false, balance: 100000, cleared: 0, count: 0 }], totals: [], currencies: [{ code: 'USD', digits: 2 }, { code: 'EUR', digits: 2 }] });
    if (p === '/categories') return json({ categories: [] });
    if (p === '/transactions') return json({ transactions: [] });
    if (p === '/pays' && m === 'GET') return json({ pays: [{ id: 'p1', name: 'Job', currency: 'USD', amount: 250000, start: '2027-01-05', rule: 'FREQ=MONTHLY', accountId: 'a1' }] });
    if (p === '/pays' && m === 'POST') { st.pays.push(route.request().postDataJSON()); return json({ id: 'p2', name: 'Side work', currency: 'USD', amount: 12000, start: '2027-01-10', rule: 'FREQ=WEEKLY', accountId: 'a1' }, 201); }
    if (p === '/bills/forecast') {
      st.asks.push(u.search);
      const PERIOD = u.searchParams.get('period');
      return json({ from: '2026-12-20', to: '2027-02-18', period: PERIOD, items: [
        { date: '2026-12-20', kind: 'bill', name: 'Rent', currency: 'USD', amount: 90000, estimated: false, overdue: true, accountId: 'a1', billId: 'b1' },
        { date: '2026-12-28', kind: 'bill', name: 'Water', currency: 'USD', amount: 4051, estimated: true, overdue: false, billId: 'b2' },
        { date: '2027-01-05', kind: 'subscription', name: 'Films', currency: 'USD', amount: 1599, estimated: false, overdue: false, subscriptionId: 's1' },
        { date: '2026-12-24', kind: 'bill', name: 'Museum', currency: 'EUR', amount: 900, estimated: false, overdue: false, billId: 'b3' }],
      currencies: [{ currency: 'EUR', obligations: 900, estimated: 0, known: false, available: 0, left: 0, short: false },
        { currency: 'USD', obligations: 95650, estimated: 4051, known: true, available: 100000, left: 4350, short: false }],
      accounts: [{ id: 'a1', name: 'Bank', currency: 'USD', balance: 100000, lowest: 10000, lowestOn: '2026-12-20', ending: 4350, short: false }],
      periods: [{ currency: 'USD', start: '2026-12-01', end: '2026-12-31', obligations: 94051, count: 2 }, { currency: 'USD', start: '2027-01-01', end: '2027-01-31', obligations: 1599, count: 1 }, { currency: 'EUR', start: '2026-12-01', end: '2026-12-31', obligations: 900, count: 1 }] });
    }
    return json({});
  });
  await page.goto(base + '#/groups/ledger');
  await page.getByRole('tab', { name: 'Forecast' }).click();
  await page.getByText('Rent').first().waitFor();
  check(st.asks.at(-1) === '?days=60&period=month', `${label}: the default look ahead was not asked for: ${st.asks.at(-1)}`);
  check(await page.getByText(/956\.50 USD due/).count() === 1, `${label}: the dollars due are missing`);
  check(await page.getByText(/40\.51 USD of that is an estimate/).count() === 1, `${label}: the estimate total is missing`);
  check(await page.getByText(/No cash account in EUR to compare with/).count() === 1, `${label}: euros were compared with dollars or the missing account is not said`);
  check(await page.getByText(/1,000\.00 USD on hand/).count() === 1, `${label}: cash on hand is missing`);
  check(await page.getByText(/Past due, counted as today/).count() === 1, `${label}: the past-due note is missing`);
  check(await page.getByText(/40\.51 USD \(estimate\)/).count() === 1, `${label}: the estimate is not marked`);
  check(await page.getByText('Stays above zero').count() === 1, `${label}: the account state is missing`);
  check(await page.getByRole('list', { name: 'By pay period' }).locator('li').count() === 3, `${label}: pay periods are not one per currency and period`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  check(await page.getByText('Your pay').count() >= 1 && await page.getByText(/2,500\.00 USD/).count() >= 1, `${label}: the pay schedule is not listed`);
  await page.getByRole('button', { name: 'Add pay you expect' }).click();
  await page.getByLabel('Name').fill('Side work');
  await page.getByLabel(/^Amount in/).fill('120.00');
  await page.getByLabel('Repeats').selectOption('FREQ=WEEKLY');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.waitForTimeout(250);
  check(st.pays.length === 1 && st.pays[0].amount === 12000 && st.pays[0].rule === 'FREQ=WEEKLY' && st.pays[0].currency === 'USD' && st.pays[0].accountId === undefined, `${label}: the pay schedule was not sent right: ${JSON.stringify(st.pays)}`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-forecast.png`), fullPage: true });
  await page.getByLabel('Look ahead').selectOption('90');
  await page.getByLabel('Group by').selectOption('week');
  await page.waitForTimeout(150);
  check(st.asks.at(-1) === '?days=90&period=week', `${label}: the chosen window was not sent: ${st.asks.at(-1)}`);
  await page.getByRole('tab', { name: "The family's" }).click();
  await page.getByText('Electric').first().waitFor();
  check(st.familyAsks.length > 0 && await page.getByText(/Only you can see this ledger/).count() === 0, `${label}: the family's forecast is not read from its own address`);
  check(await page.getByText('Your pay').count() === 0 && await page.getByText('Add pay you expect').count() === 0, `${label}: the family's forecast offers a pay schedule`);
  check(await page.getByText(/No cash account/).count() === 0, `${label}: the family's forecast mentions cash accounts`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-family-forecast.png`), fullPage: true });
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Forecast checks passed: due per currency, cash on hand, estimates, past due, accounts, pay periods, controls, the family\'s tab, phone and desktop width');

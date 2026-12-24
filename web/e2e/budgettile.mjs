// Browser checks for the Budget tiles on Home: the bills coming up, this month's bills paid against expected,
// and the balances, each per currency and never added together; a person refused by the server sees the tile's
// refusal line. The tiles open Budget. Phone and desktop width;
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
const shots = process.env.BUDGETTILE_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  let refuse = false;
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, items: [
      { id: 'b1', tile: 'budget.bills', w: 2, h: 2, col: 0, row: 0 },
      { id: 'b2', tile: 'budget.month', w: 2, h: 2, col: 2, row: 0 },
      { id: 'b3', tile: 'budget.balances', w: 2, h: 2, col: 0, row: 2 }], managed: false });
    if (u.pathname.startsWith('/v1/groups/g1/ledger') && refuse) return json({ error: 'no such entry' }, 403);
    if (u.pathname === '/v1/groups/g1/ledger/accounts') return json({ accounts: [], totals: [{ currency: 'EUR', balance: 12345, cleared: 0 }, { currency: 'USD', balance: 250000, cleared: 0 }], currencies: [{ code: 'USD', digits: 2 }, { code: 'EUR', digits: 2 }] });
    if (u.pathname === '/v1/groups/g1/ledger/bills/forecast') return json({ from: '2026-12-20', to: '2027-01-19', period: 'month', items: [
      { date: '2026-12-20', kind: 'bill', name: 'Rent', currency: 'USD', amount: 90000, estimated: false, overdue: true },
      { date: '2026-12-28', kind: 'bill', name: 'Water', currency: 'USD', amount: 4051, estimated: true, overdue: false },
      { date: '2027-01-05', kind: 'subscription', name: 'Films', currency: 'USD', amount: 1599, estimated: false, overdue: false }], currencies: [], accounts: [], periods: [] });
    if (u.pathname === '/v1/groups/g1/ledger/bills/occurrences') return json({ occurrences: [
      { billId: 'b1', name: 'Rent', currency: 'USD', date: '2026-12-20', expected: 90000, variable: false, paid: 30000, outstanding: 60000, status: 'partial', overdue: false, autopay: false, payments: [] },
      { billId: 'b2', name: 'Museum', currency: 'EUR', date: '2026-12-24', expected: 900, variable: false, paid: 0, outstanding: 900, status: 'upcoming', overdue: false, autopay: false, payments: [] },
      { billId: 'b3', name: 'Skipped', currency: 'USD', date: '2026-12-25', expected: 5000, variable: false, paid: 0, outstanding: 0, status: 'skipped', overdue: false, autopay: false, payments: [] }] });
    return json({ tasks: [], events: [], occurrences: [], items: [], members: [], calendars: [] });
  });
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  await page.getByText('Rent').first().waitFor();
  check(await page.getByText(/Past due, 900\.00 USD/).count() === 1, `${label}: the past-due bill is not shown as such`);
  check(await page.getByText(/40\.51 USD \(estimate\)/).count() === 1, `${label}: the estimate is not marked`);
  check(await page.getByText('Films').count() === 0, `${label}: a subscription showed among the bills`);
  await page.getByText(/300\.00 USD paid of 900\.00 USD/).first().waitFor();
  check(await page.getByText(/0\.00 EUR paid of 9\.00 EUR/).count() === 1, `${label}: euros are not shown on their own`);
  check(await page.getByText(/5,?0\.00 USD|500\.00 USD expected/).count() === 0, `${label}: a skipped bill was counted`);
  check(await page.getByText('2,500.00 USD').count() === 1 && await page.getByText('123.45 EUR').count() === 1, `${label}: balances are not one per currency`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll on Home`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-budget-tiles.png`), fullPage: true });
  await page.getByRole('link', { name: 'Open Budget' }).first().click();
  check(page.url().includes('#/groups/ledger'), `${label}: a tile did not open Budget: ${page.url()}`);
  // The server refuses (a shared screen, or someone without the area): each tile says so and shows nothing.
  refuse = true;
  await page.goto(base);
  await page.waitForSelector('section[aria-label=Home]');
  await page.getByText('You cannot see your budget in this group').first().waitFor();
  check(await page.getByText('You cannot see your budget in this group').count() === 3 && await page.getByText('Rent').count() === 0, `${label}: a refused tile showed something or not its refusal line`);
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) { console.error('Budget tile checks failed:\n- ' + failures.join('\n- ')); process.exit(1); }
console.log('Budget tile checks passed: bills coming up, month, balances per currency, refusal, phone and desktop width');

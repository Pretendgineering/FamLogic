// Browser checks for the Bills screen (S28 task 4b/4c): due and settled lists, the part-paid amount, paying, skipping,
// removing a payment, adding a bill, and the family's bills tab at its own address. Phone and desktop width; the API is
// mocked in memory.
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
const shots = process.env.BILLS_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, timezoneId: 'UTC' });
  const page = await ctx.newPage();
  const st = { paid: [], marks: [], saved: [], removed: [], familyHits: [] };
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
    if (u.pathname.startsWith('/v1/groups/g1/household-bills')) {
      st.familyHits.push(m + ' ' + u.pathname.replace('/v1/groups/g1/household-bills', ''));
      if (u.pathname.endsWith('/occurrences')) return json({ occurrences: [{ billId: 'h1', name: 'Rent', payee: 'Landlord', currency: 'USD', date: '2026-12-28', expected: 120000, variable: false, paid: 0, outstanding: 120000, status: 'upcoming', overdue: false, autopay: false, payments: [] }] });
      if (m === 'GET') return json({ bills: [{ id: 'h1', name: 'Rent', payee: 'Landlord', currency: 'USD', autopay: false, graceDays: 0, dueSoonDays: 3, archived: false, terms: [{ from: '2026-01-01', start: '2026-12-28', rule: 'FREQ=MONTHLY', amount: 120000, variable: false }] }] });
      return json({}, 201);
    }
    const p = u.pathname.replace('/v1/groups/g1/ledger', '');
    if (p === '/accounts') return json({ accounts: [{ id: 'a1', name: 'Bank', kind: 'checking', currency: 'USD', opening: 0, archived: false, balance: 0, cleared: 0, count: 0 }], totals: [], currencies: [{ code: 'USD', digits: 2 }] });
    if (p === '/categories') return json({ categories: [] });
    if (p === '/transactions') return json({ transactions: [] });
    if (p === '/imports/preview') {
      const b = route.request().postDataJSON(); st.previews.push(b);
      if (!b.mapping?.dateOrder) return json({ format: 'csv', currency: 'USD', rows: [], warnings: [], headers: ['Date', 'Description', 'Amount'], mapping: mapping(), problem: 'The dates could be month first or day first: choose which the file uses.' });
      return json({ format: 'csv', currency: 'USD', headers: ['Date', 'Description', 'Amount'], mapping: mapping({ dateOrder: b.mapping.dateOrder }), warnings: ['Line 4 was left out: the date could not be read.'], rows: [
        { index: 0, status: 'new', date: '2026-04-03', amount: -450, payee: 'Cafe' },
        { index: 1, status: 'duplicate', date: '2026-04-03', amount: -1999, payee: 'Market', matchId: 't1' },
        { index: 2, status: 'possible', date: '2026-05-06', amount: -600, payee: 'Bakery', matchId: 't2' },
        { index: 3, status: 'new', date: '2026-05-07', amount: 200000, payee: 'Pay' }] });
    }
    if (p === '/imports') { const b = route.request().postDataJSON(); st.imports.push(b); return json({ added: b.rows.length }, 201); }
    if (p === '/bills') {
      if (m === 'POST') { const b = route.request().postDataJSON(); st.saved.push(b); return json({ id: 'b9', name: b.name, currency: b.currency, autopay: false, graceDays: 0, dueSoonDays: 3, archived: false, terms: [] }, 201); }
      return json({ bills: [{ id: 'b1', name: 'Electric', payee: 'City Power', currency: 'USD', autopay: false, graceDays: 0, dueSoonDays: 3, archived: false, terms: [{ from: '2026-01-01', start: '2026-12-20', rule: 'FREQ=MONTHLY', amount: 8000, variable: false }] }] });
    }
    if (p.startsWith('/bills/occurrences')) return json({ occurrences: [
      { billId: 'b1', name: 'Electric', payee: 'City Power', currency: 'USD', date: '2026-12-20', expected: 8000, variable: false, paid: 3000, outstanding: 5000, status: 'overdue', overdue: true, autopay: false, payments: [{ id: 'p1', billId: 'b1', occurrence: '2026-12-20', date: '2026-12-21', amount: 3000, linked: false }], matches: ['t5'] },
      { billId: 'b1', name: 'Electric', payee: 'City Power', currency: 'USD', date: '2026-11-20', expected: 8000, variable: false, paid: 8000, outstanding: 0, status: 'paid', overdue: false, autopay: false, payments: [] },
    ] });
    if (p === '/bills/b1/payments') { st.paid.push(route.request().postDataJSON()); return json({}, 201); }
    if (p === '/bills/b1/payments/p1') { st.removed.push('p1'); return route.fulfill({ status: 204 }); }
    if (p.startsWith('/bills/b1/occurrences/')) { st.marks.push(route.request().postDataJSON()); return json({}); }
    return json({});
  });
  await page.goto(base + '#/groups/ledger');
  await page.getByRole('tab', { name: 'Bills' }).click();
  await page.getByText('Overdue').waitFor();
  await page.getByText(/This month in USD/).first().waitFor();
  check(await page.getByText(/This month in USD/).count() === 1, `${label}: the month total is missing`);
  await page.getByText(/50\.00 USD left/).first().waitFor();
  check(await page.getByText(/50\.00 USD left/).count() === 1, `${label}: the part-paid amount left is not shown`);
  await page.getByText('Settled').first().waitFor();
  check(await page.getByText('Settled').count() === 1, `${label}: settled section missing`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-bills.png`), fullPage: true });
  await page.getByRole('button', { name: 'Pay Electric' }).click();
  await page.getByLabel(/^Amount in USD/).fill('50.00');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByRole('button', { name: 'Pay Electric' }).waitFor();
  check(st.paid.length === 1 && st.paid[0].amount === 5000 && st.paid[0].occurrence === '2026-12-20', `${label}: the payment was not sent as 5000 for the 20th: ${JSON.stringify(st.paid)}`);
  await page.getByRole('button', { name: 'Skip Electric this time' }).click();
  check(st.marks.at(-1)?.state === 'skipped', `${label}: skip was not sent`);
  await page.getByRole('button', { name: /Remove payment of/ }).click();
  check(st.removed.length === 1, `${label}: the payment was not removed`);
  await page.getByRole('button', { name: 'Add a bill' }).click();
  await page.getByLabel('Name').fill('Water');
  await page.getByLabel(/^Amount in/).fill('45.50');
  await page.getByLabel('Make a chore ahead of each due date').selectOption('3');
  await page.getByText('The chore is private to you.').waitFor();
  check((await page.getByText('Who the chore is for').count()) === 0, `${label}: a personal bill offered to name people`);
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByRole('button', { name: 'Add a bill' }).waitFor();
  check(st.saved.length === 1 && st.saved[0].name === 'Water' && st.saved[0].amount === 4550 && st.saved[0].rule === 'FREQ=MONTHLY', `${label}: the new bill was not sent right: ${JSON.stringify(st.saved)}`);
  check(st.saved[0].choreLead === 3 && st.saved[0].choreAssignees.length === 0, `${label}: the chore setting was not sent: ${JSON.stringify(st.saved[0])}`);
  // The family's bills: their own tab, their own address, a note about sharing, no expense option.
  await page.getByRole('tab', { name: "The family's" }).click();
  await page.getByText('Rent').first().waitFor();
  await page.getByText(/Shared with the grown-ups/).first().waitFor();
  check(await page.getByText(/Shared with the grown-ups/).count() === 1, `${label}: the family's tab does not say who it is shared with`);
  check(await page.getByText(/Only you can see this ledger/).count() === 0, `${label}: the personal-ledger line shows on the family's bills`);
  check(st.familyHits.some((h) => h === 'GET ') && st.familyHits.some((h) => h.includes('occurrences')), `${label}: the family's bills were not read from their own address: ${JSON.stringify(st.familyHits)}`);
  await page.getByRole('button', { name: 'Pay Rent' }).click();
  check(await page.getByText('Also add it as an expense').count() === 0, `${label}: a family bill offered to add an expense`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-family-bills.png`), fullPage: true });
  await page.getByRole('button', { name: 'Cancel' }).click();
  await page.getByRole('tab', { name: 'Mine' }).click();
  await page.getByText('Overdue').waitFor();
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Bills checks passed: due and settled lists, part-paid amount, pay, skip, remove payment, add a bill, phone and desktop width');

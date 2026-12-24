// Browser checks for Budget (S28 task 1): add an account, add a transaction (amounts typed as text become exact minor units),
// a split must add up before it can be saved, a transfer offers only accounts in the same currency, a deleted transfer takes
// both sides, and totals stay one per currency. Phone and desktop width; the API is mocked in memory.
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
const shots = process.env.LEDGER_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
const currencies = [{ code: 'EUR', digits: 2 }, { code: 'JPY', digits: 0 }, { code: 'USD', digits: 2 }];

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, timezoneId: 'UTC' });
  const page = await ctx.newPage();
  const st = { accounts: [], cats: [{ id: 'c1', name: 'Food', flow: 'expense', archived: false }, { id: 'c2', name: 'Fun', flow: 'expense', archived: false }], txns: [], bodies: [], n: 0 };
  const view = () => {
    const accounts = st.accounts.map((a) => {
      const mine = st.txns.filter((t) => t.accountId === a.id);
      return { ...a, balance: a.opening + mine.reduce((s, t) => s + t.amount, 0), cleared: a.opening + mine.filter((t) => t.status === 'cleared').reduce((s, t) => s + t.amount, 0), count: mine.length };
    });
    const totals = {};
    for (const a of accounts.filter((x) => !x.archived)) { totals[a.currency] ??= { currency: a.currency, balance: 0, cleared: 0 }; totals[a.currency].balance += a.balance; totals[a.currency].cleared += a.cleared; }
    return { accounts, totals: Object.values(totals), currencies };
  };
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
    if (u.pathname.endsWith('/permissions') || u.pathname.includes('/permissions/')) return json({ entries: [{ area: 'ledger', action: 'view', allowed: true }, { area: 'ledger', action: 'create_personal', allowed: true }] });
    const p = u.pathname.replace('/v1/groups/g1/ledger', '');
    if (p === '/accounts' && m === 'GET') return json(view());
    if (p === '/accounts' && m === 'POST') { const b = route.request().postDataJSON(); st.bodies.push(b); const a = { id: 'a' + ++st.n, name: b.name, kind: b.kind, currency: b.currency, opening: b.opening ?? 0, archived: false }; st.accounts.push(a); return json(a, 201); }
    if (p.startsWith('/accounts/') && m === 'PUT') { const b = route.request().postDataJSON(); const a = st.accounts.find((x) => x.id === p.split('/')[2]); a.name = b.name; a.archived = !!b.archived; return json(a); }
    if (p === '/categories') return json({ categories: st.cats });
    if (p === '/transactions' && m === 'GET') { const id = u.searchParams.get('accountId'); return json({ transactions: st.txns.filter((t) => !id || t.accountId === id).sort((x, y) => (y.date + y.id).localeCompare(x.date + x.id)) }); }
    if (p === '/transactions' && m === 'POST') { const b = route.request().postDataJSON(); st.bodies.push(b); const a = st.accounts.find((x) => x.id === b.accountId); const t = { id: 't' + ++st.n, accountId: b.accountId, currency: a.currency, date: b.date, amount: b.amount, payee: b.payee, note: b.note, categoryId: b.categoryId, splits: b.splits, status: b.status }; st.txns.push(t); return json(t, 201); }
    if (p === '/transfers') { const b = route.request().postDataJSON(); st.bodies.push(b); const a = st.accounts.find((x) => x.id === b.fromAccountId); const tid = 'tr' + ++st.n; const out = [{ id: 't' + ++st.n, accountId: b.fromAccountId, currency: a.currency, date: b.date, amount: -b.amount, status: 'cleared', transferId: tid }, { id: 't' + ++st.n, accountId: b.toAccountId, currency: a.currency, date: b.date, amount: b.amount, status: 'cleared', transferId: tid }]; st.txns.push(...out); return json({ transactions: out }, 201); }
    if (p.startsWith('/transactions/') && m === 'DELETE') { const t = st.txns.find((x) => x.id === p.split('/')[2]); st.txns = st.txns.filter((x) => x.id !== t.id && !(t.transferId && x.transferId === t.transferId)); return route.fulfill({ status: 204 }); }
    return json({});
  });
  await page.goto(base + '#/groups/ledger');
  await page.getByText('Only you can see this ledger').waitFor();
  // The header shows before the accounts have loaded, so wait for the empty state itself.
  await page.getByText('No accounts yet').first().waitFor();
  check(await page.getByText('No accounts yet').count() === 1, `${label}: the empty state is missing`);

  // an account with a starting balance typed as text
  await page.getByRole('button', { name: 'Add an account' }).click();
  await page.getByLabel('Name').fill('Wallet');
  await page.getByLabel('Balance now, if it is not zero').fill('50.10');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('Wallet').first().waitFor();
  check(st.bodies.at(-1).opening === 5010 && st.bodies.at(-1).currency === 'USD', `${label}: the opening balance was not exact minor units: ${JSON.stringify(st.bodies.at(-1))}`);
  await page.getByRole('button', { name: 'Add an account' }).click();
  await page.getByLabel('Name').fill('Trip euros');
  await page.getByLabel('Currency').selectOption('EUR');
  await page.getByLabel('Balance now, if it is not zero').fill('1,5');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('Trip euros').first().waitFor();
  check(st.bodies.at(-1).opening === 150, `${label}: 1,5 was not read as one euro fifty`);
  check(await page.getByRole('list', { name: 'Account totals' }).locator('li').count() === 2, `${label}: totals are not one per currency`);

  // a bad amount shows a reason and sends nothing
  await page.getByRole('button', { name: 'Show Wallet' }).click();
  await page.getByRole('button', { name: 'Add a transaction' }).click();
  await page.getByLabel('Amount in USD').fill('12.345');
  await page.getByLabel('Payee').fill('Cafe');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('Enter an amount above zero with up to 2 decimals.').waitFor();
  const before = st.txns.length;
  check(before === 0, `${label}: a bad amount was sent`);
  await page.getByLabel('Amount in USD').fill('19.99');
  await page.getByLabel('Category').first().selectOption('c1');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('Cafe').first().waitFor();
  check(st.txns[0].amount === -1999 && st.txns[0].categoryId === 'c1', `${label}: 19.99 did not go out as -1999: ${JSON.stringify(st.txns[0])}`);
  check(await page.getByText(/30[.,]11 USD/).count() >= 1, `${label}: the new balance 30.11 is not shown`);

  // a split cannot be saved until it adds up
  await page.getByRole('button', { name: 'Add a transaction' }).click();
  await page.getByLabel('Amount in USD').fill('10.01');
  await page.getByLabel('Split between categories').check();
  const sels = page.getByLabel('Category');
  await sels.nth(0).selectOption('c1');
  await sels.nth(1).selectOption('c2');
  const amounts = page.getByLabel('Amount', { exact: true });
  await amounts.nth(0).fill('6');
  await amounts.nth(1).fill('4');
  await page.getByText('0.01 USD still to place.', { exact: false }).waitFor();
  check(await page.getByRole('button', { name: 'Save' }).isDisabled(), `${label}: a split one cent short could be saved`);
  await amounts.nth(1).fill('4.01');
  await page.getByText('The parts add up to the amount.').waitFor();
  check(!(await page.getByRole('button', { name: 'Save' }).isDisabled()), `${label}: a split that adds up could not be saved`);
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('split', { exact: false }).first().waitFor();
  const sp = st.txns.at(-1).splits;
  check(sp.length === 2 && sp[0].amount + sp[1].amount === -1001, `${label}: split parts do not add up: ${JSON.stringify(sp)}`);

  // transfers are only between accounts in the same currency
  await page.getByRole('button', { name: 'Show Wallet' }).click();
  check(await page.getByRole('button', { name: 'Move money between accounts' }).count() === 0, `${label}: a transfer was offered with only one USD account`);
  await page.getByRole('button', { name: 'Add an account' }).click();
  await page.getByLabel('Name').fill('Savings');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('Savings').first().waitFor();
  await page.getByRole('button', { name: 'Show Wallet' }).click();
  await page.getByRole('button', { name: 'Move money between accounts' }).click();
  const toOptions = await page.getByLabel('To').locator('option').allTextContents();
  check(toOptions.length === 1 && toOptions[0] === 'Savings', `${label}: the transfer targets are not just same-currency accounts: ${toOptions}`);
  await page.getByLabel('Amount').fill('5');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByText('Transfer').first().waitFor();
  check(st.bodies.at(-1).amount === 500, `${label}: the transfer amount was not 500`);
  await page.getByRole('button', { name: 'Delete this transfer' }).click();
  await page.waitForTimeout(300);
  check(!st.txns.some((t) => t.transferId), `${label}: deleting a transfer left a side behind`);

  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-budget.png`), fullPage: true });
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('ledger checks passed');

// Browser checks for importing a statement (S28 task 3): a file is chosen, the preview marks what is new and what may already be
// there, only the ticked rows are sent, and a file whose date order is unclear asks for it before reading. Phone and desktop
// width; the API is mocked in memory.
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
const shots = process.env.IMPORT_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
const mapping = (extra = {}) => ({ hasHeader: true, date: 0, amount: 2, debit: -1, credit: -1, payee: 1, note: -1, delimiter: ',', ...extra });

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, timezoneId: 'UTC' });
  const page = await ctx.newPage();
  const st = { previews: [], imports: [] };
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
    return json({});
  });
  await page.goto(base + '#/groups/ledger');
  await page.getByRole('button', { name: 'Import a statement' }).click();
  await page.locator('input[type=file]').setInputFiles({ name: 'statement.csv', mimeType: 'text/csv', buffer: Buffer.from('Date,Description,Amount\n03/04/2026,Cafe,-4.50\n') });
  await page.getByText('The dates could be month first or day first').waitFor();
  check(await page.getByText('Choose a file').count() + await page.getByText('Choose another file').count() === 1, `${label}: the file button is missing`);
  await page.getByLabel('Dates are written').selectOption('dmy');
  await page.getByRole('button', { name: 'Read the file again' }).click();
  await page.getByText('4 rows read.').waitFor();
  check(st.previews.at(-1).mapping.dateOrder === 'dmy' && st.previews.at(-1).format === 'csv', `${label}: the chosen date order was not sent: ${JSON.stringify(st.previews.at(-1))}`);
  check(await page.getByText('Line 4 was left out').count() === 1, `${label}: the warning is not shown`);
  const boxes = page.getByRole('checkbox');
  check(await boxes.nth(0).isChecked() && !(await boxes.nth(1).isChecked()) && !(await boxes.nth(2).isChecked()) && await boxes.nth(3).isChecked(), `${label}: only the new rows should start ticked`);
  check(await page.getByText('Already there').count() === 1 && await page.getByText('May already be there').count() === 1, `${label}: the statuses are not worded`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-import.png`), fullPage: true });
  await boxes.nth(2).check();
  await page.getByRole('button', { name: 'Add 3 rows' }).click();
  await page.getByText('Import into Bank').waitFor({ state: 'detached' });
  const sent = st.imports.at(-1);
  check(sent && sent.rows.length === 3 && sent.rows.map((r) => r.amount).join() === '-450,-600,200000' && sent.accountId === 'a1', `${label}: the wrong rows were sent: ${JSON.stringify(sent)}`);
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('import checks passed');

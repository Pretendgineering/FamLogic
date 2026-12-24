// Browser checks for the Subscriptions screen (S28 task 5): totals per currency, yearly and monthly cost, flags, price
// history, the cancel link, status and review changes, adding and deleting, and the family's tab at its own address.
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
const shots = process.env.SUBS_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, timezoneId: 'UTC' });
  const page = await ctx.newPage();
  const st = { saved: [], deleted: [], familyHits: [] };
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
    if (u.pathname.startsWith('/v1/groups/g1/household-bills/subscriptions')) {
      st.familyHits.push(m);
      return json({ subscriptions: [{ id: 'f1', name: 'Films', currency: 'USD', cycle: 'monthly', amount: 1599, renews: '2027-01-09', state: 'keep', review: 'none', prices: [{ from: '2026-01-01', amount: 1599 }], nextRenewal: '2027-01-09', annual: 19188, monthly: 1599, flags: [] }], totals: [{ currency: 'USD', count: 1, annual: 19188, monthly: 1599, savings: 0 }] });
    }
    if (u.pathname.startsWith('/v1/groups/g1/household-bills')) return json({ bills: [], occurrences: [] });
    const p = u.pathname.replace('/v1/groups/g1/ledger', '');
    if (p === '/accounts') return json({ accounts: [{ id: 'a1', name: 'Bank', kind: 'checking', currency: 'USD', opening: 0, archived: false, balance: 0, cleared: 0, count: 0 }], totals: [], currencies: [{ code: 'USD', digits: 2 }] });
    if (p === '/categories') return json({ categories: [] });
    if (p === '/transactions') return json({ transactions: [] });
    if (p === '/subscriptions' && m === 'GET') return json({ subscriptions: [{ id: 's1', name: 'Tune', provider: 'TuneCo', kind: 'Music', currency: 'USD', cycle: 'monthly', amount: 1000, renews: '2027-01-05', trialEnds: '2026-12-26', cancelUrl: 'https://example.org/cancel', cancelNotes: 'Settings, then Plan.', state: 'keep', review: 'monthly', prices: [{ from: '2026-01-01', amount: 900 }, { from: '2026-10-01', amount: 1000 }], nextRenewal: '2027-01-05', annual: 12000, monthly: 1000, flags: ['trial_ending', 'possible_overlap'] }, { id: 's2', name: 'Songs', currency: 'USD', cycle: 'yearly', amount: 6000, renews: '2027-03-01', state: 'plan_to_cancel', review: 'none', prices: [{ from: '2026-03-01', amount: 6000 }], nextRenewal: '2027-03-01', annual: 6000, monthly: 500, flags: ['possible_overlap'] }], totals: [{ currency: 'USD', count: 2, annual: 18000, monthly: 1500, savings: 6000 }] });
    if (p === '/subscriptions' && m === 'POST') { st.saved.push(route.request().postDataJSON()); return json({ id: 's1', name: 'Tune', provider: 'TuneCo', kind: 'Music', currency: 'USD', cycle: 'monthly', amount: 1000, renews: '2027-01-05', trialEnds: '2026-12-26', cancelUrl: 'https://example.org/cancel', cancelNotes: 'Settings, then Plan.', state: 'keep', review: 'monthly', prices: [{ from: '2026-01-01', amount: 900 }, { from: '2026-10-01', amount: 1000 }], nextRenewal: '2027-01-05', annual: 12000, monthly: 1000, flags: ['trial_ending', 'possible_overlap'] }, 201); }
    if (p.startsWith('/subscriptions/') && m === 'PUT') { st.saved.push(route.request().postDataJSON()); return json({ id: 's1', name: 'Tune', provider: 'TuneCo', kind: 'Music', currency: 'USD', cycle: 'monthly', amount: 1000, renews: '2027-01-05', trialEnds: '2026-12-26', cancelUrl: 'https://example.org/cancel', cancelNotes: 'Settings, then Plan.', state: 'keep', review: 'monthly', prices: [{ from: '2026-01-01', amount: 900 }, { from: '2026-10-01', amount: 1000 }], nextRenewal: '2027-01-05', annual: 12000, monthly: 1000, flags: ['trial_ending', 'possible_overlap'] }); }
    if (p.startsWith('/subscriptions/') && m === 'DELETE') { st.deleted.push(p); return route.fulfill({ status: 204 }); }
    return json({});
  });
  await page.goto(base + '#/groups/ledger');
  await page.getByRole('tab', { name: 'Subscriptions' }).click();
  await page.getByText('Tune').first().waitFor();
  await page.getByText(/2 running in USD/).first().waitFor();
  check(await page.getByText(/2 running in USD/).count() === 1, `${label}: the totals are missing`);
  check(await page.getByText(/120\.00 USD a year, about 10\.00 USD a month/).count() >= 1, `${label}: the yearly and monthly cost are not shown`);
  check(await page.getByText('Trial ends soon').count() === 1 && await page.getByText('Possible overlap').count() === 2, `${label}: the flags are not shown`);
  await page.getByText(/9\.00 USD from/).first().waitFor();
  check(await page.getByText(/9\.00 USD from/).count() === 1, `${label}: the price history is missing`);
  check(await page.getByRole('link', { name: 'How to cancel Tune' }).getAttribute('rel') === 'noopener noreferrer', `${label}: the cancel link is not safe`);
  await page.getByText(/never cancels anything with the provider/).first().waitFor();
  check(await page.getByText(/never cancels anything with the provider/).count() === 1, `${label}: the no-contact note is missing`);
  check(!(await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)), `${label}: sideways scroll`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-subscriptions.png`), fullPage: true });
  await page.getByRole('button', { name: 'Plan to cancel for Tune' }).click();
  check(st.saved.at(-1)?.state === 'plan_to_cancel' && st.saved.at(-1)?.amount === 1000, `${label}: the status was not sent with the rest unchanged: ${JSON.stringify(st.saved.at(-1))}`);
  await page.getByRole('button', { name: 'I reviewed Tune today' }).click();
  check(st.saved.at(-1)?.reviewed === true, `${label}: reviewed today was not sent`);
  await page.getByRole('button', { name: 'Add a subscription' }).click();
  await page.getByLabel('Name').fill('News');
  await page.getByLabel(/^Price of one cycle/).fill('12.50');
  await page.getByLabel('Billed').selectOption('yearly');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.getByRole('button', { name: 'Add a subscription' }).waitFor();
  const n = st.saved.at(-1);
  check(n?.name === 'News' && n?.amount === 1250 && n?.cycle === 'yearly' && n?.currency === 'USD', `${label}: the new subscription was not sent right: ${JSON.stringify(n)}`);
  await page.getByRole('button', { name: 'Delete Songs' }).click();
  check(st.deleted.length === 1, `${label}: delete was not sent`);
  await page.getByRole('tab', { name: "The family's" }).click();
  await page.getByText('Films').first().waitFor();
  check(st.familyHits.length > 0 && await page.getByText(/Only you can see this ledger/).count() === 0, `${label}: the family's subscriptions are not read from their own address`);
  if (shots) await page.screenshot({ path: path.join(shots, `${label}-family-subscriptions.png`), fullPage: true });
  await ctx.close();
}
await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('Subscriptions checks passed: totals, costs, flags, price history, cancel link, status, review, add, delete, the family\'s tab, phone and desktop width');

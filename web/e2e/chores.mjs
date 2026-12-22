// Browser checks for the Chores tab: a chore is done and undone, an open chore is
// claimed, an adult approves what waits, an offered trade is accepted, and New
// chore will not save without a name. The API is mocked in memory.
import { createServer } from 'node:http';
import { readFileSync, existsSync } from 'node:fs';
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
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

const occ = (id, title, o = {}) => ({ id, choreId: 'c' + id, title, key: 'k' + id, mode: 'shared', status: 'open', startsAt: '2026-12-22T09:00:00Z', dueAt: '2026-12-23T09:00:00Z', opensAt: '2026-12-22T09:00:00Z', ...o });
const ctx = await browser.newContext({ viewport: { width: 390, height: 1600 } });
const page = await ctx.newPage();
const db = [occ('1', 'Take out the bins', { mode: 'open', stars: 2 }), occ('2', 'Do the dishes', { stars: 3 }), occ('3', 'Feed the cat', { mode: 'fixed', assignee: 'm3', status: 'completed', completion: { id: 'cc', performers: ['m3'], recordedBy: 'm3', onBehalf: false, at: '2026-12-22T10:00:00Z', stars: 3, starsState: 'pending' } })];
const trades = [{ id: 't1', occurrenceId: '9', choreId: 'c9', title: 'Sweep the porch', offerer: 'm3', recipient: 'm1', amount: 1, status: 'offered', needsGuardian: false, createdAt: '2026-12-22T09:00:00Z', expiresAt: '2026-12-24T09:00:00Z', responsible: 'm3' }];
let balance = 6;
const catalog = [{ id: 'r1', title: 'Movie night pick', cost: 5, approval: 'required', retired: false }, { id: 'r2', title: 'Extra screen time', cost: 12, approval: 'none', retired: false }];
let requests = [{ id: 'q1', memberId: 'm3', itemId: 'r1', title: 'Movie night pick', cost: 5, status: 'pending', at: '2026-12-22T09:00:00Z' }];
let pending = [{ occurrenceId: '3', choreId: 'c3', title: 'Feed the cat', completionId: 'cc', performers: ['m3'], stars: 3, starsPending: true, bonusPending: false, at: '2026-12-22T10:00:00Z' }];
const calls = [];
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
  if (u.pathname === '/v1/unread') return json({ counts: {} });
  if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
  if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm3', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
  if (u.pathname === '/v1/groups/g1/tasks') return json({ tasks: [] });
  if (u.pathname === '/v1/groups/g1/home' || u.pathname.endsWith('/home/starters')) return route.abort();
  if (u.pathname === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: [...['approve', 'adjust', 'manage_catalog', 'request'].map((action) => ({ area: 'rewards', action, allowed: true, source: 'preset' })), { area: 'tasks', action: 'assign', allowed: true, source: 'preset' }] });
  if (u.pathname === '/v1/groups/g1/rewards/habits/settings') return json({ enabled: true, deductions: true });
  if (u.pathname === '/v1/groups/g1/rewards/habits') return json({ habits: [{ id: 'h1', title: 'Made the bed', kind: 'build', points: 1, retired: false }, { id: 'h2', title: 'Toys left out', kind: 'deduct', points: 2, retired: false }] });
  if (u.pathname === '/v1/groups/g1/rewards/habits/h2/record') { calls.push('POST habit h2 ' + req.postData()); return json({ id: 'e9', memberId: 'm3', amount: -2, kind: 'adjust', actor: 'm1', at: '2026-12-22T11:00:00Z' }); }
  if (u.pathname === '/v1/groups/g1/chores/fairness') return json({ from: '2026-12-21', to: '2026-12-28', measure: 'count', members: [{ memberId: 'm1', assigned: 5, completed: 4, missed: 1, value: 4, excusedDays: 0, availableDays: 7 }, { memberId: 'm3', assigned: 3, completed: 3, missed: 0, value: 3, excusedDays: 2, availableDays: 5 }] });
  const rw = u.pathname.match(/^\/v1\/groups\/g1\/rewards\/(.*)$/);
  if (rw) {
    calls.push(`${req.method()} rewards/${rw[1]}`);
    if (rw[1] === 'ledger') return json({ memberId: 'm1', balance, entries: [] });
    if (rw[1] === 'catalog' && req.method() === 'GET') return json({ items: catalog });
    if (rw[1] === 'catalog') { catalog.push({ id: 'r3', ...req.postDataJSON(), retired: false, approval: req.postDataJSON().approval ?? 'required' }); return json(catalog.at(-1), 201); }
    if (rw[1] === 'requests') return json({ requests });
    if (rw[1] === 'requests/q1/approve') { requests[0].status = 'approved'; return json(requests[0]); }
    return route.abort();
  }
  const m = u.pathname.match(/^\/v1\/groups\/g1\/chores\/(.*)$/);
  if (!m) return route.abort();
  const rest = m[1];
  calls.push(`${req.method()} ${rest}`);
  if (rest === 'occurrences') return json({ occurrences: db.filter((o) => (u.searchParams.get('tab') === 'done') === (o.status !== 'open')) });
  if (rest === 'trades') return json({ trades });
  if (rest === 'pending') return json({ credits: pending });
  let x = rest.match(/^occurrences\/(\d+)\/(complete|undo|claim|approve)$/);
  if (x) {
    const o = db.find((q) => q.id === x[1]);
    if (x[2] === 'complete') Object.assign(o, { status: 'completed', completion: { id: 'cx', performers: ['m1'], recordedBy: 'm1', onBehalf: false, at: '2026-12-22T11:00:00Z', stars: o.stars ?? 0, starsState: 'paid' } });
    if (x[2] === 'undo') { o.status = 'open'; delete o.completion; }
    if (x[2] === 'claim') o.assignee = 'm1';
    if (x[2] === 'approve') { o.completion.starsState = 'paid'; pending = []; }
    return json(o);
  }
  x = rest.match(/^trades\/(\w+)\/(accept)$/);
  if (x) { trades[0].status = 'effective'; return json(trades[0]); }
  return route.abort();
});
await page.goto(base + '#/tasks');
await page.getByRole('tab', { name: 'Chores' }).click();
await page.waitForSelector('.chores .card >> text=Take out the bins');
const chores = page.locator('section[aria-label=Chores]');

check((await chores.innerText()).includes('Nobody yet. Claim it'), 'an open chore did not say it can be claimed');
await chores.getByRole('button', { name: 'Claim' }).click();
await page.waitForFunction(() => document.querySelector('.chores')?.innerText.includes('You'));
check(calls.includes('POST occurrences/1/claim'), 'claim did not reach the server');
check(await chores.getByRole('button', { name: 'Give up' }).count() === 1, 'the claimant could not give it up');

await chores.getByRole('button', { name: 'Done: Do the dishes' }).click();
await page.waitForFunction(() => !document.querySelector('.chores')?.innerText.includes('Do the dishes'));
await chores.getByRole('button', { name: 'Done', exact: true }).click();
await page.waitForSelector('button[aria-label="Undo: Do the dishes"]');
await page.click('button[aria-label="Undo: Do the dishes"]');
await page.waitForFunction(() => !document.querySelector('.chores')?.innerText.includes('Do the dishes'));
check(db[1].status === 'open', 'undo did not reopen the chore');
await chores.getByRole('button', { name: 'To do', exact: true }).click();
await page.waitForSelector('text=Do the dishes');

check((await chores.innerText()).includes('Waiting for a grown-up'), 'the approval queue was not shown to an adult');
await chores.getByRole('button', { name: 'Approve' }).first().click();
await page.waitForFunction(() => !document.querySelector('.chores')?.innerText.includes('Waiting for a grown-up'));
check(calls.includes('POST occurrences/3/approve'), 'approve did not reach the server');

check((await chores.innerText()).includes('Casey offers Sweep the porch for 1 star to you'), 'the trade offer was not worded for the recipient');
await chores.getByRole('button', { name: 'Accept' }).click();
await page.waitForFunction(() => !document.querySelector('.chores')?.innerText.includes('Sweep the porch'));
check(calls.includes('POST trades/t1/accept'), 'accept did not reach the server');

await chores.getByRole('button', { name: 'Stars', exact: true }).click();
await page.waitForSelector('.stars .balance');
check((await page.locator('.balance').innerText()).includes('6'), 'the balance was not shown');
const ask = page.locator('.stars li', { hasText: 'Movie night pick' }).filter({ hasText: 'Ask for it' });
check(await ask.getByRole('button', { name: 'Ask for it' }).isEnabled(), 'an affordable reward could not be asked for');
check(await page.locator('.stars li', { hasText: 'Extra screen time' }).getByRole('button', { name: 'Get it' }).isDisabled(), 'an unaffordable reward could be taken');
check((await page.locator('.stars').innerText()).includes('6 stars to go'), 'the missing stars were not said');
await page.locator('.stars li', { hasText: 'Movie night pick' }).filter({ hasText: 'Casey' }).getByRole('button', { name: 'Approve' }).click();
await page.waitForFunction(() => document.querySelector('.stars')?.innerText.includes('Approved'));
check(calls.includes('POST rewards/requests/q1/approve'), 'approving a request did not reach the server');
await page.getByRole('button', { name: 'Add a reward' }).click();
check(await page.locator('dialog[open] button:has-text("Add")').first().isDisabled(), 'a nameless reward could be added');
await page.fill('dialog[open] input[maxlength="100"]', 'Pick the dinner');
await page.locator('dialog[open] button:has-text("Add")').first().click();
await page.waitForSelector('text=Pick the dinner');

await page.locator('.stars li', { hasText: 'Toys left out' }).getByRole('button', { name: 'Record' }).click();
check(await page.locator('dialog[open] button:has-text("Record")').isDisabled(), 'a deduction could be recorded with no reason');
await page.fill('dialog[open] input[maxlength="300"]', 'on the stairs');
await page.locator('dialog[open] button:has-text("Record")').click();
await page.waitForFunction(() => !document.querySelector('dialog[open]'));
check(calls.some((c) => c.startsWith('POST habit h2') && c.includes('on the stairs')), 'the deduction did not reach the server with its reason');
await chores.getByRole('button', { name: 'Fairness', exact: true }).click();
await page.waitForSelector('.fair .card');
const fair = await page.locator('.fair').innerText();
check(fair.includes('3 of 3 done, 2 days away') && fair.includes('4 of 5 done, 1 missed'), 'fairness lines were not shown');
await chores.getByRole('button', { name: 'To do', exact: true }).click();
await page.waitForSelector('.chores .card');
await chores.getByRole('button', { name: 'New chore' }).click();
check(await page.locator('dialog[open] button:has-text("Save chore")').isDisabled(), 'a nameless chore could be saved');
await page.fill('dialog[open] input[maxlength="200"]', 'Water the plants');
check(await page.locator('dialog[open] button:has-text("Save chore")').isEnabled(), 'a named chore could not be saved');

await ctx.close();
await browser.close();
server.close();
if (failures.length) {
  console.error('Chores checks failed:\n' + failures.join('\n'));
  process.exit(1);
}
console.log('Chores checks passed: claim, give up, done and undo, approval queue, trade accept, New chore, stars view, request approval, add a reward, habit deduction, fairness');

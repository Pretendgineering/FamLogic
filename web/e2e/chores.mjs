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
await page.waitForSelector('.card');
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
console.log('Chores checks passed: claim, give up, done and undo, approval queue, trade accept, New chore');

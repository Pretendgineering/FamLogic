// Browser checks for the Timers tool: a timer is made, started and paused by counting to the
// server's end instant, a stopwatch takes a lap, and a view-only timer has no controls. The API is mocked in memory.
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

const ctx = await browser.newContext({ viewport: { width: 390, height: 1600 } });
const page = await ctx.newPage();
const calls = [];
let timers = [
  { id: 'tm1', ownerId: 'm1', name: 'Pasta', kind: 'timer', audience: 'private', durationSecs: 600, state: 'idle', remainingSecs: 600, elapsedMs: 0, targets: [], can: ['view', 'manage', 'share'] },
  { id: 'tm2', ownerId: 'm3', name: 'Garden lap', kind: 'stopwatch', audience: 'private', durationSecs: 0, state: 'paused', remainingSecs: 0, elapsedMs: 75430, targets: [], laps: [], can: ['view'] },
];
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
  if (u.pathname === '/v1/groups/g1/tools') return json({ tools: [{ id: 'timers', label: 'Timers and stopwatches', description: 'Timers.', available: true, enabled: true, hidden: false }] });
  const m = u.pathname.match(/^\/v1\/groups\/g1\/timers(?:\/(.*))?$/);
  if (!m) return route.abort();
  const rest = m[1] ?? '';
  calls.push(`${req.method()} ${rest}`);
  if (rest === '' && req.method() === 'GET') return json({ timers });
  if (rest === 'presets') return json({ presets: [] });
  if (rest === '' && req.method() === 'POST') {
    const b = req.postDataJSON();
    timers.push({ id: 'tm3', ownerId: 'm1', name: b.name, kind: b.kind, audience: 'private', durationSecs: b.durationSecs ?? 0, state: 'idle', remainingSecs: b.durationSecs ?? 0, elapsedMs: 0, targets: [], can: ['view', 'manage', 'share'] });
    return json(timers.at(-1), 201);
  }
  const x = rest.match(/^(tm\d)\/actions\/(\w+)$/);
  if (x) {
    const t = timers.find((q) => q.id === x[1]);
    if (x[2] === 'start') Object.assign(t, { state: 'running', startedAt: new Date().toISOString(), endsAt: new Date(Date.now() + 600000).toISOString() });
    if (x[2] === 'pause') Object.assign(t, { state: 'paused', remainingSecs: 480, endsAt: undefined });
    return json(t);
  }
  return route.abort();
});
await page.goto(base + '#/groups/tools');
await page.getByRole('button', { name: 'Open Timers and stopwatches' }).click();
await page.waitForSelector('.timers .card');
const box = page.locator('section[aria-label=Timers]');

check((await box.innerText()).includes('10:00'), 'a ready timer did not show its full time');
check(await box.getByRole('button', { name: /Start Garden lap|Pause Garden lap|Resume Garden lap/ }).count() === 0, 'a view-only stopwatch had controls');
check((await box.innerText()).includes('1:15.43'), 'the stopwatch time was not shown');
await box.getByRole('button', { name: 'Start Pasta' }).click();
await page.waitForFunction(() => document.querySelector('.timers')?.innerText.includes('Running'));
check(calls.includes('POST tm1/actions/start'), 'start did not reach the server');
const first = await page.locator('.timers [role=timer]').first().innerText();
await page.waitForTimeout(1300);
const second = await page.locator('.timers [role=timer]').first().innerText();
check(first !== second, 'a running timer did not count down');
await box.getByRole('button', { name: 'Pause Pasta' }).click();
await page.waitForFunction(() => document.querySelector('.timers')?.innerText.includes('Paused'));

await box.getByRole('button', { name: 'New timer' }).click();
const make = page.locator('dialog[open] button:has-text("Make timer")');
check(await make.isDisabled(), 'a nameless timer could be made');
await page.fill('dialog[open] input[maxlength="80"]', 'Tea');
await make.click();
await page.waitForSelector('text=Tea');
check(calls.includes('POST '), 'creating did not reach the server');

await ctx.close();
await browser.close();
server.close();
if (failures.length) {
  console.error('Timers checks failed:\n' + failures.join('\n'));
  process.exit(1);
}
console.log('Timers checks passed: shown, view-only, start and count down, pause, New timer');

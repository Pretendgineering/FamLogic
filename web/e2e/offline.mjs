// Browser checks for changes made without a connection: a task ticked offline
// stays on screen marked "Waiting to send", is sent once when the connection
// returns, and a change the server refuses is listed with the reason until the
// person dismisses it. The API is mocked in memory.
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
await new Promise((r) => server.listen(0, 'localhost', r));
const base = `http://localhost:${server.address().port}/`;
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

const mk = (id, title) => ({ id, kind: 'single', revision: 1, title, notes: '', priority: 'normal', status: 'open', start: '', due: '', assignees: [], items: [], prerequisites: [], owner: 'm1', private: true,
  audience: { kind: 'private' }, completedAt: '', completedBy: '', history: [], waiting: { blocked: false, blockers: [], hidden: 0 } });
const db = [mk('t1', 'Buy paint'), mk('t2', 'Sweep the porch')];
const calls = [];
const ctx = await browser.newContext({ viewport: { width: 390, height: 1400 } });
const page = await ctx.newPage();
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
  if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }] });
  const m = u.pathname.match(/^\/v1\/groups\/g1\/tasks(?:\/([^/]+))?(?:\/([^/]+))?$/);
  if (!m) return route.abort();
  const [, id, sub] = m;
  if (!id) return json({ tasks: u.searchParams.get('tab') === 'tasks' ? db : [] });
  const t = db.find((x) => x.id === id);
  calls.push(`${req.method()} ${id}/${sub}`);
  if (sub === 'complete' && id === 't2') return json({ error: 'someone changed this since your version, so your change was not made: status' }, 409);
  if (sub === 'complete') { t.status = 'done'; t.revision++; return json(t); }
  return route.abort();
});

await page.goto(base + '#/tasks');
await page.waitForSelector('section[aria-label=Tasks]');
await page.getByRole('button', { name: 'Complete Buy paint' }).waitFor();

await ctx.setOffline(true);
await page.getByRole('button', { name: 'Complete Buy paint' }).click();
await page.getByText('Waiting to send').first().waitFor();
check(await page.getByRole('button', { name: 'Reopen Buy paint' }).count() === 1, 'the ticked task should show as done while it waits');
check(calls.length === 0, 'nothing should reach the server while offline');
check(await page.getByText('1 waiting to send').count() === 1, 'the offline banner should count the waiting change');

await ctx.setOffline(false);
await page.waitForFunction(() => !document.body.innerText.includes('Waiting to send'));
check(calls.filter((c) => c === 'POST t1/complete').length === 1, `the change should be sent once, calls: ${calls}`);

await ctx.setOffline(true);
await page.getByRole('button', { name: 'Complete Sweep the porch' }).click();
await page.getByText('Waiting to send').first().waitFor();
await ctx.setOffline(false);
await page.getByText('Ticking a task was not accepted.').waitFor();
const text = await page.locator('section[aria-label=Tasks]').innerText();
check(text.includes('Someone changed this first. Open it and make the change again.'), 'the refusal should carry the reason');
check(await page.getByRole('button', { name: 'Complete Sweep the porch' }).count() === 1, 'the refused task should be back to open');
await page.getByRole('button', { name: 'Dismiss' }).click();
await page.getByText('was not accepted').waitFor({ state: 'detached', timeout: 3000 }).catch(() => failures.push('dismissing should remove the refusal'));

await browser.close();
server.close();
if (failures.length) {
  console.error(failures.join('\n'));
  process.exit(1);
}
console.log('offline e2e ok');

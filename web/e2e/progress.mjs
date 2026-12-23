// Browser checks for the Progress Tracker: a tracker is made, a value is added and the bar and
// the run move, and a streak is never shown as lost. The API is mocked in memory.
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
const page = await (await browser.newContext({ viewport: { width: 390, height: 2400 } })).newPage();
const calls = [];
const lines = [];
page.on('console', (m) => lines.push(m.text()));
const monday = (() => { const d = new Date(); d.setDate(d.getDate() - ((d.getDay() + 6) % 7)); return d; })();
const dayOf = (n) => { const d = new Date(monday); d.setDate(d.getDate() + n); return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`; };
let trackers = [];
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
  if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
  if (u.pathname === '/v1/groups/g1/tools') return json({ tools: [{ id: 'progress', label: 'Progress tracker', description: 'Gentle goals.', available: true, enabled: true, hidden: false }] });
  if (u.pathname === '/v1/groups/g1/progress' && req.method() === 'GET') return json({ trackers });
  if (u.pathname === '/v1/groups/g1/progress' && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`NEW ${b.name} ${b.kind} ${b.target}`);
    if (b.sharedWith || b.milestones?.length) calls.push(`SHARED ${JSON.stringify(b.sharedWith)} ${JSON.stringify(b.milestones)} ${b.breakdown}`);
    trackers.push({ id: 'pt' + (trackers.length + 1), ownerId: 'm1', name: b.name, unit: b.unit ?? '', kind: b.kind, target: b.target, direction: 'up', audience: 'private', canAdd: true, canEdit: true, current: 0, fraction: 0, reached: false, streak: 0, entries: [],
      sharedWith: b.sharedWith?.length ? b.sharedWith : undefined, milestones: b.milestones?.map((m) => ({ ...m, reached: false })), breakdown: !!b.breakdown });
    return json(trackers.at(-1), 201);
  }
  if (u.pathname === '/v1/groups/g1/progress/pt1/entries') {
    const b = req.postDataJSON();
    calls.push(`ADD ${b.value}`);
    const t = trackers[0];
    t.entries.push({ id: 'e' + t.entries.length, day: '2026-12-22', value: b.value, by: 'm1' });
    t.current = t.entries.reduce((a, e) => a + e.value, 0);
    t.fraction = Math.min(1, t.current / t.target);
    t.streak = t.entries.length > 1 ? 3 : 1;
    return json(t);
  }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"no"}' });
});
await page.goto(base + '#/groups/tools');
await page.click('button:has-text("Open Progress tracker")');
await page.waitForSelector('.progress >> text=trackers yet');
await page.click('.progress button:has-text("New tracker")');
await page.fill('dialog[open] label:has-text("Name") input', 'Reading');
await page.fill('dialog[open] label:has-text("Unit") input', 'min');
await page.fill('dialog[open] label:has-text("Target") input', '100');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.progress .card >> text=Reading');
check(calls.includes('NEW Reading count 100'), 'the tracker was sent: ' + calls.join(','));
await page.click('.progress button:has-text("Add to Reading")');
await page.fill('dialog[open] label:has-text("How much") input', '40');
await page.click('dialog[open] button:has-text("Add")');
await page.waitForSelector('.progress .card >> text=40 of 100 min');
check((await page.locator('.progress [role=progressbar]').getAttribute('aria-valuenow')) === '40', 'the bar shows 40 percent');
await page.click('.progress button:has-text("Add to Reading")');
await page.fill('dialog[open] label:has-text("How much") input', '35');
await page.click('dialog[open] button:has-text("Add")');
await page.waitForSelector('.progress .card >> text=3 days in a row');
check(!(await page.locator('.progress').textContent()).match(/lost|broke|missed/i), 'no penalty words are shown');
check(lines.every((l) => !/error/i.test(l)), 'no console errors: ' + lines.join('|'));
// a goal shared with a chosen person, with a milestone
await page.click('.progress button:has-text("New tracker")');
await page.fill('dialog[open] label:has-text("Name") input', 'Camp savings');
await page.fill('dialog[open] label:has-text("Target") input', '200');
await page.selectOption('dialog[open] label:has-text("Who can see it") select', 'chosen');
await page.selectOption('dialog[open] label:has-text("Casey") select', 'add');
await page.click('dialog[open] button:has-text("Add a milestone")');
await page.fill('dialog[open] .mark label:has-text("Name") input', 'Halfway');
await page.fill('dialog[open] .mark label:has-text("At") input', '100');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.progress .card >> text=Camp savings');
check(calls.some((c) => c.startsWith('SHARED [{"member":"m2","canAdd":true}] [{"label":"Halfway","at":100}]')), 'the share and milestone were sent: ' + calls.join(' | '));
check((await page.locator('.progress').textContent()).includes('Only you and Casey'), 'the card says who it is shared with');
check((await page.locator('.progress').textContent()).includes('Halfway at 100'), 'the milestone shows');
await browser.close();
server.close();
if (failures.length) { console.error('FAIL:\n' + failures.join('\n')); process.exit(1); }
console.log('progress e2e ok');

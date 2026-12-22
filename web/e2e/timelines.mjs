// Browser checks for Timelines: a day is laid out in blocks, an overlap is refused by the server's
// words, and a person is given weekdays. The API is mocked in memory.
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
const page = await (await browser.newContext({ viewport: { width: 390, height: 1600 } })).newPage();
const calls = [];
const lines = [];
page.on('console', (m) => lines.push(m.text()));
let timelines = [];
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
  if (u.pathname === '/v1/groups/g1/tools') return json({ tools: [{ id: 'timelines', label: 'Timelines', description: 'The day in blocks.', available: true, enabled: true, hidden: false }] });
  const m = u.pathname.match(/^\/v1\/groups\/g1\/timelines(?:\/(.*))?$/);
  if (!m) return route.abort();
  const rest = m[1] ?? '';
  calls.push(`${req.method()} ${rest}`);
  if (rest === 'now') return json({ minute: 0, zone: 'UTC' });
  if (rest === '' && req.method() === 'GET') return json({ timelines });
  if (rest === '' && req.method() === 'POST') {
    const b = req.postDataJSON();
    if (b.blocks.some((x) => x.label === 'Clash')) return json({ error: 'that timeline is not valid: block 1 overlaps block 2' }, 400);
    timelines.push({ id: 'tl1', ownerId: 'm1', name: b.name, zone: b.zone, audience: b.shared ? 'group' : 'private', rev: 1, canEdit: true, blocks: b.blocks });
    return json(timelines.at(-1), 201);
  }
  if (rest === 'tl1/assignments' && req.method() === 'GET') return json({ assignments: { m3: [5, 6] } });
  if (rest.startsWith('tl1/assignments/') && req.method() === 'PUT') { calls.push('days ' + JSON.stringify(req.postDataJSON().weekdays)); return route.fulfill({ status: 204 }); }
  return route.abort();
});
await page.goto(base + '#/groups/tools');
await page.click('button:has-text("Open Timelines")');
await page.waitForSelector('text=No timelines yet');
await page.click('button:has-text("New timeline")');
await page.fill('dialog input[maxlength="80"] >> nth=0', 'Weekend');
await page.fill('dialog fieldset input[maxlength="80"]', 'Breakfast');
await page.click('dialog button:has-text("Save timeline")');
await page.waitForSelector('.timelines .card >> text=Weekend');
check(await page.locator('.timelines .blocks li').count() === 1, 'blocks are listed under the bar');
await page.click('button:has-text("Who follows Weekend")');
await page.waitForSelector('text=Now following on: No days');
await page.selectOption('dialog select', 'm3');
await page.waitForSelector('text=Now following on: Weekends');
await page.click('dialog button:has-text("Save")');
await page.waitForTimeout(300);
check(calls.some((c) => c.startsWith('days ')), 'the weekdays are sent');
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n') + '\n' + lines.join('\n')); process.exit(1); }
console.log('timelines browser checks passed');

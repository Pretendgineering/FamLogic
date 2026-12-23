// Browser checks for thank-yous in the Family Feed: give one, see a child's stars wait for an adult,
// approve them, and correct credited stars. The API is mocked in memory. Set SHOTS to save pictures.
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
const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const shots = process.env.SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
const ctx = await browser.newContext({ viewport: { width: 390, height: 1300 }, deviceScaleFactor: 2 });
const page = await ctx.newPage();

const at = '2026-12-23T10:00:00Z';
let list = [
  { id: 'k0', fromMemberId: 'm2', toMemberId: 'm1', note: 'Helped carry the shopping', private: false, stars: 2, status: 'proposed', createdAt: at, canDecide: true },
];
const calls = [];
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const p = new URL(req.url()).pathname;
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  const body = req.method() === 'GET' ? {} : req.postDataJSON?.() ?? {};
  if (p === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (p === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
  if (p === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: ['feed', 'rewards'].map((area) => ({ area, action: 'view', allowed: true, source: 'preset' })) });
  if (p === '/v1/unread') return json({ counts: {} });
  if (p.endsWith('/open')) return route.fulfill({ status: 204 });
  if (p.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (p === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, suspended: false }, { membershipId: 'm2', displayName: 'Mo', isGroupAdmin: false, suspended: false }] });
  if (p === '/v1/groups/g1/feed/posts') return json({ posts: [], canPost: true, canInteract: true });
  if (p === '/v1/groups/g1/feed/activity') return json({ items: [] });
  if (p === '/v1/groups/g1/feed/settings') return json({ activityDays: 30, options: [7, 30, 90], canChange: false });
  if (p === '/v1/groups/g1/kudos' && req.method() === 'GET') return json({ kudos: list });
  if (p === '/v1/groups/g1/kudos/waiting') return json({ kudos: list.filter((k) => k.status === 'proposed') });
  if (p === '/v1/groups/g1/kudos' && req.method() === 'POST') {
    calls.push(`give ${body.toMemberId} ${body.stars} ${body.private} ${body.note}`);
    const k = { id: 'k' + (list.length + 1), fromMemberId: 'm1', toMemberId: body.toMemberId, note: body.note, private: body.private, stars: body.stars, status: body.stars ? 'credited' : 'none', createdAt: at, canDecide: true };
    list = [k, ...list];
    return json(k, 201);
  }
  const m = p.match(/^\/v1\/groups\/g1\/kudos\/([^/]+)\/(approve|decline|reverse)$/);
  if (m) {
    calls.push(`${m[2]} ${m[1]} ${body.reason ?? ''}`);
    list = list.map((k) => (k.id === m[1] ? { ...k, status: { approve: 'credited', decline: 'declined', reverse: 'reversed' }[m[2]] } : k));
    return json(list.find((k) => k.id === m[1]));
  }
  return json({});
});

await page.goto(base + '#/feed');
await page.locator('button:has-text("Thank someone")').click();
const box = page.locator('section[aria-label="Kudos"]');
await box.locator('h4:text("Stars waiting for approval")').waitFor();
await box.locator('li:has-text("Mo to Robin: 2 stars")').waitFor();
check((await box.locator('text=This will appear in the Family Feed').count()) === 1, 'the form says a public thank-you reaches the Feed');
await box.getByLabel('To').selectOption('m2');
await box.getByLabel('What for').fill('Set the table');
await box.getByLabel('Stars').selectOption('3');
await box.getByLabel(/can see this/).check();
check((await box.locator('text=will not appear in the Family Feed').count()) === 1, 'a private one says it stays out of the Feed');
if (shots) await page.screenshot({ path: path.join(shots, 'kudos-give-phone.png'), fullPage: true });
await box.locator('button:has-text("Send thank-you")').click();
await box.locator('li:has-text("Robin to Mo: Set the table")').waitFor();
await box.locator('li:has-text("Robin to Mo: Set the table"):has-text("Private. 3 stars given")').waitFor();
check(calls.includes('give m2 3 true Set the table'), `calls: ${calls}`);
await box.locator('li:has-text("Mo to Robin: 2 stars") button:has-text("Give the stars")').click();
await box.locator('li:has-text("Helped carry the shopping"):has-text("2 stars given")').waitFor();
check(calls.includes('approve k0 '), `approve: ${calls}`);
check((await box.locator('h4:text("Stars waiting for approval")').count()) === 0, 'the waiting list empties');
await box.locator('li:has-text("Set the table") button:has-text("Correct the stars")').click();
await box.locator('button:has-text("Take the stars back")').isDisabled().then((d) => check(d, 'a correction needs a reason'));
await box.getByLabel('Why correct these stars').fill('Wrong child');
await box.locator('button:has-text("Take the stars back")').click();
await box.locator('li:has-text("Set the table"):has-text("3 stars given, then corrected")').waitFor();
check(calls.some((c) => c.startsWith('reverse k') && c.endsWith('Wrong child')), `reverse: ${calls}`);
if (shots) await page.screenshot({ path: path.join(shots, 'kudos-list-phone.png'), fullPage: true });

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} Kudos problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('Kudos browser checks passed');

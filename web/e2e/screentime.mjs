// Browser checks for Screen time: a guardian adds a child's device, answers a request, sets rules with a condition,
// and gives extra access. The API is mocked in memory.
import { createServer } from 'node:http';
import { readFileSync, existsSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const here = path.dirname(fileURLToPath(import.meta.url));
const dist = path.join(here, '..', 'dist');
const shots = process.env.SHOTS_DIR;
if (shots) mkdirSync(shots, { recursive: true });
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
const page = await (await browser.newContext({ viewport: { width: 390, height: 1400 }, deviceScaleFactor: 1 })).newPage();
const lines = [];
page.on('console', (m) => lines.push(m.text()));
let devices = [];
let requests = [{ id: 'rq1', deviceId: 'dv1', subjectId: 'm2', kind: 'time', minutes: 15, note: 'Homework is done', createdAt: '2026-12-22T10:00:00Z', decided: '' }];
let savedPolicy = null;
let answered = null;
let granted = null;
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Jules', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
  if (u.pathname === '/v1/unread') return json({ counts: {} });
  if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
  if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (u.pathname.includes('/permissions')) return json({ entries: ['view', 'create_shared'].map((action) => ({ area: 'launcher', action, allowed: true })) });
  if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Jules', isGroupAdmin: true, suspended: false }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
  const b = '/v1/groups/g1/launcher';
  if (u.pathname === b + '/devices' && req.method() === 'GET') return json({ devices });
  if (u.pathname === b + '/devices' && req.method() === 'POST') {
    const x = req.postDataJSON();
    devices.push({ id: 'dv1', canEdit: true, ...x });
    return json(devices.at(-1), 201);
  }
  if (u.pathname === b + '/requests') return json({ requests });
  if (u.pathname === b + '/requests/rq1/answer') { answered = req.postDataJSON(); requests = []; return route.fulfill({ status: 204 }); }
  if (u.pathname === b + '/devices/dv1/policy' && req.method() === 'GET') return json({ deviceId: 'dv1', version: 3, policy: { default: 'allowed', apps: [], bedtime: { enabled: false, start: 1260, end: 420, windDownMinutes: 30 }, school: { enabled: false, days: [0, 1, 2, 3, 4], start: 510, end: 900 } } });
  if (u.pathname === b + '/devices/dv1/policy' && req.method() === 'PUT') { savedPolicy = req.postDataJSON(); return json({ deviceId: 'dv1', version: 4, policy: savedPolicy.policy }); }
  if (u.pathname === b + '/devices/dv1/grants' && req.method() === 'POST') { granted = req.postDataJSON(); return json({ kind: granted.kind }, 201); }
  return route.abort();
});
await page.goto(base + '#/groups/screentime');
await page.waitForSelector('text=Casey asks more time: 15 minutes');
await page.waitForSelector('text=No devices yet');
if (shots) await page.screenshot({ path: path.join(shots, 'screentime-empty-phone.png') });
await page.click('button:has-text("Approve for Casey")');
await page.waitForSelector('text=Waiting for an answer', { state: 'detached' });
check(answered?.approve === true, 'the guardian approves the request');
await page.click('button:has-text("Add a device")');
await page.fill('dialog input[maxlength="60"]', "Casey's tablet");
await page.selectOption('dialog label:has-text("Whose device") select', 'm2');
await page.click('dialog button:has-text("Save device")');
await page.waitForSelector('.card >> text=Casey\'s tablet');
check((await page.locator('.card').first().textContent()).includes('Block launches through FamLogic'), 'the level is said plainly');
await page.click('button:has-text("Rules for Casey\'s tablet")');
await page.selectOption('dialog label:has-text("Apps with no rule") select', 'blocked');
await page.locator('dialog fieldset:has-text("Bedtime") input[type=checkbox]').check();
await page.click('dialog button:has-text("Add an app")');
await page.fill('dialog fieldset:has-text("New app") label:has-text("App name or ID") input', 'games');
await page.selectOption('dialog fieldset >> nth=2 >> label:has-text("Access") select', 'allowed');
await page.selectOption('dialog fieldset >> nth=2 >> label:has-text("Where it sits") select', 'hidden');
await page.click('dialog button:has-text("Add a condition to games")');
check(await page.locator('dialog >> text=Opens when every routine due today is done').count() === 1, 'the condition is said in words');
if (shots) await page.screenshot({ path: path.join(shots, 'screentime-rules-phone.png'), fullPage: false });
await page.click('dialog button:has-text("Save rules")');
await page.waitForSelector('dialog', { state: 'detached' });
check(savedPolicy?.version === 3, 'the version read is sent back');
check(savedPolicy?.policy.default === 'blocked' && savedPolicy.policy.bedtime.enabled === true, 'default and bedtime are saved');
const g = savedPolicy?.policy.apps?.[0];
check(g?.app === 'games' && g.conditions?.items[0].respKind === 'routine', 'the app rule and its condition are saved: ' + JSON.stringify(g));
check(g?.place === 'hidden', 'where an app sits is saved: ' + JSON.stringify(g));
await page.click('button:has-text("Give Casey\'s tablet extra access")');
await page.fill('dialog label:has-text("App name or ID") input', 'drawing');
await page.click('dialog button:has-text("Give access")');
await page.waitForSelector('dialog', { state: 'detached' });
check(granted?.kind === 'temporary' && granted.app === 'drawing' && granted.forMinutes === 60, 'extra access is sent: ' + JSON.stringify(granted));
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n') + '\n' + lines.join('\n')); process.exit(1); }
console.log('screentime browser checks passed');

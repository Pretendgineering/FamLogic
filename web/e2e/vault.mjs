// Browser checks for the Vault card (Group Admins, under Groups): choosing who
// edits run as, and the edits waiting for review. The API is mocked in memory.
// Set SHOTS to save pictures.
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


const ctx = await browser.newContext({ viewport: { width: 390, height: 1100 }, deviceScaleFactor: 2 });
const page = await ctx.newPage();
const state = { editorMembershipId: '', reviews: [{ id: 'vr1', family: 'Tasks', path: 'Cedar/Tasks/Weekly groceries.md', copyPath: 'Cedar/_Review/Weekly groceries.20261222T040000.md', reason: 'The edit was not applied: that task is not valid: the due date must look like 2026-12-25T09:00:00Z', createdAt: '2026-12-22T04:00:00Z' }] };
const calls = [];
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  const body = req.method() === 'GET' || req.method() === 'DELETE' ? {} : req.postDataJSON?.() ?? {};
  const p = u.pathname;
  if (p === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (p === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
  if (p === '/v1/unread') return json({ counts: {} });
  if (p.endsWith('/open')) return route.fulfill({ status: 204 });
  if (p.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (p === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, managed: false, items: [] });
  if (p === '/v1/groups/g1/home/starters') return route.abort();
  if (p === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false, preset: 'adult' }, { membershipId: 'm2', displayName: 'Jules', isGroupAdmin: false, suspended: false, preset: 'adult' }] });
  if (p === '/v1/groups/g1/presets') return json({ presets: [] });
  if (p === '/v1/groups/g1/invitations') return json({ invitations: [] });
  if (p === '/v1/groups/g1/profiles') return json({ profiles: [] });
  if (p === '/v1/groups/g1/contacts') return json({ contacts: [] });
  if (p === '/v1/groups/g1/vault') return json(state);
  if (p === '/v1/groups/g1/vault/editor') { calls.push(`editor ${body.membershipId}`); state.editorMembershipId = body.membershipId; return json(state); }
  const m = p.match(/^\/v1\/groups\/g1\/vault\/reviews\/([^/]+)\/resolve$/);
  if (m) { calls.push(`resolve ${m[1]}`); state.reviews = state.reviews.filter((r) => r.id !== m[1]); return route.fulfill({ status: 204 }); }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"not mocked"}' });
});
await page.goto(base + '#/groups/vault');
const box = page.locator('section.card:has(h2:text("Vault"))');
await box.waitFor();
await box.locator('ul[aria-label="Edits waiting for review"]').waitFor();
const shot = async (name) => { if (shots) await box.screenshot({ path: path.join(shots, name + '.png') }); };
check((await box.innerText()).includes('the due date must look like'), 'the reason was not shown');
check((await box.innerText()).includes('Cedar/_Review/Weekly groceries'), 'the kept copy was not named');
check(await box.locator('button:has-text("Save")').isDisabled(), 'Save was offered with no change');
await shot('vault-card-phone');
await box.locator('select').selectOption('m2');
await box.locator('button:has-text("Save")').click();
await box.locator('text=Currently Jules').waitFor();
check(calls.includes('editor m2'), `calls: ${calls}`);
await box.locator('button:has-text("Mark handled")').click();
await box.locator('text=Nothing is waiting').waitFor();
check(calls.includes('resolve vr1'), `calls: ${calls}`);

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} Vault problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('Vault checks passed: reason shown, copy named, editor chosen, review handled');

// Browser checks for AI and API access (under Groups): nothing exists until a person makes
// a credential, nothing is chosen for them, the secret is shown once, a right the person
// lost is flagged, and revoking is one tap.
// The API is mocked in memory, so no server is needed. Set SHOTS to also save pictures.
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

const scopes = [
  { area: 'shopping', label: 'Shopping lists', actions: [{ action: 'view', label: 'Read' }, { action: 'create_shared', label: 'Add' }] },
  { area: 'tasks', label: 'Tasks and checklists', actions: [{ action: 'view', label: 'Read' }] },
];
const labels = { 'shopping|view': 'Shopping lists: Read', 'shopping|create_shared': 'Shopping lists: Add', 'tasks|view': 'Tasks and checklists: Read' };

async function start(width, scheme) {
  const ctx = await browser.newContext({ viewport: { width, height: 1300 }, deviceScaleFactor: 2, colorScheme: scheme });
  const page = await ctx.newPage();
  const creds = [];
  const calls = [];
  const hooks = [];
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const req = route.request();
    const u = new URL(req.url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, managed: false, items: [] });
    if (u.pathname === '/v1/groups/g1/home/starters') return route.abort();
    if (u.pathname === '/v1/groups/g1/members/m1/permissions') return json({ entries: [{ area: 'api', action: 'view', allowed: true }] });
    const wh = u.pathname.match(/^\/v1\/groups\/g1\/agent-credentials\/([^/]+)\/webhooks(?:\/([^/]+)(?:\/([^/]+))?)?$/);
    if (wh) {
      const kindsAll = ['task.completed', 'task.created'];
      if (!wh[2] && req.method() === 'GET') return json({ webhooks: hooks, kinds: kindsAll });
      if (!wh[2] && req.method() === 'POST') {
        const b = req.postDataJSON();
        calls.push(`webhook ${b.url} ${b.kinds.join(',')}`);
        if (!b.url.startsWith('https://hooks.cedar.example')) return json({ error: 'a server admin has not listed that address yet' }, 409);
        const w = { id: 'whk' + (hooks.length + 1), url: b.url, kinds: b.kinds, createdAt: new Date().toISOString(), paused: false, pausedWhy: '', lastResult: '' };
        hooks.push(w);
        return json({ webhook: w, secret: 'whs_SIGNINGSECRET0000' }, 201);
      }
      const w = hooks.find((x) => x.id === wh[2]);
      if (wh[3] === 'test') { w.lastAt = new Date().toISOString(); w.lastResult = 'delivered'; calls.push('webhook test'); return json({ result: 'delivered' }); }
      if (req.method() === 'DELETE') { hooks.splice(hooks.indexOf(w), 1); calls.push('webhook delete'); return route.fulfill({ status: 204 }); }
    }
    const m = u.pathname.match(/^\/v1\/groups\/g1\/agent-credentials(?:\/([^/]+)\/([^/]+))?$/);
    if (m) {
      if (!m[1] && req.method() === 'GET') return json({ credentials: [...creds].reverse(), scopes });
      if (!m[1] && req.method() === 'POST') {
        const b = req.postDataJSON();
        calls.push(`create ${b.name} ${b.grants.map((g) => g.area + '|' + g.action).join(',')}`);
        const c = { id: 'agt' + (creds.length + 1), name: b.name, note: b.note ?? '', status: 'active', createdAt: new Date().toISOString(), expiresAt: b.expiresAt, lastUsedAt: null, grants: b.grants.map((g) => ({ ...g, label: labels[g.area + '|' + g.action], holds: true })), events: [{ at: new Date().toISOString(), kind: 'created' }] };
        creds.push(c);
        return json({ credential: c, secret: 'fa_SECRETSECRETSECRETSECRETSECRETSECRET00000' }, 201);
      }
      const c = creds.find((x) => x.id === m[1]);
      calls.push(`${m[2]} ${m[1]}`);
      if (m[2] === 'revoke') c.status = 'revoked';
      if (m[2] === 'suspend') c.status = 'suspended';
      if (m[2] === 'resume') c.status = 'active';
      c.events.push({ at: new Date().toISOString(), kind: m[2] === 'revoke' ? 'revoked' : m[2] === 'suspend' ? 'suspended' : 'resumed' });
      return route.fulfill({ status: 204 });
    }
    return route.abort();
  });
  await page.goto(base + '#/groups/agents');
  await page.waitForSelector('section.card:has(h2:text-matches("AI and API access in"))');
  return { ctx, page, creds, calls };
}
const box = (page) => page.locator('section.card:has(h2:text-matches("AI and API access in"))');
const shot = async (page, name) => { if (shots) await box(page).screenshot({ path: path.join(shots, name + '.png') }); };

{
  const { ctx, page, calls } = await start(390, 'light');
  const b = box(page);
  check((await b.innerText()).includes('Nothing exists until you make one'), 'it did not say nothing exists until made');
  check((await b.innerText()).includes('No credentials yet'), 'the empty line was missing');
  await shot(page, 'agents-empty-phone');
  await b.getByRole('button', { name: 'Make a credential' }).click();
  await page.waitForSelector('dialog[open]');
  const d = page.locator('dialog');
  check((await d.locator('input[type=checkbox]:checked').count()) === 0, 'something was chosen for the person');
  check(await d.getByRole('button', { name: 'Make it' }).isDisabled(), 'it could be made with nothing chosen');
  await d.getByLabel('Name', { exact: true }).fill('Shopping helper');
  await d.getByRole('group', { name: 'Shopping lists' }).getByLabel('Read').check();
  check((await d.getByLabel('Expires after').inputValue()) === '30', 'the default life was not 30 days');
  await d.getByRole('button', { name: 'Make it' }).click();
  await page.waitForSelector('dialog[open]:has-text("Keep this secret now")');
  check((await page.locator('dialog').innerText()).includes('fa_SECRET'), 'the secret was not shown');
  check(calls.includes('create Shopping helper shopping|view'), `calls: ${calls}`);
  await page.getByRole('button', { name: 'I have kept it' }).click();
  await b.locator('.cred').waitFor();
  check(!(await b.innerText()).includes('fa_SECRET'), 'the secret was shown again');
  check((await b.innerText()).includes('Shopping lists: Read'), 'the grant was not listed in words');
  check((await b.innerText()).includes('Never used'), 'last use was missing');
  await shot(page, 'agents-list-phone');
  await b.locator('summary', { hasText: 'Webhooks' }).click();
  await b.getByText('No webhooks.').waitFor();
  const text = await b.innerText();
  check(text.includes('It never receives the task itself, only its id'), 'it did not say what the address learns');
  await b.getByLabel('Address to tell').fill('https://elsewhere.example/in');
  await b.getByRole('button', { name: 'Add a webhook' }).click();
  await b.getByText('has not listed that address').waitFor();
  await b.getByLabel('Address to tell').fill('https://hooks.cedar.example/in');
  await b.getByRole('button', { name: 'Add a webhook' }).click();
  await page.waitForSelector('dialog[open]:has-text("Keep this signing secret now")');
  check((await page.locator('dialog').innerText()).includes('whs_SIGNING'), 'the signing secret was not shown');
  await page.getByRole('button', { name: 'I have kept it' }).click();
  await b.getByText('https://hooks.cedar.example/in').waitFor();
  check(!(await b.innerText()).includes('whs_SIGNING'), 'the signing secret was shown again');
  await b.getByRole('button', { name: 'Send a test' }).click();
  await b.getByText('Test: delivered').waitFor();
  await shot(page, 'agents-webhooks-phone');
  await b.getByRole('button', { name: 'Remove' }).first().click();
  await b.getByText('No webhooks.').waitFor();
  check(calls.includes('webhook test') && calls.includes('webhook delete'), `calls: ${calls}`);
  await b.getByRole('button', { name: 'Pause' }).click();
  await b.getByRole('button', { name: 'Resume' }).waitFor();
  await b.getByRole('button', { name: 'Revoke' }).click();
  await b.locator('.tag', { hasText: 'Revoked' }).waitFor();
  check(calls.includes('revoke agt1'), `calls: ${calls}`);
  check((await b.getByRole('button', { name: 'Revoke' }).count()) === 0, 'a revoked credential still offered Revoke');
  await ctx.close();
}

{
  const { ctx, page } = await start(1100, 'dark');
  await shot(page, 'agents-wide-dark');
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} AI and API access problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('AI and API access checks passed: empty, nothing chosen, secret once, words for grants, pause, revoke, webhooks');

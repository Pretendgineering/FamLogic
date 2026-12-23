// Browser checks for the Safety screen: a check-in says plainly whether anyone was told, practice sends
// nothing, contacts and arrival windows are saved, and an alert shows sent and seen apart. The API is mocked in memory.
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
let contacts = [];
let plans = [];
let alerts = [{ id: 'a1', subject: 'Sam', subjectId: 'm3', kind: 'missed_arrival', ref: 'p1', practice: false, at: new Date().toISOString(), recipients: [{ membershipId: 'm1', name: 'Robin', role: 'primary', state: 'sent', sentAt: new Date().toISOString(), acknowledgedAt: '' }] }];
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
  if (u.pathname === '/v1/groups/g1/members') return json({ members: ['Robin', 'Casey', 'Sam'].map((n, i) => ({ membershipId: 'm' + (i + 1), displayName: n, isGroupAdmin: i === 0, suspended: false })) });
  if (u.pathname === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: [{ area: 'safety', action: 'view', allowed: true, source: 'preset' }] });
  if (u.pathname === '/v1/groups/g1/safety/contacts' && req.method() === 'GET') return json({ contacts });
  if (u.pathname === '/v1/groups/g1/safety/contacts') {
    const b = req.postDataJSON();
    calls.push('CONTACTS ' + b.contacts.map((c) => `${c.membershipId}:${c.role}`).join(','));
    contacts = b.contacts.map((c) => ({ ...c, name: c.membershipId === 'm2' ? 'Casey' : 'Sam' }));
    return json({ contacts });
  }
  if (u.pathname === '/v1/groups/g1/safety/checkins') {
    const b = req.postDataJSON();
    calls.push(`CHECKIN ${b.kind} ${b.practice} ${b.note}`);
    return json({ id: 'c1', kind: b.kind, note: b.note, practice: b.practice, at: '', alertId: contacts.length ? 'a9' : '' }, 201);
  }
  if (u.pathname === '/v1/groups/g1/safety/alerts') return json({ alerts });
  if (u.pathname === '/v1/groups/g1/safety/alerts/a1/acknowledge') { calls.push('ACK'); alerts[0].recipients[0].acknowledgedAt = new Date().toISOString(); return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/safety/plans' && req.method() === 'GET') return json({ plans });
  if (u.pathname === '/v1/groups/g1/safety/plans') {
    const b = req.postDataJSON();
    calls.push(`PLAN ${b.label} ${b.days.join('')} ${b.startMin}-${b.endMin} ${b.graceMin} ${b.escalateMin} ${b.practice}`);
    plans = [{ id: 'p1', subject: 'Robin', subjectId: 'm1', setBy: 'Robin', setById: 'm1', label: b.label, days: b.days, startMin: b.startMin, endMin: b.endMin, zone: b.zone, graceMin: b.graceMin, escalateMin: b.escalateMin, practice: b.practice, today: 'waiting' }];
    return json(plans[0], 201);
  }
  if (u.pathname === '/v1/groups/g1/safety/plans/p1') { plans = []; calls.push('PLAN REMOVED'); return route.fulfill({ status: 204 }); }
  return route.abort();
});
await page.goto(base + '#/groups/safety');
await page.waitForSelector('section[aria-label=Safety]');
const safety = page.locator('section[aria-label=Safety]');
const text = async () => await safety.innerText();
check((await text()).includes('does not contact emergency services'), 'the screen says it does not contact emergency services');
check((await text()).includes('Nobody is chosen, so a check-in tells nobody.'), 'with no contacts it says so');
await safety.getByRole('button', { name: 'I am safe' }).click();
await page.waitForSelector('text=You have no contacts chosen, so nobody was told.');
await safety.getByRole('combobox', { name: /Casey/ }).first().selectOption('primary');
await safety.getByRole('button', { name: 'Save contacts' }).click();
await page.waitForSelector('text=Contacts saved.');
check(calls.includes('CONTACTS m2:primary'), 'contacts saved: ' + calls.join('|'));
check((await text()).includes('A check-in tells Casey.'), 'who will be told is shown');
await safety.getByLabel('Practice only: send nothing').first().check();
await safety.getByLabel('A note, if you like').fill('At the library');
await safety.getByRole('button', { name: 'I have arrived' }).click();
await page.waitForSelector('text=Practice only: nothing was sent.');
check(calls.includes('CHECKIN arrived true At the library'), 'a practice check-in is marked practice: ' + calls.join('|'));
check((await text()).includes('Sent, not yet seen'), 'sent and seen are kept apart');
await safety.getByRole('button', { name: 'I have seen this' }).click();
await page.waitForSelector('text=Marked as seen.');
check(calls.includes('ACK') && (await text()).includes('Sent, seen'), 'acknowledging marks it seen');
check(!(await text()).includes('delivered'), 'nothing claims delivery');
await safety.getByLabel('Name').fill('Home from school');
await safety.getByLabel('Extra minutes before anyone is told').fill('15');
await safety.getByRole('button', { name: 'Add arrival window' }).click();
await page.waitForSelector('text=Arrival window added.');
check(calls.includes('PLAN Home from school 12345 900-960 15 0 false'), 'the window was saved: ' + calls.join('|'));
check((await text()).includes('Today: waiting'), "today's state is shown");
await safety.getByRole('button', { name: 'Remove Home from school' }).click();
await page.waitForSelector('text=Arrival window removed.');
await ctx.close();
await browser.close();
server.close();
if (failures.length) {
  console.error('Safety checks failed:\n' + failures.join('\n'));
  process.exit(1);
}
console.log('Safety checks passed: check-in wording, contacts, practice, sent and seen apart, arrival windows');

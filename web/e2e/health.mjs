// Browser checks for Health: an entry is kept and shown exactly as typed, can be changed and deleted,
// and the screen says only its maker can see it. The API is mocked in memory.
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
const page = await (await browser.newContext({ viewport: { width: 390, height: 1800 } })).newPage();
const calls = [];
const lines = [];
page.on('pageerror', (e) => lines.push(e.message));
let entries = [];
let meds = [];
let doses = [];
let conds = [];
let visits = [];
let eps = [];
let care = [];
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
  if (u.pathname === '/v1/groups/g1/health/entries' && req.method() === 'GET') return json({ entries });
  if (u.pathname === '/v1/groups/g1/health/entries' && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`ADD ${b.kind} ${b.metric ?? ''} ${b.value ?? ''} ${b.unit ?? ''}`);
    entries.unshift({ id: 'h' + (entries.length + 1), revision: 1, kind: b.kind, metric: b.metric, value: b.value ?? '', unit: b.unit ?? '', at: b.at, startedAt: b.startedAt, quality: b.quality, nap: b.nap, source: b.source, note: b.note || undefined });
    return json(entries[0], 201);
  }
  const m = u.pathname.match(/^\/v1\/groups\/g1\/health\/entries\/(h\d+)$/);
  if (m && req.method() === 'PATCH') {
    const b = req.postDataJSON();
    calls.push(`EDIT ${m[1]} ${b.value}`);
    const e = entries.find((x) => x.id === m[1]);
    Object.assign(e, { value: b.value ?? e.value, unit: b.unit ?? e.unit, revision: e.revision + 1 });
    return json(e);
  }
  if (m && req.method() === 'DELETE') {
    calls.push(`DEL ${m[1]}`);
    entries = entries.filter((x) => x.id !== m[1]);
    return route.fulfill({ status: 204 });
  }
  if (u.pathname === '/v1/groups/g1/health/medicines' && req.method() === 'GET') return json({ medicines: meds });
  if (u.pathname === '/v1/groups/g1/health/medicines' && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`MED ${b.name} ${b.dose} ${b.minGapMinutes}`);
    meds.push({ id: 'md1', revision: 1, name: b.name, dose: b.dose ?? '', note: b.note ?? '', minGapMinutes: b.minGapMinutes ?? 0, refillOn: b.refillOn ?? '', stoppedOn: b.stoppedOn ?? '' });
    return json(meds[0], 201);
  }
  if (u.pathname === '/v1/groups/g1/health/medicines/md1/doses' && req.method() === 'GET') return json({ doses });
  if (u.pathname === '/v1/groups/g1/health/medicines/md1/doses' && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`DOSE ${b.outcome}`);
    doses.unshift({ id: 'ds' + (doses.length + 1), medicineId: 'md1', at: b.at, outcome: b.outcome });
    return json({ dose: doses[0] }, 201);
  }
  if (u.pathname.startsWith('/v1/groups/g1/health/doses/') && req.method() === 'DELETE') {
    calls.push('TAKEBACK');
    doses = doses.filter((d) => d.id !== u.pathname.split('/').pop());
    return route.fulfill({ status: 204 });
  }
  if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm2', displayName: 'Jules', isGroupAdmin: false, suspended: false }] });
  if (u.pathname === '/v1/groups/g1/health/care' && req.method() === 'GET') return json({ grants: care });
  if (u.pathname === '/v1/groups/g1/health/care' && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`CARE ${b.carer} ${(b.sections ?? []).join('+')}`);
    calls.push(`LOGDOSES ${b.logDoses === true}`);
    calls.push(`EPISODES ${b.readEpisodes === true} ${b.addEpisodes === true}`);
    care.push({ id: 'hc1', subject: 'm1', carer: b.carer, sections: b.sections, endsOn: b.endsOn, logDoses: b.logDoses, readEpisodes: b.readEpisodes, addEpisodes: b.addEpisodes, namedBy: 'm1', createdAt: '2026-12-24T00:00:00Z', mine: true, canEnd: true });
    return json(care[0], 201);
  }
  if (u.pathname === '/v1/groups/g1/health/care/hc1' && req.method() === 'DELETE') {
    calls.push('CAREEND');
    care = [];
    return route.fulfill({ status: 204 });
  }
  if (u.pathname === '/v1/groups/g1/health/conditions' && req.method() === 'GET') return json({ conditions: conds });
  if (u.pathname === '/v1/groups/g1/health/conditions' && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`COND ${b.kind} ${b.name}`);
    conds.push({ id: 'cd1', revision: 1, kind: b.kind, name: b.name, detail: b.detail ?? '', since: b.since ?? '', endedOn: b.endedOn ?? '' });
    return json(conds[0], 201);
  }
  if (u.pathname === '/v1/groups/g1/health/appointments' && req.method() === 'GET') return json({ appointments: visits });
  if (u.pathname === '/v1/groups/g1/health/appointments' && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`VISIT ${b.title} ${b.day} ${(b.questions ?? []).join('|')}`);
    visits.push({ id: 'ap1', revision: 1, title: b.title, day: b.day ?? '', questions: b.questions ?? [], notes: b.notes ?? '', done: false });
    return json(visits[0], 201);
  }
  if (u.pathname === '/v1/groups/g1/health/illnesses' && req.method() === 'GET') return json({ illnesses: eps });
  if (u.pathname === '/v1/groups/g1/health/illnesses' && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`EPISODE ${b.title} ${b.started} ${(b.log ?? []).map((l) => l.text).join('|')}`);
    eps.push({ id: 'il1', revision: 1, title: b.title, started: b.started, ended: b.ended ?? '', log: b.log ?? [] });
    return json(eps[0], 201);
  }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"no"}' });
});
await page.goto(base + '#/groups/health');
await page.waitForSelector('.health >> text=entries yet');
check((await page.locator('.health').textContent()).includes('Only you can see these entries'), 'the screen says only the maker sees them');
await page.click('.health button:has-text("Add an entry")');
await page.fill('dialog[open] label:has-text("Reading") input', '72.50');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.health .card >> text=Weight: 72.50 kg');
check(calls.includes('ADD measure weight 72.50 kg'), 'the figure is sent as typed: ' + calls.join(' | '));
await page.click('.health button:has-text("Add an entry")');
await page.selectOption('dialog[open] label:has-text("What it is") select', 'water');
await page.fill('dialog[open] label:has-text("How much") input', '8');
await page.fill('dialog[open] label:has-text("Unit") input', 'oz');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.health .card >> text=Water: 8 oz');
await page.click('.health button:has-text("Add an entry")');
await page.selectOption('dialog[open] label:has-text("What it is") select', 'sleep');
const pad = (n) => String(n).padStart(2, '0');
const now = new Date();
const end = new Date(now.getTime() - 3600_000);
const begin = new Date(end.getTime() - 8 * 3600_000);
const local = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
await page.fill('dialog[open] label:has-text("Began") input', local(begin));
await page.fill('dialog[open] label:has-text("Ended") input', local(end));
await page.selectOption('dialog[open] label:has-text("Quality") select', '4');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.health .card >> text=Sleep, 8 hours, quality 4 of 5');
await page.click('.health button:has-text("Change Weight")');
await page.fill('dialog[open] label:has-text("Reading") input', '73,0');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.health .card >> text=Weight: 73,0 kg');
check(calls.some((c) => c === 'EDIT h1 73,0'), 'an edit keeps what was typed: ' + calls.join(' | '));
await page.selectOption('.health label:has-text("Show") select', 'water');
check((await page.locator('.health .card').count()) === 1, 'the filter shows only water');
await page.selectOption('.health label:has-text("Show") select', 'all');
await page.click('.health button:has-text("Delete Weight")');
await page.waitForFunction(() => !document.body.textContent.includes('Weight: 73,0'));
check(calls.includes('DEL h1'), 'delete was sent');
// Medicines: the gap is only what was typed; a close repeat warns and can still be logged.
await page.click('[role=tab]:has-text("Medicines")');
await page.waitForSelector('.meds >> text=medicines yet');
await page.click('.meds button:has-text("Add a medicine")');
await page.fill('dialog[open] label:has-text("Name") input', 'Ibuprofen');
await page.fill('dialog[open] label:has-text("Dose") input', '5 ml');
await page.fill('dialog[open] label:has-text("How long") input', '4');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.meds .card >> text=At least 4 hours between doses');
check(calls.includes('MED Ibuprofen 5 ml 240'), 'the gap is sent in minutes as typed: ' + calls.join(' | '));
await page.click('.meds button:has-text("Log a dose of Ibuprofen")');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForFunction(() => !document.querySelector('dialog[open]'));
check(calls.includes('DOSE taken'), 'the first dose is logged');
await page.click('.meds button:has-text("Log a dose of Ibuprofen")');
await page.waitForSelector('dialog[open] >> text=closer than the 4 hours you set');
check((await page.locator('dialog[open]').textContent()).includes('Log it'), 'a repeat dose offers to log it anyway');
const before = calls.filter((c) => c === 'DOSE taken').length;
await page.click('dialog[open] button:has-text("Log it")');
check(calls.filter((c) => c === 'DOSE taken').length === before, 'the first press only asks');
await page.click('dialog[open] button:has-text("Log it anyway")');
await page.waitForFunction(() => !document.querySelector('dialog[open]'));
check(calls.filter((c) => c === 'DOSE taken').length === before + 1, 'the repeat dose is kept once confirmed');
await page.click('.meds button:has-text("History of Ibuprofen")');
await page.waitForSelector('dialog[open] >> text=Taken');
await page.click('dialog[open] button:has-text("Take back this dose") >> nth=0');
await page.waitForFunction(() => document.querySelectorAll('dialog[open] .card').length === 1);
check(calls.includes('TAKEBACK'), 'a dose can be taken back');
// Allergies and conditions: private, and the screen says where they are not shown.
await page.click('dialog[open] button:has-text("Close")');
await page.waitForFunction(() => !document.querySelector('dialog[open]'));
await page.click('[role=tab]:has-text("Allergies and conditions")');
await page.waitForSelector('.conds >> text=allergies or conditions yet');
const said = await page.locator('.conds').textContent();
check(said.includes('do not appear on the emergency card') && said.includes('Care Card') && said.includes('profile'), 'the screen says these are not on the emergency card, a Care Card or a profile');
check((await page.locator('.conds a[href="#/groups/safety"]').count()) === 1 && (await page.locator('.conds a[href="#/groups/profiles"]').count()) >= 1, 'it links to where those are edited');
await page.click('.conds button:has-text("Add an allergy or condition")');
await page.fill('dialog[open] label:has-text("Name") input', 'Peanuts');
await page.fill('dialog[open] label:has-text("Details") input', 'hives');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.conds .card >> text=Peanuts');
check(calls.includes('COND allergy Peanuts'), 'the allergy was sent');
// Trends: a line for a measurement and bars for water, drawn from what was typed, with a table of the same figures.
entries = [
  { id: 'w1', revision: 1, kind: 'measure', metric: 'weight', value: '72.5', unit: 'kg', at: '2026-12-01T08:00:00Z', source: 'manual' },
  { id: 'w2', revision: 1, kind: 'measure', metric: 'weight', value: '72.10', unit: 'kg', at: '2026-12-08T08:00:00Z', source: 'manual' },
  { id: 'b1', revision: 1, kind: 'measure', metric: 'blood_pressure', value: '120/80', unit: 'mmHg', at: '2026-12-01T08:00:00Z', source: 'manual' },
  { id: 'b2', revision: 1, kind: 'measure', metric: 'blood_pressure', value: '118/76', unit: 'mmHg', at: '2026-12-08T08:00:00Z', source: 'manual' },
];
await page.click('[role=tab]:has-text("Trends")');
await page.waitForSelector('.trends figure svg');
check((await page.locator('.trends select option').allInnerTexts()).sort().join() === 'Blood pressure,Weight', 'the trends offer what has two readings: ' + (await page.locator('.trends select option').allInnerTexts()).join());
await page.selectOption('.trends select', 'weight');
check((await page.locator('.trends .readout').textContent()).includes('72.10'), 'the readout shows the figure as typed, not rounded');
await page.locator('.trends circle').first().focus();
check((await page.locator('.trends .readout').textContent()).includes('72.5'), 'focusing a point reads its figure');
await page.click('.trends summary');
check((await page.locator('.trends table tbody tr').count()) === 2, 'the table lists the same points');
await page.selectOption('.trends select', 'blood_pressure');
check((await page.locator('.trends .legend').count()) === 1 && (await page.locator('.trends path.line').count()) === 2, 'two lines and a legend for blood pressure');
if (process.env.SHOTS) await page.screenshot({ path: process.env.SHOTS + '/health-trends-phone.png' });
// Visit notes: private, with questions to ask.
await page.click('[role=tab]:has-text("Visit notes")');
await page.waitForSelector('.visits >> text=private to you');
check((await page.locator('.visits').textContent()).includes('not put on the calendar'), 'the screen says a visit note is not put on the calendar');
await page.click('.visits button:has-text("Add a visit note")');
await page.fill('dialog[open] label:has-text("What the visit is") input', 'Dr Okafor');
await page.fill('dialog[open] label:has-text("The day") input', '2027-01-12');
await page.fill('dialog[open] input[aria-label="Question 1"]', 'Is the cough normal?');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.visits .row-card >> text=Is the cough normal?');
check(calls.includes('VISIT Dr Okafor 2027-01-12 Is the cough normal?'), 'the visit note was sent: ' + calls.filter((c) => c.startsWith('VISIT')).join('|'));
// Illness episodes: private, and a printable summary of the ones picked.
await page.click('[role=tab]:has-text("Illness")');
await page.waitForSelector('.eps >> text=private to you');
await page.click('.eps button:has-text("Add an episode")');
await page.fill('dialog[open] label:has-text("What it was") input', 'Chest cold');
await page.fill('dialog[open] label:has-text("The day it began") input', '2026-12-10');
await page.click('dialog[open] button:has-text("+ Add a note")');
await page.fill('dialog[open] input[aria-label="Note 1"]', 'fever');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('.eps .row-card >> text=fever');
check(calls.includes('EPISODE Chest cold 2026-12-10 fever'), 'the episode was sent');
await page.evaluate(() => { window.print = () => { window.__printed = true; }; });
await page.check('.eps .row-card input[type=checkbox]');
await page.click('.eps button:has-text("Print the chosen episode")');
await page.waitForFunction(() => window.__printed === true);
check((await page.locator('.sheet').textContent()).includes('Chest cold'), 'the printed summary holds the chosen episode');
// Who can read: it says only you until a carer is named, then names them and can end it.
await page.click('[role=tab]:has-text("Who can read")');
await page.waitForSelector('.care >> text=Only you can read your health records');
await page.click('.care button:has-text("Name a carer")');
await page.selectOption('dialog[open] label:has-text("Carer") select', 'm2');
await page.uncheck('dialog[open] label:has-text("measurements") input');
await page.check('dialog[open] label:has-text("record that a dose was given") input');
// Visit notes and illness episodes are off for oneself, and adding needs reading.
check(!(await page.locator('dialog[open] label:has-text("read visit notes") input').isChecked()), 'reading visit notes starts off for my own records');
check(await page.locator('dialog[open] label:has-text("add visit notes") input').isDisabled(), 'adding needs reading first');
await page.check('dialog[open] label:has-text("read visit notes") input');
await page.check('dialog[open] label:has-text("add visit notes") input');
await page.click('dialog[open] button:has-text("Let them read")');
await page.waitForSelector('.care >> text=Jules can read your');
check(calls.includes('CARE m2 water+sleep+medicines+conditions'), 'the carer and the chosen sections were sent: ' + calls.filter((c) => c.startsWith('CARE')).join('|'));
check(!(await page.locator('.care').textContent()).includes('Only you can read'), 'it stops saying only you');
check(calls.includes('LOGDOSES true'), 'allowing doses was sent');
check(calls.includes('EPISODES true true'), 'allowing visit notes and episodes was sent');
check((await page.locator('.care').textContent()).includes('read and add visit notes and illness episodes'), 'the screen says the carer can read and add them');
check((await page.locator('.care').textContent()).includes('can record doses'), 'the screen says the carer can record doses');
if (process.env.SHOT) await page.screenshot({ path: process.env.SHOT });
await page.click('.care button:has-text("End access for Jules")');
await page.waitForSelector('.care >> text=Only you can read your health records');
check(calls.includes('CAREEND'), 'the access was ended');
check(lines.length === 0, 'no console errors: ' + lines.join('|'));
await browser.close();
server.close();
if (failures.length) { console.error('FAIL:\n' + failures.join('\n')); process.exit(1); }
console.log('health e2e ok');

// Browser checks for the Maintenance card (under Groups): adding an asset, a
// service with a cost, and a reading. The API is mocked in memory.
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


const ctx = await browser.newContext({ viewport: { width: 390, height: 1300 }, deviceScaleFactor: 2 });
const page = await ctx.newPage();
const car = { id: 'a1', revision: 1, kind: 'vehicle', name: 'Cedar wagon', location: 'Driveway', parent: '', fields: [], meters: [{ id: 'mt1', name: 'Odometer', unit: 'km' }], archived: false };
const house = { id: 'a2', revision: 1, kind: 'home', name: 'Cedar house', location: '', parent: '', fields: [], meters: [], archived: false };
let ticked = false;
let renewals = [];
let documents = [];
let fills = [];
let binDays = [];
let cardRev = 0;
let cardFields = [];
let assets = [];
let history = [];
const calls = [];
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  const body = req.method() === 'GET' || req.method() === 'DELETE' ? {} : req.postDataJSON?.() ?? {};
  const p = u.pathname;
  if (p === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (p === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: ['maintenance', 'recipes', 'meals', 'pantry', 'tools', 'profiles'].flatMap((area) => ['view', 'create_shared'].map((action) => ({ area, action, allowed: true, source: 'preset' }))) });
  if (p === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
  if (p === '/v1/unread') return json({ counts: {} });
  if (p.endsWith('/open')) return route.fulfill({ status: 204 });
  if (p.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (p === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, managed: false, items: [] });
  if (p === '/v1/groups/g1/home/starters') return route.abort();
  if (p === '/v1/groups/g1/members') return json({ members: [] });
  if (p === '/v1/groups/g1/presets') return json({ presets: [] });
  if (p === '/v1/groups/g1/invitations') return json({ invitations: [] });
  if (p === '/v1/groups/g1/profiles') return json({ profiles: [] });
  if (p === '/v1/groups/g1/contacts') return json({ contacts: [] });
  const base = '/v1/groups/g1/maintenance/assets';
  if (p === base.replace('/assets', '/documents') && req.method() === 'GET') { calls.push(`library ${u.searchParams.get('q') ?? ''}`); return json({ documents: [{ id: 'd1', revision: 1, assets: ['a1', 'a2'], title: 'Owner manual', category: 'manual', tags: ['wagon'], url: 'https://cars.example/manual', blob: '', notes: '', receipt: false }] }); }
  if (p === base && req.method() === 'GET') return json({ assets });
  if (p === base && req.method() === 'POST') { calls.push(`asset ${body.name}`); assets = [car]; return json(car, 201); }
  if (p === base + '/a1' && req.method() === 'PATCH') { calls.push(`edit a1 home=${body.parent} name=${body.name} archived=${body.archived}`); if (body.archived !== undefined) car.archived = body.archived; return json({ ...car, revision: 2, parent: body.parent ?? car.parent }); }
  if (p === base + '/a1' && req.method() === 'GET') {
    return json({ asset: car, rules: [], history, due: [{ rule: { id: 'r1', revision: 1, asset: 'a1', title: 'Oil change', everyDays: 0, meter: 'mt1', everyMeter: 10000, leadDays: 0, leadMeter: 500, enabled: true, assignees: [], effectiveFrom: '', effectiveUntil: '', replaces: '' }, dueAtTotal: 60000, remaining: 400, overdue: false, soon: true }], spend: { visible: true, byCurrency: history.length ? { USD: 62000 } : {} } });
  }
  if (p === base + '/a2/bin-days') {
    if (req.method() === 'POST') { calls.push(`binday ${body.name} ${body.start} ${body.everyWeeks} ${body.calendar}`); binDays = [{ id: 'bd1', revision: 1, asset: 'a2', name: body.name, start: body.start, everyWeeks: body.everyWeeks, calendar: body.calendar, event: 'ev1', reminderMinutes: body.reminderMinutes }]; return json(binDays[0], 201); }
    return json({ binDays });
  }
  if (p.endsWith('/bin-days') && req.method() === 'GET') return json({ binDays: [] });
  if (p === base.replace('/maintenance/assets', '/calendars')) return json({ calendars: [{ id: 'cal1', name: 'Family', color: '#3366cc', icon: '', description: '', audience: { kind: 'everyone' }, revision: 1 }] });
  if (p === base + '/a1/fuel') {
    if (req.method() === 'POST') { calls.push(`fill ${body.quantity} ${body.unit} ${body.full} ${body.reading}`); fills.push({ id: `fl${fills.length}`, revision: 1, asset: 'a1', date: '2026-12-22', meter: body.meter ?? '', reading: body.reading ?? 0, quantity: body.quantity, unit: body.unit, totalCents: body.totalCents ?? 0, currency: body.currency ?? '', full: body.full, notes: '' }); return json(fills[fills.length - 1], 201); }
    return json({ fills, intervals: fills.length > 1 ? [{ from: '2026-12-01', to: '2026-12-22', distance: 500, unit: 'km', litres: 40, fills: 2, rate: 8 }] : [], note: fills.length > 1 ? '' : 'Economy needs two full fills with a meter reading. Add the reading when you fill the tank.' });
  }
  if (p === base + '/a1/card') {
    if (req.method() === 'PUT') { calls.push(`card ${body.fields.map((f) => f.label + (f.onCard ? '+card' : '') + (f.onSheet ? '+sheet' : '')).join(',')}`); cardRev += 1; cardFields = body.fields.map((f, i) => ({ ...f, id: `f${i + 1}` })); }
    return json({ id: cardRev ? 'c1' : undefined, revision: cardRev, asset: 'a1', fields: cardFields });
  }
  if (p === base + '/a1/documents' && req.method() === 'GET') return json({ documents });
  if (p === base + '/a1/documents' && req.method() === 'POST') { calls.push(`document ${body.title} ${body.category} ${body.url} tags=${(body.tags ?? []).join('+')} also=${(body.alsoFor ?? []).join('+')}`); documents = [{ id: 'd1', revision: 1, assets: ['a1', ...(body.alsoFor ?? [])], title: body.title, category: body.category, tags: body.tags ?? [], url: body.url ?? '', blob: '', notes: body.notes ?? '', receipt: false }]; return json(documents[0], 201); }
  if (p.endsWith('/documents') && req.method() === 'GET') return json({ documents: [] });
  if (p.endsWith('/renewals') && req.method() === 'GET') return json({ renewals: p.includes('/a1/') ? renewals : [] });
  if (p === base + '/a1/renewals' && req.method() === 'POST') { calls.push(`renewal ${body.title} ${body.expires}`); renewals = [{ id: 'n1', revision: 1, asset: 'a1', kind: body.kind, title: body.title, expires: body.expires, leadDays: 30, responsible: '', notes: '', history: [] }]; return json(renewals[0], 201); }
  if (p === base + '/a2' && req.method() === 'GET') return json({ asset: house, rules: [], history: [], due: [], spend: { visible: true, byCurrency: {} } });
  if (p === base + '/a2/home-features' || p === base + '/a2/home-features/gutters') {
    if (req.method() === 'PUT') { calls.push(`tick gutters ${body.ticked}`); ticked = body.ticked; }
    return json({ features: [{ id: 'gutters', label: 'Gutters', ticked, jobs: [{ title: 'Clean the gutters', everyDays: 180 }] }, { id: 'furnace', label: 'Furnace or heat pump', ticked: false, jobs: [] }] });
  }
  if (p === base + '/a1/rules/r1/change') { calls.push(`change ${body.everyMeter} ${body.effectiveFrom}`); calls.push(`season ${body.seasonFrom}..${body.seasonTo}`); return json({ id: 'r2' }, 201); }
  if (p === base + '/a1/services') { calls.push(`service ${body.title} ${body.cost?.cents}`); history = [{ id: 'e1', asset: 'a1', rule: '', state: 'done', title: body.title, date: '2026-12-22', notes: '', cost: { id: 'c1', cents: body.cost.cents, currency: 'USD', kind: 'actual', note: '' } }]; return json(history[0], 201); }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"not mocked"}' });
});
await page.goto(base + '#/groups/maintenance');
const box = page.locator('section.card:has(h2:text("Maintenance"))');
await box.waitFor();
await box.locator('text=Nothing here yet').waitFor();
await box.locator('button:has-text("Add an asset")').click();
const dlg = page.locator('dialog[open]');
await dlg.getByLabel('Name', { exact: true }).fill('Cedar wagon');
await dlg.getByLabel('Meter, if it has one', { exact: false }).fill('Odometer');
await dlg.locator('button:has-text("Add")').last().click();
await box.locator('h3:text("Cedar wagon")').waitFor();
check(calls.includes('asset Cedar wagon'), `calls: ${calls}`);
check((await box.innerText()).includes('400 km left'), 'what is due was not shown');
await box.locator('button:has-text("Log a service")').click();
await dlg.getByLabel('What was done').fill('New tyres');
await dlg.getByLabel('Cost', { exact: true }).fill('620');
await dlg.locator('button:has-text("Save")').click();
await box.locator('li:has-text("New tyres")').waitFor();
check(calls.includes('service New tyres 62000'), `calls: ${calls}`);
check((await box.innerText()).includes('620.00 USD'), 'the cost was not shown');
if (shots) await box.screenshot({ path: path.join(shots, 'maintenance-asset-phone.png') });
await box.locator('li:has-text("Oil change") button:has-text("Change schedule")').click();
await dlg.getByLabel('Or every how much use').fill('15000');
await dlg.getByLabel('Starts on').fill('2027-01-05');
await dlg.getByLabel('From month').selectOption('10');
await dlg.getByLabel('From day').selectOption('1');
// A season needs both ends: with one it cannot be saved.
check(await dlg.locator('button:has-text("Change")').last().isDisabled(), 'a one-ended season could be saved');
await dlg.getByLabel('Until month').selectOption('11');
await dlg.getByLabel('Until day').selectOption('30');
if (shots) await dlg.screenshot({ path: path.join(shots, 'maintenance-change-schedule-phone.png') });
await dlg.locator('button:has-text("Change")').last().click();
await page.waitForFunction(() => !document.querySelector('dialog[open]'));
check(calls.includes('change 15000 2027-01-05') && calls.includes('season 10-01..11-30'), `calls: ${calls}`);
await box.locator('button:has-text("Add something that expires")').click();
await dlg.getByLabel('Name', { exact: true }).fill('Car insurance');
await dlg.getByLabel('Expires').fill('2027-03-31');
await dlg.locator('button:has-text("Add")').last().click();
await box.locator('li:has-text("Car insurance: 2027-03-31")').waitFor();
check(calls.includes('renewal Car insurance 2027-03-31'), `calls: ${calls}`);
await box.locator('p:has-text("Economy needs two full fills")').waitFor();
for (const [q, r] of [['40', '10000'], ['40', '10500']]) {
  await box.locator('button:has-text("Log a fill-up")').click();
  await dlg.getByLabel('Quantity').fill(q);
  await dlg.getByLabel('Meter reading').fill(r);
  await dlg.locator('button:has-text("Save")').click();
  await dlg.waitFor({ state: 'detached' });
}
await box.locator('li:has-text("8.0 L/100 km")').waitFor();
check(calls.includes('fill 40 l true 10500'), `calls: ${calls}`);
if (shots) await box.screenshot({ path: path.join(shots, 'maintenance-fuel-phone.png') });
await box.locator('button:has-text("Edit the card")').click();
await dlg.locator('button:has-text("Add a line")').click();
await dlg.getByLabel('Label').fill('Plate');
await dlg.getByLabel('Value').fill('CDR 123');
await dlg.getByLabel('On the card').check();
await dlg.getByLabel('On the sheet').check();
await dlg.locator('button:has-text("Save")').click();
await box.locator('li:has-text("Plate: CDR 123")').waitFor();
check(calls.includes('card Plate+card+sheet'), `calls: ${calls}`);
if (shots) await box.screenshot({ path: path.join(shots, 'maintenance-vehicle-card-phone.png') });
await box.locator('button:has-text("Add a document")').click();
await dlg.getByLabel('Name', { exact: true }).fill('Owner manual');
await dlg.getByLabel('Or a web address').fill('https://cars.example/manual');
await dlg.getByLabel('Tags, separated by commas').fill('wagon, 2019');
await dlg.getByLabel('Note').fill('Page 40 has the fuse box');
await dlg.locator('button:has-text("Keep")').click();
await box.locator('li:has-text("Owner manual")').waitFor();
check(calls.includes('document Owner manual manual https://cars.example/manual tags=wagon+2019 also='), `calls: ${calls}`);
check((await box.locator('li:has-text("Owner manual")').innerText()).includes('wagon, 2019') && (await box.locator('li:has-text("Owner manual")').innerText()).includes('fuse box'), 'tags and note were not shown');
if (shots) await box.screenshot({ path: path.join(shots, 'maintenance-documents-phone.png') });
assets = [car, house];
await box.locator('button:has-text("All assets")').click();
// Moving an asset to a home keeps it where it is in every other respect.
await page.getByRole('tab', { name: 'Vehicles' }).click();
await box.locator('button:has-text("Cedar wagon")').click();
await box.locator('button:has-text("Change")').first().click();
await dlg.getByLabel('Which home').selectOption('a2');
await dlg.locator('button:has-text("Save")').click();
await page.waitForFunction(() => !document.querySelector('dialog[open]'));
check(calls.includes('edit a1 home=a2 name=Cedar wagon archived=undefined'), `calls: ${calls}`);
// Archiving takes it off the list; it can be brought back with everything it had.
await box.locator('button:has-text("Change")').first().click();
await dlg.locator('button:has-text("Archive")').click();
await page.waitForFunction(() => !document.querySelector('dialog[open]'));
check(calls.includes('edit a1 home=undefined name=undefined archived=true'), `calls: ${calls}`);
await box.locator('button:has-text("Archived (1)")').click();
await box.locator('li:has-text("Cedar wagon") button:has-text("Bring back")').click();
await page.getByRole('tab', { name: 'Vehicles' }).click();
await box.locator('button:has-text("Cedar wagon")').first().waitFor();
check(calls.includes('edit a1 home=undefined name=undefined archived=false'), `calls: ${calls}`);
await box.locator('button:has-text("All documents")').click();
await box.locator('li:has-text("Owner manual")').filter({ hasText: 'Cedar wagon, Cedar house' }).waitFor();
check(calls.includes('library '), `calls: ${calls}`);
await box.locator('button:has-text("Close")').last().click();
await page.getByRole('tab', { name: 'Home care' }).click();
await box.locator('button:has-text("Cedar house")').click();
await box.locator('h4:text("What the home has")').waitFor();
await box.locator('label:has-text("Gutters") input').check();
await page.waitForFunction(() => true);
await box.locator('label:has-text("Gutters") input:checked').waitFor();
check(calls.includes('tick gutters true'), `calls: ${calls}`);
await box.locator('button:has-text("Add a collection day")').click();
await dlg.getByLabel('What is collected').fill('Recycling');
await dlg.getByLabel('Next collection date').fill('2026-12-29');
await dlg.getByLabel('Repeats').selectOption('2');
await dlg.locator('button:has-text("Add")').last().click();
await box.locator('li:has-text("Recycling: every 2 weeks")').waitFor();
check(calls.includes('binday Recycling 2026-12-29 2 cal1'), `calls: ${calls}`);
if (shots) await box.screenshot({ path: path.join(shots, 'maintenance-home-phone.png') });

// The QR code names the asset by link, and that link opens the asset after sign-in.
await box.locator('button:has-text("QR code")').click();
await dlg.locator('.code svg').waitFor();
check((await dlg.locator('h3').innerText()) === 'Cedar house', 'the label did not name the asset');
if (shots) await dlg.screenshot({ path: path.join(shots, 'maintenance-qr-phone.png') });
await dlg.locator('button:has-text("Close")').click();
await page.goto(base + '#/groups/maintenance?group=g1&asset=a2');
await page.reload();
await box.locator('h3:text("Cedar house")').waitFor();

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} Maintenance problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('Maintenance browser checks passed');

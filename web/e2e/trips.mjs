// Browser checks for Trips (under Groups): planning a trip, who can see it, adding
// stops, and moving them by keyboard and by dragging. The API is mocked in memory.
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


const ctx = await browser.newContext({ viewport: { width: 390, height: 1400 }, deviceScaleFactor: 2 });
const page = await ctx.newPage();
const calls = [];
let trips = [];
let stops = [];
let bookings = [];
let packing = [];
const trip = (b) => ({ id: 't1', revision: 1, name: b.name, destination: b.destination ?? '', start: b.start ?? '', end: b.end ?? '', notes: b.notes ?? '', travelers: b.travelers ?? [], guests: b.guests ?? [], archived: false, owner: 'm1', audience: { kind: 'selected', ids: ['m1'] } });
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  const body = req.method() === 'GET' || req.method() === 'DELETE' ? {} : req.postDataJSON?.() ?? {};
  const p = u.pathname;
  if (p === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (p === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: ['view', 'create_shared'].map((action) => ({ area: 'trips', action, allowed: true, source: 'preset' })) });
  if (p === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
  if (p === '/v1/unread') return json({ counts: {} });
  if (p.endsWith('/open')) return route.fulfill({ status: 204 });
  if (p.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (p === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, managed: false, items: [] });
  if (p === '/v1/groups/g1/home/starters') return route.abort();
  if (p === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, suspended: false }, { membershipId: 'm2', displayName: 'Mo', isGroupAdmin: false, suspended: false }] });
  if (p === '/v1/groups/g1/presets') return json({ presets: [] });
  if (p === '/v1/groups/g1/invitations') return json({ invitations: [] });
  if (p === '/v1/groups/g1/profiles') return json({ profiles: [] });
  if (p === '/v1/groups/g1/contacts') return json({ contacts: [] });
  if (p === '/v1/groups/g1/polls') { calls.push(`polls ${u.searchParams.get('hostId')}`); return json({ polls: [], canMake: true }); }
  const base = '/v1/groups/g1/trips';
  if (p === base && req.method() === 'GET') return json({ trips });
  if (p === base && req.method() === 'POST') { calls.push(`trip ${body.name} ${body.start}..${body.end} ${(body.travelers ?? []).join('+')} ${(body.guests ?? []).join('+')}`); trips = [trip(body)]; return json(trips[0], 201); }
  if (p === base + '/t1/copy' && req.method() === 'POST') { calls.push(`copy ${body.name} ${body.start}`); return json({ ...trips[0], id: 't9', name: body.name, start: body.start, end: body.end, travelers: body.travelers ?? [], archived: false }, 201); }
  if (p === base + '/t1' && req.method() === 'PATCH') { if (body.archived !== undefined) { calls.push(`archived ${body.archived}`); trips = [{ ...trips[0], archived: body.archived, revision: 3 }]; return json(trips[0]); } calls.push(`edit trip ${body.name}`); trips = [{ ...trips[0], name: body.name, revision: 2 }]; return json(trips[0]); }
  if (p === base + '/t1/audience') { calls.push(`audience ${body.audience.kind}`); trips = [{ ...trips[0], audience: body.audience.kind === 'everyone' ? { kind: 'everyone' } : { kind: 'selected', ids: ['m1'] } }]; return json(trips[0]); }
  if (p === base + '/t1/stops' && req.method() === 'GET') return json({ stops });
  if (p === base + '/t1/stops' && req.method() === 'POST') { calls.push(`stop ${body.kind} ${body.title} ${body.day} ${body.start}`); stops = [...stops, { id: `s${stops.length + 1}`, revision: 1, tripId: 't1', position: stops.length, day: body.day ?? '', kind: body.kind, title: body.title, place: body.place ?? '', start: body.start ?? '', end: body.end ?? '', notes: '' }]; return json(stops.at(-1), 201); }
  if (p === '/v1/groups/g1/checklist-templates') return json({ templates: [{ id: 'tpl1', name: 'Beach weekend', items: ['Sunscreen'], links: [], createdBy: 'm1', createdAt: '2026-12-20T00:00:00Z', updatedAt: '2026-12-20T00:00:00Z' }] });
  if (p === '/v1/groups/g1/calendars') return json({ calendars: [{ id: 'cal1', name: 'Family', color: '#3366cc', icon: '', description: '', audience: { kind: 'everyone' }, revision: 1 }] });
  if (p === base + '/t1/packing' && req.method() === 'GET') return json({ lists: packing });
  if (p === base + '/t1/packing' && req.method() === 'POST') { calls.push(`pack ${body.templateId} ${(body.for ?? []).join('+')}`); packing = [{ id: 'k1', title: 'Lake weekend: Beach weekend' }]; return json(packing[0], 201); }
  if (p === base + '/t1/calendar' && req.method() === 'PUT') { calls.push(`calendar ${body.calendarId}`); trips = [{ ...trips[0], calendar: { calendarId: body.calendarId, eventId: 'e1', zone: body.zone } }]; return json(trips[0]); }
  if (p === base + '/t1/calendar' && req.method() === 'DELETE') { calls.push('uncalendar'); const { calendar, ...rest } = trips[0]; trips = [rest]; return route.fulfill({ status: 204 }); }
  if (p === base + '/t1/bookings' && req.method() === 'GET') return json({ bookings });
  if (p === base + '/t1/bookings' && req.method() === 'POST') { calls.push(`booking ${body.kind} ${body.title} ${body.reference} ${body.expires ?? ''}`.trim()); bookings = [...bookings, { id: `b${bookings.length + 1}`, revision: 1, tripId: 't1', stop: body.stop ?? '', kind: body.kind, title: body.title, provider: body.provider ?? '', reference: body.reference ?? '', notes: '', expires: body.expires ?? '' }]; return json(bookings.at(-1), 201); }
  if (p === base + '/t1/booking-readers') { calls.push(`readers ${body.readers.join('+')}`); trips = [{ ...trips[0], bookingReaders: body.readers }]; return json(trips[0]); }
  if (p === base + '/t1/stop-order') { calls.push(`order ${body.stops.map((s) => s.id + '@' + s.day).join(',')}`); const by = Object.fromEntries(stops.map((s) => [s.id, s])); stops = body.stops.map((s, i) => ({ ...by[s.id], day: s.day, position: i })); return json({ stops }); }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"not mocked"}' });
});
await page.goto(base + '#/groups/trips');
await page.waitForSelector('text=No trips yet');
check(await page.locator('text=Plan a trip').count() >= 1, 'an empty list offers to plan a trip');
await page.click('button:has-text("Plan a trip")');
await page.fill('dialog[open] input >> nth=0', 'Lake weekend');
await page.fill('dialog[open] input >> nth=1', 'Lake Cedar');
await page.fill('dialog[open] input[type=date] >> nth=0', '2027-02-12');
await page.fill('dialog[open] input[type=date] >> nth=1', '2027-02-14');
await page.check('dialog[open] label:has-text("Mo") input');
await page.fill('dialog[open] input >> nth=-1', 'Aunt Wren, Uncle Fir');
if (shots) await page.screenshot({ path: path.join(shots, 'trip-new-phone.png') });
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('[data-testid=who-sees]');
await page.waitForSelector('[data-testid=votes] button:has-text("Make a poll")');
check(calls.some((c) => /^polls t\d*/.test(c) || c.startsWith('polls ')), 'the trip asks for its own polls: ' + calls.join(','));
check(calls.includes('trip Lake weekend 2027-02-12..2027-02-14 m2 Aunt Wren+Uncle Fir'), `the trip was sent: ${calls.join(' | ')}`);
check((await page.textContent('[data-testid=who-sees]')).includes('Only Robin, Mo can see this trip'), 'a new trip says only its maker and travelers see it');
// stops
for (const [kind, title, day, from] of [['lodging', 'Cabin', '2027-02-12', ''], ['activity', 'Canoe', '2027-02-13', '09:30'], ['meal', 'Picnic lunch', '2027-02-13', '']]) {
  await page.click('button:has-text("Add a stop"):not(:has-text("on this day"))');
  await page.selectOption('dialog[open] select >> nth=0', kind);
  await page.fill('dialog[open] input >> nth=0', title);
  await page.selectOption('dialog[open] select >> nth=1', day);
  if (from) await page.fill('dialog[open] input[type=time] >> nth=0', from);
  await page.click('dialog[open] button:has-text("Save")');
  await page.waitForSelector(`[data-stop] >> text=${title}`);
}
check(calls.includes('stop activity Canoe 2027-02-13 09:30'), `a stop with a time: ${calls.join(' | ')}`);
if (shots) await page.screenshot({ path: path.join(shots, 'trip-itinerary-phone.png') });
// keyboard: Alt and the down arrow moves Canoe after the picnic
await page.locator('[data-stop]', { hasText: 'Canoe' }).focus();
await page.keyboard.press('Alt+ArrowDown');
await page.waitForTimeout(400);
check(calls.includes('order s1@2027-02-12,s3@2027-02-13,s2@2027-02-13'), `Alt and an arrow reorders: ${calls.join(' | ')}`);
// drag: Canoe up onto the cabin's day
const from = await page.locator('[data-stop]', { hasText: 'Canoe' }).boundingBox();
const to = await page.locator('[data-stop]', { hasText: 'Cabin' }).boundingBox();
await page.mouse.move(from.x + 20, from.y + 10);
await page.mouse.down();
await page.mouse.move(from.x + 20, from.y - 10, { steps: 4 });
await page.mouse.move(to.x + 20, to.y + 10, { steps: 8 });
await page.mouse.up();
await page.waitForTimeout(400);
check(calls.some((c) => c.startsWith('order') && c.includes('s2@2027-02-12')), `dragging moves a stop to another day: ${calls.join(' | ')}`);
// packing from a template, and the calendar
await page.selectOption('[data-testid=packing] select', 'tpl1');
await page.click('[data-testid=packing] button:has-text("Make the list")');
await page.waitForSelector('[data-testid=packing] >> text=Lake weekend: Beach weekend');
check(calls.includes('pack tpl1 '), `a packing list was made: ${calls.join(' | ')}`);
await page.selectOption('[data-testid=calendar] select', 'cal1');
check((await page.textContent('[data-testid=calendar]')).includes('never the places or bookings'), 'the calendar section says what the entry shows');
await page.click('[data-testid=calendar] button:has-text("Put on the calendar")');
await page.waitForSelector('[data-testid=calendar] >> text=On the calendar as one entry');
check(calls.includes('calendar cal1'), 'the trip was put on the calendar');
await page.click('[data-testid=calendar] button:has-text("Take off the calendar")');
await page.waitForSelector('[data-testid=calendar] >> text=Put on the calendar');
// bookings are sealed and have their own readers
check((await page.textContent('[data-testid=bookings]')).includes('even when the trip is shared with everyone'), 'the bookings section says sharing the trip does not show them');
await page.click('[data-testid=bookings] button:has-text("Add a booking")');
await page.fill('dialog[open] input >> nth=0', 'Harbour Inn');
await page.fill('dialog[open] input >> nth=2', 'CONF-4471');
await page.fill('dialog[open] input[type=date]', '2027-05-01');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForSelector('[data-testid=bookings] >> text=Reference CONF-4471');
check(calls.includes('booking lodging Harbour Inn CONF-4471 2027-05-01'), `a booking was sent: ${calls.join(' | ')}`);
check((await page.textContent('[data-testid=bookings]')).includes('Runs out 2027-05-01'), 'the expiry shows on the booking');
await page.check('[data-testid=bookings] label:has-text("Mo") input');
await page.waitForTimeout(300);
check(calls.includes('readers m2'), `a reader was chosen: ${calls.join(' | ')}`);
if (shots) await page.screenshot({ path: path.join(shots, 'trip-bookings-phone.png') });
// sharing is deliberate
await page.click('button:has-text("Share with everyone")');
check(await page.locator('dialog[open]:has-text("Everyone in this group will be able to see")').count() === 1, 'sharing asks first');
check(!calls.some((c) => c.startsWith('audience')), 'nothing is shared before confirming');
await page.click('dialog[open] button:has-text("Share with everyone")');
await page.waitForTimeout(300);
check(calls.includes('audience everyone'), 'sharing was sent once confirmed');
check((await page.textContent('[data-testid=who-sees]')).includes('Everyone in the group'), 'the line now says the whole group sees it');
// archiving keeps the trip but takes it off the list
await page.click('button:has-text("Archive this trip")');
await page.waitForSelector('[data-testid=archived-note]');
check(calls.includes('archived true'), 'archiving was sent');
await page.click('button:has-text("All trips")');
check((await page.locator('button.tripbtn').count()) === 0, 'an archived trip leaves the list');
await page.click('button:has-text("Archived trips (1)")');
check(await page.locator('[data-testid=archived-trips] button.tripbtn').count() === 1, 'the archived trip is kept under Archived trips');
await page.click('[data-testid=archived-trips] button.tripbtn');
await page.click('button:has-text("Bring this trip back")');
await page.waitForTimeout(300);
check(calls.includes('archived false'), 'bringing it back was sent');
// planning a trip like this one
await page.click('button:has-text("Plan a trip like this")');
check((await page.textContent('[data-testid=copy-note]')).includes('does not bring bookings'), 'the copy dialog says what does not come across');
await page.fill('dialog[open] input[type=date] >> nth=0', '2028-02-11');
await page.fill('dialog[open] input[type=date] >> nth=1', '2028-02-13');
await page.click('dialog[open] button:has-text("Save")');
await page.waitForTimeout(300);
check(calls.some((c) => c.startsWith('copy ') && c.endsWith('2028-02-11')), `a copy was sent: ${calls.join(' | ')}`);
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n')); process.exit(1); }
console.log('trips browser checks passed');

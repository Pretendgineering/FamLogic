// Browser checks for the Map screen: who is sharing with me is worded by how fresh it is, my own
// sharing choices are saved, a pause works, and a place can be added. The API is mocked in memory.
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
let settings = { enabled: false, audience: 'selected', viewers: [], precision: 'approximate', mode: 'indefinite', until: '', history: false, pausedUntil: '', sharing: false };
let places = [{ id: 'p1', ownerId: 'm1', shared: true, name: 'School', icon: '', color: 'blue', shape: 'circle', centre: { lat: 51.5, lng: -0.12 }, radiusM: 300, corners: [], address: '', canEdit: true, updatedAt: '' }];
const people = [
  { membershipId: 'm2', state: 'live', at: new Date().toISOString(), position: { lat: 51.5005, lng: -0.1201, accuracyM: 1000, precision: 'approximate' }, battery: { percent: 42, charging: true } },
  { membershipId: 'm3', state: 'stale', at: new Date(Date.now() - 4 * 3600e3).toISOString(), position: { lat: 51.6, lng: -0.3, accuracyM: 1000, precision: 'approximate' } },
  { membershipId: 'm4', state: 'paused', at: '' },
];
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
const journeys = [];
const zones = [];
await page.route('https://tiles.example.test/**', (route) => route.fulfill({ status: 200, contentType: 'image/png', body: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64') }));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
  if (u.pathname === '/v1/unread') return json({ counts: {} });
  if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
  if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (u.pathname === '/v1/groups/g1/members') return json({ members: ['Robin', 'Casey', 'Sam', 'Pat'].map((n, i) => ({ membershipId: 'm' + (i + 1), displayName: n, isGroupAdmin: i === 0, suspended: false })) });
  if (u.pathname === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: [{ area: 'map', action: 'view', allowed: true, source: 'preset' }] });
  if (u.pathname === '/v1/groups/g1/places' && req.method() === 'GET') return json({ places });
  if (u.pathname === '/v1/groups/g1/places') {
    const b = req.postDataJSON();
    calls.push(`PLACE ${b.name} ${b.centre.lat},${b.centre.lng} ${b.radiusM} ${b.shared}`);
    places = [...places, { id: 'p2', ownerId: 'm1', shared: !!b.shared, name: b.name, icon: '', color: 'blue', shape: 'circle', centre: b.centre, radiusM: b.radiusM, corners: [], address: '', canEdit: true, updatedAt: '' }];
    return json(places[places.length - 1], 201);
  }
  if (u.pathname === '/v1/groups/g1/location/history/days') { calls.push(`DAYS ${u.searchParams.get('person')} ${u.searchParams.get('month')}`); return json(u.searchParams.get('person') === 'm1' ? { days: [{ day: '2026-12-22', points: 2, distanceM: 1100, stays: 1, placeMinutes: 45 }] } : {}, u.searchParams.get('person') === 'm1' ? 200 : 404); }
  if (u.pathname === '/v1/groups/g1/location/history' && req.method() === 'GET') { calls.push(`HISTORY ${u.searchParams.get('person')} ${u.searchParams.get('day')}`); if (u.searchParams.get('person') === 'm3') return route.fulfill({ status: 404, contentType: 'application/json', body: JSON.stringify({ error: 'Not found.' }) }); return json({ points: [{ at: '2026-12-22T08:15:00Z', lat: 10.5, lng: 20.25, accuracyM: 8, precision: 'exact' }] }); }
  if (u.pathname === '/v1/groups/g1/location/history') { calls.push(`HISTORY DELETE ${u.searchParams.get('from') ?? 'all'}`); return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/location/settings' && req.method() === 'GET') return json(settings);
  if (u.pathname === '/v1/groups/g1/location/settings') {
    const b = req.postDataJSON();
    calls.push(`SET ${b.enabled} ${b.audience} ${b.precision} ${b.viewers.join('+')}${b.historyDays !== undefined && b.historyDays !== 30 ? ' keep' + b.historyDays : ''}`);
    settings = { ...b, pausedUntil: settings.pausedUntil, sharing: b.enabled };
    return json(settings);
  }
  if (u.pathname === '/v1/groups/g1/location/pause') {
    calls.push(`PAUSE ${req.method()}`);
    settings = { ...settings, pausedUntil: req.method() === 'POST' ? new Date(Date.now() + 3600e3).toISOString() : '', sharing: req.method() !== 'POST' };
    return json(settings);
  }
  if (u.pathname === '/v1/groups/g1/location/people') return json({ people });
  if (u.pathname === '/v1/groups/g1/location/viewers') return json({ viewers: settings.sharing ? settings.viewers.map((v) => ({ membershipId: v, precision: settings.precision })) : [] });
  if (u.pathname === '/v1/groups/g1/map-services') return json({ tiles: true, tileUrl: 'https://tiles.example.test/{z}/{x}/{y}.png', attribution: 'Test map data', search: true });
  if (u.pathname === '/v1/groups/g1/map-search') { calls.push('SEARCH ' + u.searchParams.get('q')); return json({ results: [{ name: 'Cedar Lake Park, Lakeside', lat: 12.5, lng: 22.25 }] }); }
  if (u.pathname === '/v1/groups/g1/privacy-zones' && req.method() === 'GET') return json({ zones });
  if (u.pathname === '/v1/groups/g1/privacy-zones' && req.method() === 'POST') {
    const b = req.postDataJSON();
    calls.push(`ZONE ${b.name} ${b.mode} ${b.radiusM} ${b.status}`);
    zones.push({ id: 'z1', ...b });
    return json(zones.at(-1), 201);
  }
  if (u.pathname === '/v1/groups/g1/privacy-zones/preview') { calls.push('PREVIEW'); return json({ text: 'Only the words: At school' }); }
  if (u.pathname === '/v1/groups/g1/privacy-zones/z1' && req.method() === 'DELETE') { zones.length = 0; calls.push('ZONE REMOVED'); return route.fulfill({ status: 204 }); }
  const jm = u.pathname.match(/^\/v1\/groups\/g1\/journeys(?:\/(incoming|saved|[^/]+))?(?:\/([^/]+))?$/);
  if (jm) {
    const [, a, b] = jm;
    if (!a && req.method() === 'GET') return json({ journeys: journeys.filter((j) => j.status === 'active') });
    if (!a && req.method() === 'POST') {
      const body = req.postDataJSON();
      calls.push(`JOURNEY ${body.destination} ${body.minutes} ${(body.recipients ?? []).map((r) => `${r.member}:${r.departure ? 'd' : ''}${r.eta ? 'e' : ''}`).join(',')}`);
      journeys.push({ id: 'j1', destination: body.destination, placeId: '', status: 'active', startedAt: '2026-12-23T10:00:00Z', expiresAt: '2026-12-23T13:00:00Z', etaAt: new Date(Date.now() + body.minutes * 60000).toISOString(), etaState: body.minutes ? 'ok' : 'unavailable', recipients: (body.recipients ?? []).map((r) => ({ ...r, name: 'Casey' })) });
      return json(journeys.at(-1), 201);
    }
    if (a === 'incoming') return json({ journeys: [{ id: 'j9', traveller: 'Sam', travellerId: 'm3', destination: 'School', startedAt: '2026-12-23T10:00:00Z', expiresAt: '2026-12-23T13:00:00Z', etaAt: new Date(Date.now() + 12 * 60000).toISOString(), etaState: 'ok', nearAt: '2026-12-23T10:30:00Z' }] });
    if (a === 'saved') return json({ journeys: [] });
    if (b === 'arrive') { journeys[0].status = 'arrived'; calls.push('ARRIVE'); return json(journeys[0]); }
  }
  return route.abort();
});
await page.goto(base + '#/groups/map');
await page.waitForSelector('section.card >> text=Sharing with me');
const map = page.locator('section[aria-label=Map]');
const text = async () => await map.innerText();
let t = await text();
check(t.includes('Casey') && t.includes('Sharing now') && t.includes('At School'), 'a live person inside a saved place is named by it');
check(t.includes('Sam') && t.includes('Last seen 4 hours ago') && t.includes(`Near ${(51.6).toFixed(3)}, ${(-0.3).toFixed(3)}, to about 1 km`), 'an old position is worded as last seen, with how closely it is shown');
check(t.includes('Pat') && t.includes('Paused sharing'), 'a pause shows as paused with no position');
check(t.includes('You are not sharing your position'), 'sharing starts off');
await map.getByLabel('Share my position with this group').check();
await map.getByLabel('Casey', { exact: true }).check();
await map.getByRole('button', { name: 'Save sharing choices' }).click();
await page.waitForSelector('text=Sharing choices saved.');
check(calls.includes('SET true selected approximate m2'), 'the choices were saved: ' + calls.join('|'));
await page.waitForSelector('text=Who can see me now');
check((await text()).includes('Casey to about 1 km'), 'who can see me is listed with how closely');
await map.getByRole('button', { name: 'Pause for an hour' }).click();
await page.waitForSelector('text=Sharing paused.');
await map.getByRole('button', { name: 'Resume sharing' }).waitFor();
await map.getByRole('button', { name: 'Add a place' }).click();
const save = page.locator('dialog[open] button:has-text("Save place")');
check(await save.isDisabled(), 'a nameless place could be saved');
await page.fill('dialog[open] label:has-text("Search for an address") input', 'Cedar Lake');
await page.getByRole('button', { name: 'Find address' }).click();
await page.getByRole('button', { name: 'Cedar Lake Park, Lakeside' }).click();
check(calls.includes('SEARCH Cedar Lake'), 'the typed words were searched');
check((await page.inputValue('dialog[open] label:has-text("Latitude") input')) === '12.5', 'a found address fills the place');
await page.fill('dialog[open] label:has-text("Name") input', 'Gran');
await page.fill('dialog[open] label:has-text("Latitude") input', '51,52');
await page.fill('dialog[open] label:has-text("Longitude") input', '-0.2');
check(await save.isEnabled(), 'a complete place could not be saved');
await save.click();
await page.waitForSelector('text=Place saved.');
check(calls.includes('PLACE Gran 51.52,-0.2 150 false'), 'the place was saved with a comma decimal read correctly');
await page.waitForSelector('.map >> text=Gran');
await page.getByRole('tab', { name: 'Journeys', exact: true }).click();
const jtext = async () => await page.locator('section[aria-label=Journeys]').innerText();
await page.waitForSelector('text=Sam is going to School');
check((await jtext()).includes('Nearly there.'), 'a nearly-there notice shows in words, never a position');
check((await jtext()).includes('About 12 minutes') || (await jtext()).includes('About 11 minutes'), 'an incoming estimate is in words');
await page.getByRole('button', { name: 'I am leaving now' }).waitFor();
check(await page.getByRole('button', { name: 'I am leaving now' }).isDisabled(), 'a journey without a destination could be started');
await page.fill('.journeys label:has-text("Destination") input', 'Soccer practice');
await page.fill('.journeys label:has-text("My estimate") input', '25');
await page.selectOption('.journeys label:has-text("Casey") select', { label: 'My ETA only' });
await page.getByRole('button', { name: 'I am leaving now' }).click();
await page.waitForSelector('text=You are on your way.');
check(calls.includes('JOURNEY Soccer practice 25 m2:e'), 'the journey was started with ETA only for Casey: ' + calls.join('|'));
await page.getByRole('button', { name: 'I got to Soccer practice' }).click();
await page.waitForSelector('text=Arrived.');
check(calls.includes('ARRIVE'), 'arrival was sent');
await page.getByRole('tab', { name: 'People and places', exact: true }).click();
check(await page.locator('figure[aria-label="Map picture"]').count() === 1, 'a map picture is shown when map pictures are on');
check((await page.locator('figure[aria-label="Map picture"] figcaption').innerText()) === 'Test map data', 'the attribution is shown');
check((await page.locator('figure[aria-label="Map picture"] img').first().getAttribute('src')).startsWith('https://tiles.example.test/'), 'tiles come from the configured address');
check(t.includes('Battery 42%, charging'), 'a shared battery is shown beside the person');
check(!t.split('Sam')[1].split('Pat')[0].includes('Battery'), 'nobody else shows a battery');
await page.getByRole('tab', { name: 'Private zones', exact: true }).click();
const zonesCard = page.locator('section[aria-label="Private zones"]');
await page.waitForSelector('text=private zones yet');
check((await zonesCard.innerText()).includes('private zones yet'), 'private zones start empty');
await zonesCard.getByLabel('Name').fill('School gate');
await zonesCard.getByLabel('Latitude').fill('10');
await zonesCard.getByLabel('Longitude').fill('20');
await zonesCard.getByLabel('Inside it, people see').selectOption('status');
await zonesCard.getByLabel('The words').fill('At school');
await zonesCard.getByRole('button', { name: 'What would people see here' }).click();
await page.waitForSelector('text=Only the words: At school');
await zonesCard.getByRole('button', { name: 'Add private zone' }).click();
await page.waitForSelector('text=Private zone added.');
check(calls.includes('ZONE School gate status 150 At school'), 'the zone was saved: ' + calls.join('|'));
check((await zonesCard.innerText()).includes('Words only: At school'), 'the zone is listed in words');
await zonesCard.getByRole('button', { name: 'Remove School gate' }).click();
await page.waitForSelector('text=Private zone removed.');
check(calls.includes('ZONE REMOVED'), 'the zone was removed');
await page.getByRole('tab', { name: 'History', exact: true }).click();
const hist = page.locator('section.card', { has: page.getByRole('heading', { name: 'Location history' }) });
await hist.getByLabel('Keep my detailed history for').selectOption('90');
await hist.getByRole('button', { name: 'Save how long to keep it' }).click();
await page.waitForSelector('text=Older points are removed each night.');
check(calls.some((c) => c.startsWith('SET') && c.endsWith('keep90')), 'the keep period was saved with the sharing choices: ' + calls.join('|'));
await hist.getByLabel('Month (UTC)').fill('2026-12');
await hist.getByRole('button', { name: 'Show the days with history' }).click();
await page.waitForSelector('text=Tue, Dec 22: 2 readings, 1.1 km, 1 stay, 45 min at saved places');
check(calls.includes('DAYS m1 2026-12'), 'the month was asked for');
await hist.getByRole('button', { name: /^Tue, Dec 22/ }).click();
await page.waitForSelector(`text=08:15 UTC, ${(10.5).toFixed(5)}, ${(20.25).toFixed(5)} (exact)`);
check(calls.includes('HISTORY m1 2026-12-22'), 'my own day was replayed');
await hist.getByLabel('Whose day').selectOption({ label: 'Sam' });
await hist.getByRole('button', { name: 'Show that day' }).click();
await page.waitForSelector('text=No history is shared with you for that person on that day.');
await hist.getByRole('button', { name: 'Delete my history' }).click();
await page.waitForSelector('text=All of my history is deleted.');
check(calls.includes('HISTORY DELETE all'), 'all my history was deleted');
await ctx.close();
await browser.close();
server.close();
if (failures.length) { console.error('Map checks failed:\n' + failures.join('\n')); process.exit(1); }
console.log('Map checks passed: freshness words, sharing saved, who can see me, pause, add a place');

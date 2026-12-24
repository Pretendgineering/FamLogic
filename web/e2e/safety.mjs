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
const ctx = await browser.newContext({ viewport: { width: 390, height: 1600 }, geolocation: { latitude: 10.5, longitude: 20.25, accuracy: 15 }, permissions: ['geolocation'] });
const page = await ctx.newPage();
const calls = [];
let contacts = [];
let card = { membershipId: 'm1', name: 'Robin', mine: true, exists: false, conditions: [], allergies: [], medications: [], notes: '', lockScreen: false, updatedAt: '', viewers: [], views: [{ viewerId: 'm2', viewer: 'Casey', at: '2026-12-23T10:00:00Z' }] };
let journeys = [];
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
  if (u.pathname === '/v1/groups/g1/safety/nudges' && req.method() === 'GET') return json({ nudges: [{ id: 'n1', kind: 'call_me', from: 'Casey', fromId: 'm2', to: 'Robin', toId: 'm1', at: '', seen: false }] });
  if (u.pathname === '/v1/groups/g1/safety/nudges') { const b = req.postDataJSON(); calls.push(`NUDGE ${b.kind} ${b.to}`); return json({ id: 'n2', kind: b.kind, from: 'Robin', fromId: 'm1', to: 'Casey', toId: b.to, at: '', seen: false }, 201); }
  if (u.pathname === '/v1/groups/g1/safety/nudges/n1/seen') { calls.push('SEEN n1'); return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/groups/g1/safety/journeys' && req.method() === 'GET') return json({ journeys: journeys });
  if (u.pathname === '/v1/groups/g1/safety/journeys') { const b = req.postDataJSON(); calls.push(`JOURNEY ${b.durationMin} ${b.watchers.join(',')} ${b.practice}`); if (b.shareLocation) calls.push('JOURNEY_SHARES'); journeys = [{ id: 'j1', subject: 'Robin', subjectId: 'm1', destination: b.destination, practice: b.practice, state: 'active', startedAt: '', expiresAt: new Date(Date.now() + 1800000).toISOString(), checkInEveryMin: 0, nextCheckInAt: '', graceMin: 10, extensions: 0, closedAt: '', mine: true, shareLocation: !!b.shareLocation, watching: 'waiting', watchers: b.watchers.map((w) => ({ membershipId: w, name: 'Casey', state: 'requested', requestedAt: '', acknowledgedAt: '' })) }]; return json(journeys[0], 201); }
  if (u.pathname === '/v1/groups/g1/safety/journeys/j1/position') { calls.push('JOURNEY_POSITION'); return json(journeys[0]); }
  if (u.pathname === '/v1/groups/g1/safety/sos/s2/respond') { const b = req.postDataJSON(); calls.push(`SOS_ANSWER ${b.response} ${b.etaMin} ${b.shareDistance === true}`); return json({ id: 's2', subject: 'Casey', subjectId: 'm2', note: '', practice: false, state: 'active', at: '', lastSentAt: '', resolvedAt: '', recipients: [] }); }
  if (u.pathname === '/v1/groups/g1/safety/sos/s1/position') { calls.push('SOS_UPDATE'); return json({ id: 's1', subject: 'Robin', subjectId: 'm1', note: 'Lost', practice: false, state: 'active', at: '', recipients: [] }); }
  if (u.pathname === '/v1/groups/g1/safety/journeys/j1/arrived') { calls.push('ARRIVED'); journeys = journeys.map((j) => ({ ...j, state: 'arrived' })); return json(journeys[0]); }
  if (u.pathname === '/v1/groups/g1/safety/emergency/shared') return json({ people: [{ membershipId: 'm2', name: 'Casey' }] });
  if (u.pathname === '/v1/groups/g1/safety/emergency/m2') { calls.push('OPEN_CARD'); return json({ membershipId: 'm2', name: 'Casey', mine: false, exists: true, conditions: [], allergies: ['Peanuts'], medications: ['Inhaler'], notes: 'Blue bag', lockScreen: false, updatedAt: '' }); }
  if (u.pathname === '/v1/groups/g1/safety/emergency' && req.method() === 'PUT') { const b = req.postDataJSON(); calls.push(`CARD ${b.allergies.join('+')} ${b.viewers.join(',')} ${b.lockScreen}`); card = { ...card, allergies: b.allergies, exists: true, viewers: b.viewers.map((v) => ({ membershipId: v, name: 'Casey' })) }; return json(card); }
  if (u.pathname === '/v1/groups/g1/safety/emergency') return json(card);
  if (u.pathname === '/v1/groups/g1/safety/sos' && req.method() === 'GET') return json({ sos: [{ id: 's1', subject: 'Robin', subjectId: 'm1', note: 'Lost', practice: false, state: 'active', at: '', lastSentAt: '', resolvedAt: '', recipients: [{ membershipId: 'm2', name: 'Casey', state: 'sent', sentAt: '', response: '', etaMin: 0, answeredAt: '' }] }, { id: 's2', subject: 'Casey', subjectId: 'm2', note: '', practice: false, state: 'active', at: '', lastSentAt: '', resolvedAt: '', recipients: [], position: { lat: 10.5, lng: 20.25, accuracyM: 20, at: '2026-12-24T10:00:00Z', live: true } }] });
  if (u.pathname === '/v1/groups/g1/contacts') return json({ contacts: [{ id: 'c1', member: 'm2', name: 'Casey', details: [{ kind: 'phone', label: 'Mobile', value: '(555) 010-0199' }] }] });
  if (u.pathname === '/v1/groups/g1/safety/sos') { const b = req.postDataJSON(); calls.push(`SOS ${b.practice}`); if (b.position) calls.push(`SOS_POSITION ${b.position.lat}`); return json({ id: 's2', subject: 'Robin', subjectId: 'm1', note: '', practice: b.practice, state: 'active', at: '', lastSentAt: '', resolvedAt: '', recipients: [] }, 201); }
  if (u.pathname === '/v1/groups/g1/safety/sos/s1/resolve') { calls.push('SOS_OK'); return json({ id: 's1', subject: 'Robin', subjectId: 'm1', note: 'Lost', practice: false, state: 'resolved', at: '', lastSentAt: '', resolvedAt: '', recipients: [] }); }
  if (u.pathname === '/v1/groups/g1/safety/rides' && req.method() === 'GET') return json({ rides: [{ id: 'r1', asker: 'Casey', askerId: 'm2', note: 'At the pool', status: 'open', at: '', expiresAt: '', answers: [{ membershipId: 'm1', name: 'Robin', answer: '', etaMin: 0, etaState: 'unavailable', answeredAt: '' }] }] });
  if (u.pathname === '/v1/groups/g1/safety/rides') { const b = req.postDataJSON(); calls.push(`RIDE ${b.note} ${b.to.join(',')}`); return json({ id: 'r2', asker: 'Robin', askerId: 'm1', note: b.note, status: 'open', at: '', expiresAt: '', answers: [] }, 201); }
  if (u.pathname === '/v1/groups/g1/safety/rides/r1/answer') { const b = req.postDataJSON(); calls.push(`ANSWER ${b.answer} ${b.etaMin}`); return json({ id: 'r1', asker: 'Casey', askerId: 'm2', note: 'At the pool', status: 'open', at: '', expiresAt: '', answers: [] }); }
  return route.abort();
});
await page.goto(base + '#/groups/safety');
await page.waitForSelector('section[aria-label=Safety]');
const safety = page.locator('section[aria-label=Safety]');
const text = async () => await safety.innerText();
const tab = async (n) => { await safety.getByRole('tab', { name: n, exact: true }).click(); };
check((await text()).includes('does not contact emergency services'), 'the screen says it does not contact emergency services');
await tab('People');
check((await text()).includes('Nobody is chosen, so a check-in tells nobody.'), 'with no contacts it says so');
await tab('Now');
await safety.getByRole('button', { name: 'I am safe' }).click();
await page.waitForSelector('text=You have no contacts chosen, so nobody was told.');
await tab('People');
await safety.getByRole('combobox', { name: /Casey/ }).first().selectOption('primary');
await safety.getByRole('button', { name: 'Save contacts' }).click();
await page.waitForSelector('text=Contacts saved.');
check(calls.includes('CONTACTS m2:primary'), 'contacts saved: ' + calls.join('|'));
check((await text()).includes('A check-in tells Casey.'), 'who will be told is shown');
await tab('Now');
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
await tab('Watch over me');
await safety.getByLabel('Name').fill('Home from school');
await safety.getByLabel('Extra minutes before anyone is told').fill('15');
await safety.getByRole('button', { name: 'Add arrival window' }).click();
await page.waitForSelector('text=Arrival window added.');
check(calls.includes('PLAN Home from school 12345 900-960 15 0 false'), 'the window was saved: ' + calls.join('|'));
check((await text()).includes('Today: waiting'), "today's state is shown");
await safety.getByRole('button', { name: 'Remove Home from school' }).click();
await page.waitForSelector('text=Arrival window removed.');
await tab('Nudges and lifts');
check((await text()).includes('Casey asks you to call'), 'a nudge is worded for its reader');
await safety.getByLabel('Send to').selectOption('m2');
await safety.getByRole('button', { name: 'Heart' }).click();
await page.waitForSelector('text=Sent.');
check(calls.includes('NUDGE heart m2'), 'a nudge was sent: ' + calls.join('|'));
await safety.getByRole('button', { name: 'Dismiss' }).click();
check(calls.includes('SEEN n1'), 'a nudge can be dismissed');
check((await text()).includes('Casey asks for a lift: At the pool') && (await text()).includes('Robin has not answered'), 'a ride request shows its asker and who has not answered');
await safety.getByLabel('Minutes until you get there').fill('12');
await safety.getByRole('button', { name: 'On my way' }).click();
await page.waitForSelector('text=Answered.');
check(calls.includes('ANSWER on_my_way 12'), 'on my way carries my own estimate: ' + calls.join('|'));
await safety.getByLabel('Where, and anything else').fill('Outside the gym');
await safety.getByLabel('Casey').last().check();
await safety.getByRole('button', { name: 'Ask for a lift' }).click();
await page.waitForSelector('text=Asked.');
check(calls.includes('RIDE Outside the gym m2'), 'a ride request was sent with no position: ' + calls.join('|'));
await tab('Now');
check((await text()).includes('Casey: Sent, no answer yet'), 'an SOS row keeps sent apart from answered');
check((await text()).includes('your latest position from outside your private places goes with it'), 'the SOS card says what it shares');
check(await safety.getByRole('button', { name: 'Call Casey' }).count() === 1, 'an SOS from someone with a phone number on their linked card offers Call');
check(await safety.getByRole('button', { name: 'Directions to Casey' }).count() === 1, 'an SOS with a position offers Directions');
check(await safety.getByRole('button', { name: /Call Robin|Directions to Robin/ }).count() === 0, 'my own SOS offers neither');
const share = safety.getByLabel(/Show Casey roughly how far away I am/);
check(await share.isChecked() === false, 'showing my distance is off until I tick it');
await safety.getByLabel(/Minutes until you get there/).fill('12');
await safety.getByRole('button', { name: 'On my way', exact: true }).click();
await page.waitForSelector('text=Answered.');
check(calls.includes('SOS_ANSWER on_my_way 12 false'), 'answering without ticking sends no distance choice: ' + calls.join('|'));
await share.check();
await safety.getByRole('button', { name: 'On my way', exact: true }).click();
for (let i = 0; i < 20 && !calls.includes('SOS_ANSWER on_my_way 12 true'); i++) await page.waitForTimeout(250);
check(calls.includes('SOS_ANSWER on_my_way 12 true'), 'ticking it sends the choice: ' + calls.join('|'));
const sosButton = safety.getByRole('button', { name: 'Hold for SOS' });
// A short press (a tap) sends nothing and does not even start the countdown.
let box = await sosButton.boundingBox();
await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
await page.mouse.down();
await page.waitForTimeout(300);
await page.mouse.up();
await page.waitForTimeout(1500);
check(!(await text()).includes('Sending in'), 'a short press does not start an SOS');
// Holding it until it fills starts the cancel countdown.
await sosButton.scrollIntoViewIfNeeded();
box = await sosButton.boundingBox();
await page.evaluate(() => {
  window.__ev = [];
  const b = [...document.querySelectorAll('button')].find((x) => /SOS/.test(x.textContent ?? '') && x.className.includes('sos'));
  for (const n of ['pointerdown', 'pointerup', 'pointerleave', 'pointercancel', 'lostpointercapture', 'click']) b?.addEventListener(n, () => window.__ev.push(n + '@' + Math.round(performance.now())));
});
await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
await page.mouse.down();
await page.waitForSelector('text=Sending in', { timeout: 15000 }).catch(async (e) => {
  console.log('hold did not start a countdown; events:', await page.evaluate(() => JSON.stringify(window.__ev)), 'button text:', await sosButton.textContent().catch(() => '(gone)'));
  throw e;
});
await page.mouse.up();
await safety.getByRole('button', { name: 'Cancel' }).click();
await page.waitForTimeout(1500);
check(!calls.some((c) => c.startsWith('SOS ')), 'cancelling the countdown sends nothing: ' + calls.join('|'));
await safety.getByLabel('Practice SOS: send nothing').check();
await sosButton.focus();
await page.keyboard.press('Enter');
await page.waitForSelector('text=Practice SOS: nothing was sent.', { timeout: 15000 });
check(calls.includes('SOS true'), 'a practice SOS is sent as practice after the countdown: ' + calls.join('|'));
await safety.getByRole('button', { name: 'I am OK' }).click();
await page.waitForSelector('text=Ended. Your contacts were told.');
check(calls.includes('SOS_OK'), 'I am OK ends my SOS');
check(!calls.includes('SOS_POSITION 10.5'), 'a practice SOS sends no position: ' + calls.join('|'));
await safety.getByLabel('Practice SOS: send nothing').uncheck();
await sosButton.focus();
await page.keyboard.press('Enter');
for (let i = 0; i < 40 && !calls.includes('SOS false'); i++) await page.waitForTimeout(500);
check(calls.includes('SOS false') && calls.includes('SOS_POSITION 10.5'), 'a real SOS carries the device reading: ' + calls.join('|'));
await tab('Watch over me');
await safety.getByLabel('Where to, if you want to say').fill('School');
await safety.getByRole('group', { name: 'Who to ask to watch' }).getByLabel('Casey').check();
await safety.getByLabel('Share where I am with the people watching until this ends').check();
await safety.getByRole('button', { name: 'Start a Safe Journey' }).click();
await page.waitForSelector('text=Waiting for someone to watch.');
check(calls.includes('JOURNEY_SHARES'), 'a journey that was chosen to share says so');
check(calls.includes('JOURNEY 30 m2 false'), 'a journey started with its watcher: ' + calls.join('|'));
check((await text()).includes('Started. Nobody is watching until they say so.'), 'the journey says nobody is watching yet');
await safety.getByRole('button', { name: 'Mark this journey as arrived' }).click();
await page.waitForSelector('text=Marked as arrived.');
check(calls.includes('ARRIVED'), 'a manual safe arrival was sent');
await tab('People');
await safety.getByRole('group', { name: 'Who may read it' }).getByLabel('Casey').waitFor();
await safety.getByText('Who has read it').waitFor();
await safety.getByLabel('Allergies, one per line').fill('Peanuts\nBee stings');
await safety.getByLabel('Let my phone show this card').check();
await safety.getByRole('group', { name: 'Who may read it' }).getByLabel('Casey').check();
await safety.getByRole('button', { name: 'Save my card' }).click();
await page.waitForSelector('text=Saved.');
check(calls.includes('CARD Peanuts+Bee stings m2 true'), 'the card saved with its list and the lock screen choice: ' + calls.join('|'));
check((await text()).includes('Casey read it on 2026-12-23'), 'the owner sees who read the card');
await safety.getByRole('button', { name: "Open Casey's card" }).click();
await page.waitForSelector("text=Peanuts");
check(calls.includes('OPEN_CARD') && (await text()).includes('Opening a card tells its owner.'), 'opening a shared card is said to tell its owner');
await ctx.close();
await browser.close();
server.close();
if (failures.length) {
  console.error('Safety checks failed:\n' + failures.join('\n'));
  process.exit(1);
}
console.log('Safety checks passed: check-in wording, contacts, practice, sent and seen apart, arrival windows');

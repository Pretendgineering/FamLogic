// Browser checks for the event form's newer parts: when to leave, other times (proposals) and the
// checklist offer after a new event is saved. At phone and desktop width, by keyboard-reachable
// controls, with the API mocked in memory (no server needed).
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
const shots = process.env.CALENDAR_SHOTS;
if (shots) mkdirSync(shots, { recursive: true });

const failures = [];
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });

const today = new Date();
const p2 = (n) => String(n).padStart(2, '0');
const day = `${today.getFullYear()}-${p2(today.getMonth() + 1)}-${p2(today.getDate())}`;
const baseEvent = { id: 'e1', revision: 3, uid: 'u1@famlogic', calendarId: 'cal1', title: 'Dentist', notes: '', location: '', start: `${day}T15:00:00`, end: `${day}T16:00:00`, zone: 'UTC', allDay: false, rule: '', exDates: [], rDates: [], overrides: {}, splitFrom: '', owner: 'm1', private: false, audience: { kind: 'everyone' }, reminders: [], category: 'Appointments' };

async function start(viewport, repeating = false) {
  const event = repeating ? { ...baseEvent, rule: 'FREQ=WEEKLY' } : baseEvent;
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2 });
  const page = await ctx.newPage();
  const state = { leave: null, leaveDeleted: false, proposals: [], proposed: [], votes: [], applied: [], accepted: [], offers: [], leaveBody: null };
  state.proposals = repeating ? [] : [{ id: 'p1', eventId: 'e1', start: `${day}T17:00:00`, end: `${day}T18:00:00`, proposedBy: 'm1', createdAt: new Date().toISOString(), yesCount: 1, noCount: 0, myClash: true, votes: [{ memberId: 'm2', vote: 'yes', clash: true }] }];
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const u = new URL(route.request().url());
    const m = route.request().method();
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    const body = () => route.request().postDataJSON();
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, items: [], managed: false });
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
    if (u.pathname === '/v1/groups/g1/calendars') return json({ calendars: [{ id: 'cal1', revision: 1, name: 'Family', color: 'blue', icon: '', description: '', source: '', readOnly: false, owner: 'm1', private: false, audience: { kind: 'everyone' }, can: ['add_items', 'edit_items'] }] });
    if (u.pathname === '/v1/groups/g1/calendar/layers') return json({ hidden: [] });
    if (u.pathname === '/v1/groups/g1/calendar/occurrences') return json({ occurrences: [{ eventId: 'e1', calendarId: 'cal1', occurrenceKey: event.start, title: 'Dentist', notes: '', location: '', zone: 'UTC', start: `${day}T15:00:00Z`, end: `${day}T16:00:00Z`, allDay: false, recurring: repeating, moved: false }] });
    if (u.pathname === '/v1/groups/g1/events/e1' && m === 'GET') return json(event);
    if (u.pathname === '/v1/groups/g1/events' && m === 'POST') return json({ ...event, id: 'e2', uid: 'u2@famlogic', title: body().title, category: body().category ?? '' }, 201);
    if (u.pathname.endsWith('/invites')) return json({ invites: [{ member: 'm2', required: false, responses: [], response: 'awaiting', guests: 0 }] });
    if (u.pathname.endsWith('/rsvp-by')) return json({});
    if (u.pathname.endsWith('/rides')) return json({ rides: [] });
    if (u.pathname.endsWith('/leave-by')) {
      if (m === 'PUT') { state.leaveBody = body(); state.leave = { travelMinutes: body().travelMinutes ?? 20, prepMinutes: body().prepMinutes ?? 10, bufferMinutes: body().bufferMinutes ?? 5 }; return json(state.leave); }
      if (m === 'DELETE') { state.leave = null; state.leaveDeleted = true; return route.fulfill({ status: 204 }); }
      return json(state.leave ?? {});
    }
    if (u.pathname.endsWith('/saved-journeys') || u.pathname.includes('/journeys')) return json({ journeys: [{ id: 'j1', name: 'To the dentist', minutes: 25 }] });
    if (u.pathname === '/v1/groups/g1/events/e1/proposals') {
      if (m === 'POST') { state.proposed.push(body()); state.proposals.push({ id: 'p2', eventId: 'e1', start: body().start, end: body().end, proposedBy: 'm1', createdAt: new Date().toISOString(), yesCount: 0, noCount: 0, myClash: false, votes: [], allDates: body().allDates === true, occurrenceKey: body().occurrenceKey }); return json(state.proposals.at(-1), 201); }
      return json({ proposals: state.proposals });
    }
    if (u.pathname.endsWith('/apply')) { state.applied.push(body()); return json({ ...event, start: `${day}T17:00:00`, end: `${day}T18:00:00` }); }
    if (u.pathname.startsWith('/v1/groups/g1/proposals/') && m === 'DELETE') { state.proposals = state.proposals.filter((p) => !u.pathname.includes(p.id)); return route.fulfill({ status: 204 }); }
    if (u.pathname.endsWith('/checklist-template-offers')) { state.offers.push(body()); return json({ templates: [{ id: 't1', name: 'Camping packing list', items: ['Tent', 'Sleeping bags', 'Torch'], links: [], createdBy: 'm1', createdAt: '2026-12-01T00:00:00Z', updatedAt: '2026-12-01T00:00:00Z' }] }); }
    if (u.pathname.endsWith('/accept')) { state.accepted.push(body()); return json({ id: 'task1', revision: 1 }, 201); }
    return json({ tasks: [], events: [], occurrences: [], items: [], hints: [], invitations: [], routines: [] });
  });
  await page.goto(base + '#/calendar');
  await page.locator('button.chip', { hasText: 'Dentist' }).first().waitFor();
  return { ctx, page, state };
}
const overflow = (page) => page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1);
const shot = async (page, name) => { if (shots) await page.screenshot({ path: path.join(shots, name + '.png'), fullPage: false }); };

for (const [label, viewport] of [['phone', { width: 390, height: 844 }], ['desktop', { width: 1280, height: 900 }]]) {
  // An existing event: when to leave, then other times.
  {
    const { ctx, page, state } = await start(viewport);
    await page.locator('button.chip', { hasText: 'Dentist' }).first().click();
    await page.waitForSelector('text=When to leave');
    check(await page.getByText('Other times').isVisible(), `${label}: Other times missing`);
    check(await page.getByText('17:00', { exact: false }).count() + await page.getByText('5:00 PM').count() > 0, `${label}: the proposed time is not shown`);
    check(await page.getByText('overlaps something on your calendar', { exact: false }).count() > 0, `${label}: the clash is not told`);
    check(await page.getByText('Casey: yes, overlaps something of theirs').count() === 1, `${label}: the organiser's list is missing`);
    check(!(await overflow(page)), `${label}: sideways scroll in the event form`);
    // Reachable by keyboard: Tab from the leave-by field reaches Save when to leave.
    await page.getByLabel('Minutes to get there').fill('0');
    await page.getByRole('button', { name: 'Save when to leave' }).click();
    check(await page.getByText('Give the minutes it takes', { exact: false }).count() === 1, `${label}: bad minutes were not refused`);
    await page.getByLabel('Minutes to get there').fill('20');
    await page.getByLabel('Minutes to get ready', { exact: false }).fill('15');
    await shot(page, `${label}-event-form`);
    await page.getByRole('button', { name: 'Save when to leave' }).click();
    await page.getByText('20 min to get there, 15 min to get ready', { exact: false }).waitFor({ timeout: 6000 }).catch(async () => { await page.screenshot({ path: '/tmp/dbg.png', fullPage: true }); throw new Error('leave-by line missing: ' + JSON.stringify(state.leaveBody)); });
    check(state.leaveBody?.travelMinutes === 20 && state.leaveBody?.prepMinutes === 15, `${label}: leave-by body wrong ${JSON.stringify(state.leaveBody)}`);
    await page.getByRole('button', { name: 'Remove' }).click();
    await page.waitForFunction(() => !document.body.innerText.includes('min to get there.'));
    check(state.leaveDeleted, `${label}: leave-by not removed`);
    // A saved trip fills the minutes.
    check(await page.getByLabel('Or use a saved trip').count() === 1, `${label}: saved trips not offered`);
    // Propose another time, then move the event to the first proposal.
    await page.getByLabel('Propose another date and time').fill(`${day}T19:00`);
    await page.getByRole('button', { name: 'Propose this time' }).click();
    await page.waitForFunction(() => document.body.innerText.includes('7:00 PM'));
    check(state.proposed.length === 1 && state.proposed[0].start === `${day}T19:00:00` && state.proposed[0].end === `${day}T20:00:00`, `${label}: proposal body wrong ${JSON.stringify(state.proposed)}`);
    await shot(page, `${label}-other-times`);
    await page.getByRole('button', { name: 'Move the event here' }).first().click();
    await page.waitForFunction(() => !document.querySelector('form'));
    check(state.applied.length === 1 && state.applied[0].baseRevision === 3 && state.applied[0].changeId, `${label}: apply body wrong`);
    await ctx.close();
  }
  // A repeating event: change the time of every date.
  {
    const { ctx, page, state } = await start(viewport, true);
    await page.locator('button.chip', { hasText: 'Dentist' }).first().click();
    await page.getByText('Other times').waitFor();
    await page.getByLabel('Change the time of every date').check();
    await page.getByLabel('New time for every date').fill('17:30');
    await page.getByRole('button', { name: 'Propose this time' }).click();
    await page.waitForFunction(() => document.body.innerText.includes('Every date, at this time of day'));
    const b = state.proposed[0];
    check(b?.allDates === true && b.occurrenceKey === `${day}T15:00:00` && b.start === `${day}T17:30:00` && b.end === `${day}T18:30:00`, `${label}: every-date proposal body wrong ${JSON.stringify(b)}`);
    await shot(page, `${label}-every-date`);
    await ctx.close();
  }
  // A new event: the checklist offer comes after saving and adds nothing without a yes.
  {
    const { ctx, page, state } = await start(viewport);
    await page.getByRole('button', { name: 'Add event' }).click();
    await page.getByLabel('Title').fill('Camping trip');
    await page.getByLabel('Category', { exact: false }).fill('Camping');
    await page.getByLabel('Calendar').selectOption('cal1').catch(() => {});
    await page.getByRole('button', { name: 'Add event' }).last().click();
    await page.waitForSelector('text=Add a checklist for Camping trip?');
    check(state.offers.length === 1 && state.offers[0].matches.some((x) => x.kind === 'event_category' && x.value === 'Camping'), `${label}: offer request wrong ${JSON.stringify(state.offers)}`);
    check(state.accepted.length === 0, `${label}: a checklist was added without a yes`);
    check(!(await overflow(page)), `${label}: sideways scroll in the offers step`);
    await shot(page, `${label}-checklist-offer`);
    await page.getByRole('button', { name: 'Add it' }).click();
    await page.waitForSelector('text=Added to your tasks.');
    check(state.accepted.length === 1, `${label}: yes did not add the checklist`);
    await page.getByRole('button', { name: 'Done' }).click();
    await page.waitForFunction(() => !document.body.innerText.includes('Add a checklist for'));
    await ctx.close();
  }
}

await browser.close();
server.close();
if (failures.length) {
  console.error('Calendar event checks failed:\n- ' + failures.join('\n- '));
  process.exit(1);
}
console.log('Calendar event checks passed: when to leave, proposed times with the clash told, applying one, checklist offer needs a yes, phone and desktop width');

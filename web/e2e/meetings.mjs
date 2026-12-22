// Browser checks for Family Meetings (under Groups, Tools): plan a meeting, run it,
// take a job, and finish with a summary that makes each accepted task once. The API is mocked in memory.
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
let meeting = null;
let rev = 1;
const calls = [];
let settings = { revision: 0, chairChore: '', standing: [] };
await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  const body = req.method() === 'GET' || req.method() === 'DELETE' ? {} : req.postDataJSON?.() ?? {};
  const p = u.pathname;
  if (p === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
  if (p === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: ['meetings', 'recipes', 'meals', 'pantry', 'tools', 'profiles'].map((area) => ({ area, action: 'view', allowed: true, source: 'preset' })) });
  if (p === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
  if (p === '/v1/unread') return json({ counts: {} });
  if (p.endsWith('/open')) return route.fulfill({ status: 204 });
  if (p.endsWith('/changes')) return json({ changes: [], next: 0 });
  if (p === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, managed: false, items: [] });
  if (p === '/v1/groups/g1/home/starters') return route.abort();
  if (p === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, suspended: false }, { membershipId: 'm2', displayName: 'Mo', isGroupAdmin: false, suspended: false }] });
  if (p === '/v1/groups/g1/tools') return json({ tools: [{ id: 'meeting', label: 'Family meetings', description: 'An agenda.', available: true, enabled: true, hidden: false }] });
  if (p === '/v1/groups/g1/polls') return json({ polls: [], canMake: true });
  const base = '/v1/groups/g1/meetings';
  if (p === base + '/settings' && req.method() === 'GET') return json(settings);
  if (p === base + '/settings' && req.method() === 'PUT') {
    calls.push(`settings ${body.standing.map((x) => x.title).join('|')} chore=${body.chairChore}`);
    settings = { id: 'ms1', revision: settings.revision + 1, chairChore: body.chairChore ?? '', standing: body.standing.map((x, n) => ({ id: x.id ?? 'st' + n, title: x.title, text: '' })) };
    return json(settings);
  }
  if (p === '/v1/groups/g1/chores/occurrences') return json({ occurrences: [{ id: 'o1', choreId: 'c1', title: 'Take out the trash', key: 'k', status: 'open', startsAt: '', dueAt: '', opensAt: '' }] });
  const can = () => (meeting && meeting.state === 'ended' ? [] : ['run', 'volunteer']);
  const out = () => ({ ...meeting, revision: rev, can: can() });
  if (p === base && req.method() === 'GET') return json({ meetings: meeting ? [out()] : [] });
  if (p === base && req.method() === 'POST') {
    calls.push(`create ${body.title} ${body.items.map((i) => i.title).join('|')}`);
    meeting = { id: 'mt1', title: body.title, scheduled: body.scheduled ?? '', state: 'planned', organizer: 'm1', chair: 'm1', minutes: '', endedAt: '', items: body.items.map((i, n) => ({ id: 'i' + n, title: i.title, text: '', notes: '', jobs: [], standing: '', carried: false })) };
    return json(out(), 201);
  }
  if (p === base + '/mt1/start') { calls.push('start'); meeting.state = 'running'; rev++; return json(out()); }
  if (p === base + '/mt1' && req.method() === 'PUT') {
    calls.push(`update ${body.items ? 'items' : ''}${body.minutes ?? ''}`);
    if (body.items) meeting.items = body.items.map((i) => ({ id: i.id, title: i.title, text: i.text ?? '', notes: i.notes ?? '', standing: '', carried: false, jobs: (i.jobs ?? []).map((j, n) => ({ id: j.id ?? 'j' + n, text: j.text, assignee: j.assignee ?? '', due: '', task: false })) }));
    if (body.minutes !== undefined) meeting.minutes = body.minutes;
    rev++;
    return json(out());
  }
  if (p === base + '/mt1/jobs/j0/volunteer') { calls.push(`volunteer ${body.take}`); meeting.items[0].jobs[0].assignee = body.take ? 'm1' : ''; rev++; return json(out()); }
  if (p === base + '/mt1/stars') {
    calls.push(`stars ${body.member} ${body.amount} ${body.reason}`);
    meeting.stars = [...(meeting.stars ?? []), { member: body.member, amount: body.amount, reason: body.reason }];
    rev++;
    return json(out());
  }
  if (p === base + '/mt1/preview') return json({ planned: meeting.items.flatMap((i) => i.jobs.filter((j) => j.assignee).map((j) => ({ item: i.id, job: j.id, text: j.text, assignee: j.assignee, due: '', done: false }))), unassigned: [], minutes: meeting.minutes });
  if (p === base + '/mt1/end') { calls.push(`end ${body.accept}`); meeting.state = 'ended'; rev++; return json(out()); }
  return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"not mocked"}' });
});
await page.goto(base + '#/groups/tools');
await page.locator('button:has-text("Open Family meetings")').click();
const box = page.locator('section[aria-labelledby="mt-h"]');
await box.locator('text=No meetings yet').waitFor();
await box.locator('button:has-text("Plan a meeting")').click();
const dlg = page.locator('dialog[open]');
await dlg.getByLabel('Title').fill('Sunday meeting');
await dlg.getByLabel('Topics, one on each line').fill('Holiday chores\nMoney for the trip');
await dlg.locator('button:has-text("Plan it")').click();
await box.locator('h3:text("Holiday chores")').waitFor();
check(calls.includes('create Sunday meeting Holiday chores|Money for the trip'), `calls: ${calls}`);
await box.locator('text=Chair: Robin').waitFor();
await box.locator('button:has-text("Start the meeting")').click();
await box.getByLabel('Add a job').fill('Wash the car');
await box.locator('button:has-text("Add job")').click();
await box.locator('li:has-text("Wash the car")').waitFor();
await box.locator('li:has-text("Wash the car") button:has-text("I\'ll do it")').click();
await box.locator('li:has-text("Wash the car"):has-text("Robin")').waitFor();
check(calls.includes('volunteer true'), `calls: ${calls}`);
await box.locator('text=Voting or taking a job never gives stars').waitFor();
await box.getByLabel('Who', { exact: true }).last().selectOption({ label: 'Robin' });
await box.getByLabel('Stars', { exact: true }).selectOption('2');
await box.getByLabel('What for').fill('Ran the chores talk');
await box.locator('button:has-text("Give stars")').click();
await box.locator('li:has-text("Robin: 2 stars for Ran the chores talk")').waitFor();
check(calls.includes('stars m1 2 Ran the chores talk'), `calls: ${calls}`);
await box.locator('button:has-text("Make a poll")').waitFor();
if (shots) await box.screenshot({ path: path.join(shots, 'meetings-run-phone.png') });
await box.locator('button:has-text("Next topic")').click();
await box.locator('h3:text("Money for the trip")').waitFor();
await box.locator('button:has-text("Finish")').click();
await dlg.locator('li:has-text("Wash the car")').waitFor();
if (shots) await dlg.screenshot({ path: path.join(shots, 'meetings-finish-phone.png') });
await dlg.locator('button:has-text("Close the meeting")').click();
await box.locator('text=Finished').waitFor();
check(calls.includes('end j0'), `calls: ${calls}`);

// Recurring topics and the rotating chair are set up from the list.
await box.locator('button:has-text("Back to meetings")').click();
await box.locator('button:has-text("Set up")').click();
await dlg.getByLabel('Topics for every meeting, one on each line').fill('Week ahead\nMoney');
await dlg.getByLabel("Chair follows this chore's rotation").selectOption('c1');
if (shots) await dlg.screenshot({ path: path.join(shots, 'meetings-setup-phone.png') });
await dlg.locator('button:has-text("Save")').click();
await dlg.waitFor({ state: 'detached' });
check(calls.includes('settings Week ahead|Money chore=c1'), `calls: ${calls}`);
await box.locator('button:has-text("Set up")').click();
check((await dlg.getByLabel('Topics for every meeting, one on each line').inputValue()) === 'Week ahead\nMoney', 'the saved topics come back');

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} Meetings problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('Meetings browser checks passed');

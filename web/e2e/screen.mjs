// Browser checks for a shared screen at #/screen: it shows a code until a group admin enters it, then runs its
// own profile with no account, follows the remote, and returns to a code when it is locked. API mocked in memory.
import { createServer } from 'node:http';
import { readFileSync, existsSync, mkdirSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';

const here = path.dirname(fileURLToPath(import.meta.url));
const dist = path.join(here, '..', 'dist');
const shots = process.env.SHOTS_DIR;
if (shots) mkdirSync(shots, { recursive: true });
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
let lastIdentify = null;
let identified = false;
const me = () => ({ identified: true, firstName: 'Robin', expiresAt: new Date(Date.now() + 20000).toISOString(), tasks: [{ id: 't2', title: 'Return library books', priority: 'normal', due: '2026-12-24' }] });
const check = (ok, msg) => { if (!ok) failures.push(msg); };
const launch = process.env.A11Y_CHROME ? { executablePath: process.env.A11Y_CHROME } : { channel: 'chrome' };
const browser = await chromium.launch({ ...launch, args: ['--no-sandbox'] });
const page = await (await browser.newContext({ viewport: { width: 1280, height: 720 }, deviceScaleFactor: 1 })).newPage();
const lines = [];
page.on('console', (m) => lines.push(m.text()));
let approved = false;
let locked = false;
const sent = [];
const items = (n) => [{ id: n + 'a', tile: 'clock', w: 2, h: 2, col: 0, row: 0 }, { id: n + 'b', tile: n === 'x' ? 'calendar' : 'meals', w: 2, h: 2, col: 2, row: 0 }];
const profile = {
  id: 'dp1', version: 1, theme: 'forest', orientation: 'landscape', textScale: 100,
  pages: [{ id: 'p1', name: 'Today', columns: 4, pageRows: 2, items: items('x') }, { id: 'p2', name: 'Evening', columns: 4, pageRows: 2, items: items('y') }, { id: 'p3', name: 'Wall', columns: 4, pageRows: 4, items: [{ id: 'wa', tile: 'board', w: 2, h: 2, col: 0, row: 0 }, { id: 'wb', tile: 'family_members', w: 2, h: 1, col: 2, row: 0 }, { id: 'wc', tile: 'wake_up_clock', w: 2, h: 1, col: 2, row: 1 }, { id: 'wd', tile: 'shopping', w: 2, h: 1, col: 0, row: 2 }, { id: 'we', tile: 'maintenance', w: 2, h: 1, col: 2, row: 2 }, { id: 'wg', tile: 'feed', w: 2, h: 1, col: 2, row: 3 }, { id: 'wf', tile: 'picture_frame', w: 2, h: 1, col: 0, row: 3, settings: { seconds: '8' } }] }],
  rotation: { enabled: false, seconds: 30 }, schedule: [],
  dimming: { dimAfterMinutes: 0, nightStart: -1, nightEnd: -1, nightMode: 'dim' },
  timeline: { enabled: true, timelineId: 'tl1', edge: 'bottom', size: 'medium', ticks: true },
};
await page.route('**/v1/**', (route) => {
  const req = route.request();
  const u = new URL(req.url());
  sent.push(req.method() + ' ' + u.pathname + ' ' + (req.headers()['authorization'] ?? ''));
  const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
  if (u.pathname === '/v1/display-pairing') return json({ id: 'dpr1', code: '1234 5678', secret: 'sec_x', expiresAt: new Date(Date.now() + 900000).toISOString() }, 201);
  if (u.pathname === '/v1/display-pairing/dpr1/claim') return json(approved ? { status: 'paired', token: 'dsp_abc' } : { status: 'waiting' });
  if (u.pathname === '/v1/display/calendar/occurrences') {
    const start = new Date(Date.now() + 3600000).toISOString();
    return json({ occurrences: [{ eventId: 'e1', calendarId: 'c1', occurrenceKey: 'k', title: 'Pizza night', notes: '', location: '', zone: 'UTC', start, end: start, allDay: false, recurring: false, moved: false }] });
  }
  if (u.pathname === '/v1/display/meals') return json({ meals: [{ id: 'm1', day: new Date().toISOString().slice(0, 10), slot: 'Dinner', title: 'Lentil soup', servings: 4 }] });
  if (u.pathname === '/v1/display/boards') return json({ boards: [{ id: 'b1', revision: 1, name: 'Kitchen', owner: '', private: false, audience: { kind: 'everyone' }, canPost: false, canRemove: false }], canMakeShared: false, canMakePrivate: false });
  if (u.pathname === '/v1/display/boards/b1/notices') return json({ notices: [{ id: 'n1', revision: 1, boardId: 'b1', author: '', title: '', text: 'Recycling is Thursday', priority: 'normal', pinned: false, posted: new Date().toISOString(), canRemove: false, required: false, acknowledged: false, acknowledgedBy: [] }], canInteract: false });
  if (u.pathname === '/v1/display/profiles') return json({ profiles: [{ id: 'p1', revision: 1, name: 'Pip', preferredName: '', pronouns: '', birthday: '', emoji: 'P', color: '#3366aa', member: '', species: '', memorial: false, mine: false, createdAt: new Date().toISOString(), updatedAt: new Date().toISOString() }] });
  if (u.pathname === '/v1/display/wake-schedules') return json({ schedules: [{ id: 'w1', subjectId: '', label: 'Casey', icon: 'star', color: '#3366aa', homeZone: 'UTC', canEdit: false, days: {} }] });
  if (u.pathname === '/v1/display/wake-schedules/w1/now') return json({ scheduleId: 'w1', label: 'Casey', icon: 'star', color: '#3366aa', state: 'asleep', symbol: 'moon', words: 'Still sleeping', zone: 'UTC', minute: 60, changeAt: new Date(Date.now() + 3600000).toISOString() });
  if (u.pathname === '/v1/display/checklists') return json({ tasks: [{ id: 't1', revision: 1, kind: 'checklist', title: 'Groceries', notes: '', priority: 'normal', status: 'open', start: '', due: '', assignees: [], prerequisites: [], owner: '', waiting: { blocked: false, hidden: 0, blockers: [] }, private: false, audience: { kind: 'everyone' }, completedAt: '', completedBy: '', items: [{ id: 'i1', text: 'Oat milk', done: false }], history: [] }] });
  if (u.pathname === '/v1/display/maintenance/due') return json({ items: [{ assetId: 'a1', assetName: 'Wagon', ruleId: 'r1', title: 'Annual test', overdue: false, soon: true, unit: '', dueOn: new Date(Date.now() + 3 * 86400000).toISOString().slice(0, 10) }] });
  if (u.pathname === '/v1/display/photos') return json({ photos: [{ id: 'ph1', revision: 1, albumId: 'al1', fileId: 'blob_a', caption: 'Beach day', taken: '', added: new Date().toISOString(), canRemove: false }] });
  if (u.pathname === '/v1/display/photos/blob_a/file') return route.fulfill({ status: 200, contentType: 'image/png', body: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64') });
  if (u.pathname === '/v1/display/timeline') return json({ id: 'tl1', ownerId: '', name: 'School day', zone: 'UTC', audience: 'group', rev: 1, canEdit: false, blocks: [{ start: 0, end: 360, label: 'Sleep', emoji: 'Z', color: '#1d3557' }, { start: 360, end: 1320, label: 'Day', emoji: 'D', color: '#ffd166' }, { start: 1320, end: 0, label: 'Night', emoji: 'N', color: '#1d3557' }] });
  if (u.pathname === '/v1/display/feed/posts') return json({ posts: [{ id: 'fp1', revision: 1, author: '', authorName: 'Robin', text: 'Pizza on Friday', pinned: false, posted: new Date().toISOString(), canRemove: false, comments: 0, reactions: [] }], canPost: false, canInteract: false });
  if (u.pathname === '/v1/display/people') return json({ people: [{ membershipId: 'm_robin', firstName: 'Robin' }, { membershipId: 'm_sam', firstName: 'Sam', style: 'pictures' }] });
  if (u.pathname === '/v1/display/identify' && req.method() === 'POST') {
    lastIdentify = req.postDataJSON();
    if (req.postDataJSON().pin !== '2580') return json({ error: 'that did not work' }, 401);
    identified = true;
    return json(me());
  }
  if (u.pathname === '/v1/display/identify' && req.method() === 'DELETE') { identified = false; return route.fulfill({ status: 204 }); }
  if (u.pathname === '/v1/display/me') return json(identified ? me() : { identified: false, tasks: [] });
  if (u.pathname === '/v1/display/notices') return json({ notices: [{ id: 'sn1', kind: 'message', text: 'Dinner in five minutes', endsAt: new Date(Date.now() + 600000).toISOString() }] });
  if (u.pathname === '/v1/display/announcements') return json({ notices: [{ id: 'n9', revision: 1, boardId: 'b1', author: '', title: 'Back door', text: 'The back door is stuck, use the front', priority: 'urgent', pinned: false, posted: new Date().toISOString(), canRemove: false, required: true, acknowledged: false, acknowledgedBy: [] }], canInteract: false });
  if (u.pathname === '/v1/display/screen') {
    if (locked) return json({ error: 'this screen is not paired' }, 401);
    return json({ display: { id: 'ds1', name: 'Kitchen TV', room: 'Kitchen' }, profile, viewer: { modules: ['meals', 'board'], addGroceries: false, timers: false, identify: true, identifySeconds: 20 }, at: new Date().toISOString() });
  }
  return route.abort();
});
await page.goto(base + '#/screen');
await page.waitForSelector('text=Pair this screen');
check((await page.locator('.code').textContent()).trim() === '1234 5678', 'the code is shown large');
check(!sent.some((s) => /\/v1\/(me|groups)\b/.test(s)), 'an unpaired screen asks for nothing but a code');
if (shots) await page.screenshot({ path: path.join(shots, 'screen-pairing.png') });
approved = true;
await page.waitForSelector('[aria-label="Today"]', { timeout: 15000 });
check(sent.some((s) => s.includes('/v1/display/screen Bearer dsp_abc')), 'the screen asks with its own token');
check(await page.locator('.tile').count() === 2, 'the clock and one more tile show');
await page.waitForSelector('text=Pizza night');
check(sent.some((x) => x.includes('/v1/display/calendar/occurrences Bearer dsp_abc')), 'the calendar tile reads through the screen route');
check(!sent.some((x) => /\/v1\/groups\//.test(x)), 'a screen never calls an account route');
check(await page.evaluate(() => document.documentElement.dataset.theme) === 'forest', 'the screen wears the theme its profile names');
check((await page.getByRole('alert').textContent()).includes('Dinner in five minutes'), 'a message sent to the screen shows in words');
check(await page.locator('.bar').count() === 1, 'the day bar shows');
await page.waitForSelector('.bar .block');
check(await page.locator('.bar .block').count() === 3, 'the Timeline blocks are drawn on the bar');
check(await page.locator('.travel').count() === 1 && (await page.locator('.travel').textContent()).length > 0, 'a label travels with the marker');
check((await page.evaluate(() => localStorage.getItem('famlogic.session'))) === null, 'no account is ever stored');
if (shots) await page.screenshot({ path: path.join(shots, 'screen-running.png') });
await page.keyboard.press('ArrowRight');
await page.waitForSelector('[aria-label="Evening"]');
check(await page.locator('text=Evening, paused').count() === 1, 'the remote pauses on the page it chose');
await page.waitForSelector('text=Lentil soup');
await page.keyboard.press('ArrowRight');
await page.waitForSelector('[aria-label="Wall"]');
await page.waitForSelector('text=Recycling is Thursday');
await page.waitForSelector('text=Pip');
await page.waitForSelector('text=Still sleeping');
await page.waitForSelector('text=Oat milk');
await page.waitForSelector('text=Annual test');
await page.waitForSelector('.tile-feed >> text=Pizza on Friday');
check(await page.locator('.tile-feed strong >> text=Robin').count() === 1, 'the feed on a screen names the author by first name');
check(await page.locator('.announce').count() === 1 && (await page.locator('.announce').textContent()).includes('Urgent') && (await page.locator('.announce').textContent()).includes('back door is stuck'), 'an urgent announcement breaks into every page and says it is urgent in words');
await page.waitForSelector('img[alt="Beach day"]');
check(sent.some((x) => x.includes('/v1/display/photos/blob_a/file Bearer dsp_abc')), 'the picture frame fetches pictures with the screen token');
check((await page.locator('img[alt="Beach day"]').getAttribute('src')).startsWith('blob:'), 'a picture is held in memory, not on a public address');
check(sent.some((x) => x.includes('/v1/display/boards/b1/notices Bearer dsp_abc')), 'the board, family and wake clock read through screen routes');
check(!sent.some((x) => /\/v1\/groups\//.test(x)), 'still no account route');
if (shots) await page.screenshot({ path: path.join(shots, 'screen-running-wall.png') });
await page.click('button:has-text("Who is here?")');
await page.click('.names button:has-text("Robin")');
for (const d of '9999') await page.click(`.pad button:text-is("${d}")`);
await page.click('.pad button:text-is("OK")');
await page.waitForSelector('text=That did not work');
check((await page.locator('.dots').textContent()).trim() === '', 'a wrong PIN is cleared');
for (const d of '2580') await page.click(`.pad button:text-is("${d}")`);
await page.click('.pad button:text-is("OK")');
await page.waitForSelector("text=Robin's tasks");
await page.waitForSelector('text=Return library books');
if (shots) await page.screenshot({ path: path.join(shots, 'screen-my-tasks.png') });
check(!sent.some((x) => /\/v1\/groups\//.test(x)), 'identifying uses only screen routes');
await page.click('button:has-text("Done")');
await page.waitForSelector('button:has-text("Who is here?")');
check(await page.locator('text=Return library books').count() === 0, 'nothing of theirs stays on the screen');
await page.click('button:has-text("Who is here?")');
await page.click('.names button:has-text("Sam")');
await page.waitForSelector('text=Sam, press your pictures');
check(await page.locator('.pad').count() === 0, 'a picture PIN shows pictures and no number pad');
check(await page.locator('.pictures button').count() === 8, 'eight pictures to press');
for (const n of ['Sun', 'Star', 'Heart', 'Fish']) await page.click(`.pictures button[aria-label="${n}"]`);
check((await page.locator('.dots').getAttribute('aria-label')) === '4 pictures entered', 'the dots say how many pictures were pressed');
await page.click('button:text-is("OK")');
await page.waitForSelector('text=That did not work');
check(lastIdentify && lastIdentify.membershipId === 'm_sam' && lastIdentify.pin === '1346', 'pictures are sent as the digits they stand for: ' + JSON.stringify(lastIdentify));
await page.click('button:text-is("Cancel")');
await page.keyboard.press('Enter');
check(await page.locator('text=, paused').count() === 0, 'enter resumes');
locked = true;
await page.reload();
await page.waitForSelector('text=Pair this screen', { timeout: 15000 });
check((await page.evaluate(() => localStorage.getItem('famlogic.screen.token'))) === null, 'a locked screen forgets its token');
await browser.close();
server.close();
if (failures.length) { console.error(failures.join('\n') + '\n' + lines.join('\n')); process.exit(1); }
console.log('screen browser checks passed');

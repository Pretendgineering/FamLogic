// Browser checks for the Routines tab: a step is ticked and unticked, more time is
// asked for and given, a routine is started, and New routine will not save without
// a name and a step. The API is mocked in memory.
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
const step = (position, text, o = {}) => ({ position, text, picture: '•', durationKind: 'none', durationSecs: 0, extraSecs: 0, carried: false, missedBefore: false, ...o });
let run = { id: 'rr1', routineId: 'rt1', memberId: 'm1', source: 'scheduled', title: 'Bedtime', startedAt: '2026-12-22T19:00:00Z', complete: false, steps: [step(0, 'Brush teeth'), step(1, 'Pajamas on')], help: [] };
let helpQueue = [];
const bank = [{ id: 'rt1', title: 'Bedtime', kind: 'routine', members: ['m1'], start: '2026-12-20T19:00:00', zone: 'UTC', rule: 'FREQ=DAILY', endsAfterMin: 120, endWhenDone: true, carryover: false, guided: false, retired: false, steps: [{ id: 's1', text: 'Brush teeth' }, { id: 's2', text: 'Pajamas on' }] }];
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
  if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false }, { membershipId: 'm3', displayName: 'Casey', isGroupAdmin: false, suspended: false }] });
  if (u.pathname === '/v1/groups/g1/tasks') return json({ tasks: [] });
  if (u.pathname === '/v1/groups/g1/places') return json({ places: [{ id: 'pl1', name: 'School', shape: 'circle', lat: 1, lng: 2, radiusM: 150, shared: true, canEdit: false }] });
  if (u.pathname === '/v1/groups/g1/members/m1/permissions') return json({ summary: [], entries: [{ area: 'tasks', action: 'assign', allowed: true, source: 'preset' }] });
  const m = u.pathname.match(/^\/v1\/groups\/g1\/routines(?:\/(.*))?$/);
  if (!m) return route.abort();
  const rest = m[1] ?? '';
  calls.push(`${req.method()} ${rest}`);
  if (rest === '' && req.method() === 'GET') return json({ routines: bank });
  if (rest === 'runs') return json({ runs: [run] });
  if (rest === 'help') return json({ help: helpQueue });
  let x = rest.match(/^runs\/rr1\/steps\/(\d+)\/(complete|undo)$/);
  if (x) {
    run.steps[Number(x[1])].doneAt = x[2] === 'complete' ? '2026-12-22T19:05:00Z' : undefined;
    return json(run);
  }
  x = rest.match(/^runs\/rr1\/steps\/(\d+)\/help$/);
  if (x) {
    const h = { id: 'h1', runId: 'rr1', position: Number(x[1]), memberId: 'm1', kind: req.postDataJSON().kind, createdAt: '2026-12-22T19:06:00Z' };
    run.help = [h];
    helpQueue = [h];
    return json(h, 201);
  }
  if (rest === 'help/h1/answer') { run.steps[0].extraSecs = req.postDataJSON().extraSecs; helpQueue = []; run.help = []; return json({}); }
  if (rest === '' && req.method() === 'POST') { calls.push('SAVED ' + (req.postDataJSON().endsOnLeaving ?? '(unset)') + ' ' + (req.postDataJSON().startsOnArriving ?? '(unset)')); return json({ ...bank[0], id: 'rt9' }, 201); }
  if (rest === 'rt1/start') return json({ ...run, id: 'rr2', source: 'manual' }, 201);
  return route.abort();
});
run.steps[1].durationKind = 'suggested';
run.steps[1].durationSecs = 2;
await page.goto(base + '#/tasks');
await page.getByRole('tab', { name: 'Routines' }).click();
await page.waitForSelector('.routines .run');
const routines = page.locator('section[aria-label=Routines]');

check((await routines.innerText()).includes('0 of 2 done'), 'progress was not shown');
await routines.getByRole('button', { name: 'Done: Brush teeth' }).click();
await page.waitForFunction(() => document.querySelector('.routines')?.innerText.includes('1 of 2 done'));
check(calls.includes('POST runs/rr1/steps/0/complete'), 'tick did not reach the server');
await routines.getByRole('button', { name: 'Undo: Brush teeth' }).click();
await page.waitForFunction(() => document.querySelector('.routines')?.innerText.includes('0 of 2 done'));
await routines.getByRole('button', { name: 'Done: Brush teeth' }).click();
await page.waitForFunction(() => document.querySelector('.routines')?.innerText.includes('1 of 2 done'));

await routines.getByRole('button', { name: 'Ask for more time' }).click();
await page.waitForSelector('text=More time asked for');
await page.waitForSelector('text=You would like more time for Pajamas on');
await routines.getByRole('button', { name: 'Give 2 more minutes' }).click();
await page.waitForFunction(() => !document.querySelector('.routines')?.innerText.includes('Waiting for a grown-up'));
check(calls.includes('POST help/h1/answer'), 'answering did not reach the server');

// Guided: one step at a time with a clock. Time up finishes nothing; the person finishes the step.
await routines.getByLabel('Show a message on this device when I finish a routine').check();
await routines.getByRole('button', { name: 'One step at a time' }).click();
await page.waitForSelector('dialog[open] .text >> text=Pajamas on');
await page.waitForSelector('dialog[open] >> text=The time is up');
check((await routines.innerText()).includes('1 of 2 done'), 'time up must not finish the step');
// Cues and clock: a still note by default; the choice of clock is kept on the device.
await page.waitForSelector('dialog[open] >> text=Time is up for this step');
const dlg = page.locator('dialog[open]');
await dlg.locator('summary').click();
await dlg.getByLabel('Clock face').check();
check(await dlg.locator('svg path').count() > 0, 'the clock face was not drawn');
check((await page.evaluate(() => localStorage.getItem('famlogic.guided.cues'))).includes('"clock":"face"'), 'the clock choice was not kept on the device');
await dlg.getByLabel('Show a note').uncheck();
check(await dlg.locator('text=Time is up for this step').count() === 0, 'the note stayed when turned off');
await dlg.getByLabel('Show a note').check();
await page.locator('dialog[open]').getByRole('button', { name: 'Done: Pajamas on' }).click();
await page.waitForSelector('dialog[open] >> text=Every step is done');
await page.locator('dialog[open]').getByRole('button', { name: 'Close' }).click();
await page.waitForSelector('.routines .done >> text=Done for today: Bedtime');
await page.getByRole('button', { name: 'Dismiss' }).click();
check(!(await routines.innerText()).includes('Done for today'), 'the message was not dismissed');
await routines.getByRole('button', { name: 'Start Bedtime' }).click();
await page.waitForFunction(() => true);
check(calls.includes('POST rt1/start'), 'start did not reach the server');

await routines.getByRole('button', { name: 'New routine' }).click();
const save = page.locator('dialog[open] button:has-text("Save routine")');
check(await save.isDisabled(), 'a nameless routine could be saved');
await page.fill('dialog[open] input[maxlength="100"]', 'Morning');
check(await save.isDisabled(), 'a routine with no steps and no people could be saved');
await page.fill('dialog[open] input[maxlength="200"]', 'Make the bed');
await page.locator('dialog[open] label.check', { hasText: 'Casey' }).locator('input').check();
check(await save.isEnabled(), 'a complete routine could not be saved');
await page.locator('dialog[open]').getByLabel('Ends when they leave').selectOption({ label: 'School' });
await page.locator('dialog[open]').getByLabel('Starts when they arrive at').selectOption({ label: 'School' });
await save.click();
for (let i = 0; i < 20 && !calls.includes('SAVED pl1 pl1'); i++) await page.waitForTimeout(250);
check(calls.includes('SAVED pl1 pl1'), 'the places a routine starts on arriving and ends on leaving were not saved: ' + calls.join('|'));

await ctx.close();
await browser.close();
server.close();
if (failures.length) {
  console.error('Routines checks failed:\n' + failures.join('\n'));
  process.exit(1);
}
console.log('Routines checks passed: tick and untick, more time asked and given, start, New routine');

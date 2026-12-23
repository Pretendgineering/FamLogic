// Browser checks for Notifications (under Groups): the group is named, the mode, a
// timed mute, quiet hours with a time zone, the preview level, a setting a Group Admin
// has fixed, the line about urgent notices, and the two profile reminders in one place.
// The API is mocked in memory, so no server is needed. Set SHOTS to also save pictures.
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

const def = (key, label, type, value, extra = {}) => ({ key, label, type, value, source: 'default', locked: false, ...extra });
const fresh = () => ({
  'notice.mode': def('notice.mode', 'Notifications from this group', 'enum', 'all', { allowed: ['all', 'important', 'silent', 'muted'] }),
  'notice.mute_until': def('notice.mute_until', 'Muted until', 'string', null),
  'notice.quiet.enabled': def('notice.quiet.enabled', 'Use quiet hours for this group', 'boolean', false),
  'notice.quiet.start': def('notice.quiet.start', 'Quiet hours start (local time, HH:MM)', 'string', '22:00'),
  'notice.quiet.end': def('notice.quiet.end', 'Quiet hours end (local time, HH:MM)', 'string', '07:00'),
  'notice.timezone': def('notice.timezone', 'Time zone for quiet hours', 'string', 'UTC'),
  'notice.preview': def('notice.preview', 'What a notification shows', 'enum', 'full', { allowed: ['full', 'sender', 'hidden'] }),
  'profiles.size_reminders': def('profiles.size_reminders', 'Remind me when a size on a profile is out of date', 'boolean', true),
  'profiles.vaccine_reminders': def('profiles.vaccine_reminders', 'Remind me when a vaccination is due or overdue', 'boolean', true),
});

async function start(width, scheme, lockPreview = false, homes = []) {
  const ctx = await browser.newContext({ viewport: { width, height: 1300 }, deviceScaleFactor: 2, colorScheme: scheme, timezoneId: 'Europe/London' });
  const page = await ctx.newPage();
  const st = fresh();
  if (lockPreview) Object.assign(st['notice.preview'], { value: 'hidden', source: 'lock', locked: true });
  const calls = [];
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const req = route.request();
    const u = new URL(req.url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }, { groupId: 'g2', groupName: 'Lake', membershipId: 'm9', displayName: 'Robin', isGroupAdmin: false, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, managed: false, items: [] });
    if (u.pathname === '/v1/groups/g1/home/starters') return route.abort();
    if (u.pathname === '/v1/groups/g1/places') return json({ places: homes.map((h, i) => ({ id: 'p' + i, ownerId: 'm1', shared: false, name: h[0], icon: '', color: 'blue', shape: 'circle', centre: { lat: 1, lng: 1 }, radiusM: 100, corners: [], address: '', timeZone: h[1], home: true, canEdit: true, updatedAt: '' })) });
    const m = u.pathname.match(/^\/v1\/groups\/g1\/me\/settings(?:\/([^/]+))?$/);
    if (m) {
      const key = m[1];
      if (!key) return json({ settings: Object.values(st) });
      const body = req.method() === 'PUT' ? req.postDataJSON() : {};
      calls.push(`${req.method()} ${key} ${req.method() === 'PUT' ? JSON.stringify(body.value) : ''}`.trim());
      if (st[key].locked) return json({ error: 'a Group Admin has locked this setting' }, 409);
      if (req.method() === 'DELETE') Object.assign(st[key], { value: key === 'notice.mute_until' ? null : st[key].value, source: 'default' });
      else Object.assign(st[key], { value: body.value, source: 'choice' });
      return json(st[key]);
    }
    return route.abort();
  });
  await page.goto(base + '#/groups/notifications');
  await page.waitForSelector('section.card:has(h2:text-matches("Notifications in"))');
  return { ctx, page, st, calls };
}
const box = (page) => page.locator('section.card:has(h2:text-matches("Notifications in"))');
const shot = async (page, name) => { if (shots) await box(page).screenshot({ path: path.join(shots, name + '.png') }); };

{
  const { ctx, page, st, calls } = await start(390, 'light', true);
  const b = box(page);
  const title = await b.locator('h2').innerText();
  check(title.includes('Cedar'), `the group was not named: ${title}`);
  const text = await b.innerText();
  check(text.includes('for Cedar only'), 'it did not say the choices belong to this group');
  check(text.includes('Urgent notices, such as an SOS, always come through'), 'the urgent line was missing');
  check(await b.getByLabel('All activity').isChecked(), 'the mode did not show All activity');

  await b.getByLabel('Important only').check();
  await page.waitForTimeout(150);
  check(calls.includes('PUT notice.mode "important"'), `calls: ${calls}`);

  await b.getByRole('button', { name: '8 hours' }).click();
  await b.getByText(/^Muted until/).waitFor();
  const mute = calls.find((c) => c.startsWith('PUT notice.mute_until'));
  check(!!mute && /"\d{4}-\d\d-\d\dT[\d:.]+Z"$/.test(mute), `the mute end was not a date and time: ${mute}`);
  await shot(page, 'notifications-muted-phone');
  await b.getByRole('button', { name: 'Unmute' }).click();
  await b.getByRole('button', { name: '1 hour' }).waitFor();
  check(calls.includes('DELETE notice.mute_until'), 'unmuting did not clear the mute');

  // Quiet hours: switching them on sets the zone to this device's, then offers times.
  await b.getByLabel(/Hold alerts during quiet hours/).check();
  await b.getByLabel('From', { exact: true }).waitFor();
  check(calls.includes('PUT notice.timezone "Europe/London"'), `the time zone was not set from the device: ${calls}`);
  check(calls.includes('PUT notice.quiet.enabled true'), 'quiet hours were not switched on');
  await b.getByLabel('From', { exact: true }).fill('21:30');
  await b.getByLabel('From', { exact: true }).dispatchEvent('change');
  await page.waitForTimeout(150);
  check(calls.includes('PUT notice.quiet.start "21:30"'), `calls: ${calls}`);
  check((await b.getByLabel('Time zone').inputValue()) === 'Europe/London', 'the zone did not show');
  check((await b.innerText()).includes('Quiet hours run on Europe/London time'), 'the zone in use was not stated');

  // A setting a Group Admin fixed shows as set, with who set it, and cannot be changed.
  check(await b.getByLabel('Nothing').isChecked(), 'the locked preview did not show its value');
  check(await b.getByLabel('Nothing').isDisabled(), 'a locked setting could be changed');
  check((await b.innerText()).includes('A Group Admin set this for everyone in Cedar.'), 'the lock had no reason');

  // The profile reminders are here, with this group's other settings.
  check((await b.locator('section[aria-label=Reminders] input[type=checkbox]').count()) === 2, 'the profile reminders were not here');
  await b.getByLabel('Remind me when a vaccination is due or overdue').uncheck();
  await page.waitForTimeout(150);
  check(calls.includes('PUT profiles.vaccine_reminders false'), `calls: ${calls}`);
  await shot(page, 'notifications-phone');
  check(st['notice.preview'].value === 'hidden', 'the locked value changed');
  await ctx.close();
}

{
  // A saved home sets the zone, ahead of this device's.
  const { ctx, page, calls } = await start(390, 'light', false, [['Home', 'America/New_York']]);
  await box(page).getByLabel(/Hold alerts during quiet hours/).check();
  await box(page).getByLabel('From', { exact: true }).waitFor();
  check(calls.includes('PUT notice.timezone "America/New_York"'), `the home zone was not used: ${calls}`);
  check(!calls.includes('PUT notice.timezone "Europe/London"'), 'the device zone beat the home zone');
  check((await box(page).innerText()).includes('Quiet hours run on America/New_York time; this device is on Europe/London'), 'the zone in use was not stated');
  await ctx.close();
}

{
  // Homes in two zones: the person picks, nothing is guessed and quiet hours wait for the choice.
  const { ctx, page, calls } = await start(390, 'light', false, [["Mum's", 'Europe/London'], ["Dad's", 'Australia/Sydney']]);
  await box(page).getByLabel(/Hold alerts during quiet hours/).check();
  await page.waitForSelector('[aria-label="Which time zone"]');
  check(!calls.some((c) => c.startsWith('PUT notice.quiet.enabled')), 'quiet hours were switched on before a zone was chosen');
  await box(page).getByRole('button', { name: /Dad's/ }).click();
  await box(page).getByLabel('From', { exact: true }).waitFor();
  check(calls.includes('PUT notice.timezone "Australia/Sydney"'), `calls: ${calls}`);
  await ctx.close();
}

{
  // A zone already chosen is never replaced by a home's.
  const { ctx, page, calls, st } = await start(390, 'light', false, [['Home', 'America/New_York']]);
  Object.assign(st['notice.timezone'], { value: 'Asia/Tokyo', source: 'choice' });
  await page.reload();
  await box(page).getByLabel(/Hold alerts during quiet hours/).waitFor();
  await box(page).getByLabel(/Hold alerts during quiet hours/).check();
  await box(page).getByLabel('From', { exact: true }).waitFor();
  check(!calls.some((c) => c.startsWith('PUT notice.timezone')), `a chosen zone was changed: ${calls}`);
  await ctx.close();
}

{
  const { ctx, page } = await start(1100, 'dark');
  await shot(page, 'notifications-wide-dark');
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} Notifications problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('Notifications checks passed: group named, mode, timed mute, quiet hours and zone, lock, urgent line, profile reminders');

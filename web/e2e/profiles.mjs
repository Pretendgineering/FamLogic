// Browser checks for Profiles (under Groups): the list, a card for someone with
// no account, adding a section, a size's "updated" time, an own card, and a gift
// ideas list that offers no way to include its subject. The API is mocked in
// memory, so no server is needed. Set SHOTS to a folder to also save pictures.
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

const ago = (d) => new Date(Date.now() - d * 86400000).toISOString();
let n = 0;
const card = (o) => ({ id: `p${++n}`, revision: 1, name: '', preferredName: '', pronouns: '', birthday: '', emoji: '', color: '', member: '', species: '', memorial: false, mine: false, createdAt: ago(10), updatedAt: ago(1), ...o });
const sec = (profileId, o) => ({ id: `s${++n}`, profileId, revision: 1, kind: 'likes', title: '', fields: [], audience: { kind: 'everyone' }, sensitive: false, owner: 'm1', updatedAt: ago(1), ...o });

async function start(width, scheme) {
  n = 0;
  const ctx = await browser.newContext({ viewport: { width, height: 1100 }, deviceScaleFactor: 2, colorScheme: scheme });
  const page = await ctx.newPage();
  const db = [card({ name: 'Robin', member: 'm1', mine: true, emoji: '🌲', color: '#bcd9c4', pronouns: 'she/her', birthday: '1988-05-14' }), card({ name: 'Casey', member: 'm2', emoji: '🚲', color: '#f3d9a4', birthday: '2016-04-09' }), card({ name: 'Pip', emoji: '🐣', color: '#f4c6c6', birthday: '2026-03-02' }), card({ name: 'Rex', species: 'Dog', emoji: '🐕', color: '#d9c7a8' })];
  const care = [];
  const vaccines = [];
  const secs = [
    sec('p2', { kind: 'sizes', fields: [{ id: 'f1', label: 'Shoe size', value: '3', updatedAt: ago(70) }, { id: 'f2', label: 'Shirt size', value: '10', updatedAt: ago(3) }] }),
    sec('p2', { kind: 'health', sensitive: true, audience: { kind: 'selected', ids: ['m1'] }, fields: [{ id: 'f3', label: 'Allergies', value: 'Peanuts', updatedAt: ago(30) }] }),
  ];
  const calls = [];
  const diet = [];
  const cc = [];
  const settings = { vaccine: true, locked: false };
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const req = route.request();
    const u = new URL(req.url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    const body = req.method() === 'GET' || req.method() === 'DELETE' || u.pathname.endsWith('/blobs') ? {} : req.postDataJSON?.() ?? {};
    if (u.pathname === '/v1/groups/g1/calendars') return json({ calendars: [{ id: 'cal1', revision: 1, name: 'Family', color: 'blue', icon: '', description: '', source: 'local', readOnly: false, owner: 'm1', private: false, audience: { kind: 'everyone' }, can: ['edit'] }] });
    if (u.pathname === '/v1/groups/g1/contacts') return json({ contacts: [] });
    if (u.pathname === '/v1/groups/g1/blobs' && req.method() === 'POST') { calls.push(`upload ${u.search}`); return json({ id: 'blob1', purpose: 'profile_photo', contentType: 'image/jpeg', name: 'photo.jpg', size: 100 }, 201); }
    if (u.pathname === '/v1/groups/g1/blobs/blob1') return route.fulfill({ status: 200, contentType: 'image/png', body: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAEAAAAAwCAIAAAAuKetIAAAAZElEQVR4nO3PUQkAIBTAwJfTTAYzliH8OITBAtxm7fN1wwUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY8dgEbrCktpP2nuQAAAABJRU5ErkJggg==', 'base64') });
    if (u.pathname === '/v1/me') return json({ accountId: 'a', username: 'robin', deviceId: 'd' });
    if (u.pathname === '/v1/groups') return json({ groups: [{ groupId: 'g1', groupName: 'Cedar', membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, archived: false, suspended: false, deletionState: '' }] });
    if (u.pathname === '/v1/unread') return json({ counts: {} });
    if (u.pathname.endsWith('/open')) return route.fulfill({ status: 204 });
    if (u.pathname.endsWith('/changes')) return json({ changes: [], next: 0 });
    if (u.pathname === '/v1/groups/g1/home') return json({ version: 1, columns: 4, pageRows: 6, managed: false, items: [] });
    if (u.pathname === '/v1/groups/g1/home/starters') return route.abort();
    if (u.pathname === '/v1/groups/g1/members') return json({ members: [{ membershipId: 'm1', displayName: 'Robin', isGroupAdmin: true, suspended: false, preset: 'adult' }, { membershipId: 'm2', displayName: 'Casey', isGroupAdmin: false, suspended: false, preset: 'younger_child' }, { membershipId: 'm3', displayName: 'Jules', isGroupAdmin: false, suspended: false, preset: 'adult' }] });
    if (u.pathname === '/v1/groups/g1/presets') return json({ presets: [] });
    if (u.pathname === '/v1/groups/g1/invitations') return json({ invitations: [] });
    if (u.pathname === '/v1/care-cards/open') {
      const c = cc.find((x) => x.secret === body.secret);
      if (!c || c.revokedAt) return json({ error: 'this care card is not available' }, 404);
      c.opened++;
      return json({ name: 'Casey', recipient: c.recipient, expiresAt: c.expiresAt, allowPrint: c.allowPrint, sections: [{ kind: 'routines', title: '', fields: [{ label: 'Bedtime', value: '7:30' }] }] });
    }
    const cm = u.pathname.match(/^\/v1\/groups\/g1\/care-cards\/([^/]+)\/(preview|access|revoke)$/);
    if (cm) {
      const c = cc.find((x) => x.id === cm[1]);
      if (cm[2] === 'preview') return json({ name: 'Casey', recipient: c.recipient, expiresAt: c.expiresAt, allowPrint: c.allowPrint, sections: [{ kind: 'routines', title: '', fields: [{ label: 'Bedtime', value: '7:30' }] }] });
      if (cm[2] === 'access') return json({ openings: Array(c.opened).fill(new Date().toISOString()) });
      c.revokedAt = new Date().toISOString(); c.live = false;
      return json(c);
    }
    const sm = u.pathname.match(/^\/v1\/groups\/g1\/profile-sections\/([^/]+)(\/audience)?$/);
    if (sm) {
      const s = secs.find((x) => x.id === sm[1]);
      calls.push(`${req.method()} section ${sm[2] ?? ''}`);
      if (!s) return json({ error: 'no such profile' }, 404);
      if (req.method() === 'DELETE') { secs.splice(secs.indexOf(s), 1); return route.fulfill({ status: 204 }); }
      if (sm[2]) { s.audience = body.audience; return json(s); }
      if (body.fields) s.fields = body.fields.map((f, i) => ({ id: f.id ?? `n${++n}`, label: f.label, value: f.value, updatedAt: new Date().toISOString() }));
      s.revision++;
      return json(s);
    }
    if (u.pathname.startsWith('/v1/groups/g1/me/settings')) {
      const key = u.pathname.split('/').slice(6)[0];
      const mine = (k, label, value, locked = false) => ({ key: k, label, type: 'boolean', value, source: locked ? 'lock' : 'default', locked });
      if (!key) return json({ settings: [mine('notice.preview', 'What a notification shows', true), mine('profiles.size_reminders', 'Remind me when a size on a profile is out of date', true), mine('profiles.vaccine_reminders', 'Remind me when a vaccination is due or overdue', settings.vaccine, settings.locked)] });
      calls.push(`${req.method()} setting ${key} ${body.value}`);
      settings.vaccine = req.method() === 'DELETE' ? true : body.value;
      return json({ ...mine(key, 'Remind me when a vaccination is due or overdue', settings.vaccine), source: 'choice' });
    }
    if (u.pathname === '/v1/groups/g1/dietary-tags') {
      if (req.method() === 'POST') { calls.push(`diet ${body.person} ${body.label} ${body.level}`); diet.push({ id: 'dt' + diet.length, revision: 1, person: body.person, kind: body.kind, label: body.label, level: body.level, until: body.until ?? '', source: body.source ?? 'planner' }); return json(diet[diet.length - 1], 201); }
      return json({ tags: diet.filter((t) => t.person === u.searchParams.get('person')) });
    }
    const m = u.pathname.match(/^\/v1\/groups\/g1\/profiles(?:\/([^/]+))?(?:\/([^/]+))?$/);
    if (!m) return route.abort();
    const [, id, sub] = m;
    calls.push(`${req.method()} ${id ?? ''} ${sub ?? ''}`.trim());
    if (!id) {
      if (req.method() === 'GET') return json({ profiles: db });
      const c = card({ name: body.name, preferredName: body.preferredName ?? '', pronouns: body.pronouns ?? '', birthday: body.birthday ?? '', emoji: body.emoji ?? '', color: body.color ?? '', member: body.member ?? '' });
      db.push(c);
      return json(c, 201);
    }
    const p = db.find((x) => x.id === id);
    if (!p) return json({ error: 'no such profile' }, 404);
    if (sub === 'care-log') {
      if (req.method() === 'GET') return json({ entries: [...care].reverse() });
      const recent = care.find((e) => e.kind === body.kind && body.kind === 'fed');
      if (recent && !body.confirm) return json({ error: 'this was already logged a moment ago', recent }, 409);
      const e = { id: `pc${care.length + 1}`, kind: body.kind, note: body.note ?? '', by: 'm2', at: new Date().toISOString() };
      if (!recent) { e.by = 'm2'; }
      care.push(e);
      return json(e, 201);
    }
    if (sub === 'vet-visits') {
      calls.push(`visit ${body.note} next=${body.next ? body.next.date + '/' + body.next.calendar : 'none'}`);
      const e = { id: `pc${care.length + 1}`, kind: 'other', note: `Vet visit · ${body.note}`, by: 'm2', at: new Date().toISOString() };
      care.push(e);
      return json({ entry: e, event: body.next ? 'ev1' : undefined }, 201);
    }
    if (sub === 'vaccines') {
      if (req.method() === 'GET') return json({ vaccines });
      calls.push(`vaccine ${body.name} due=${body.dueOn}`);
      const v = { id: `vx${vaccines.length + 1}`, profileId: p.id, revision: 1, name: body.name, givenOn: body.givenOn ?? '', dueOn: body.dueOn ?? '', notes: body.notes ?? '', audience: { kind: 'everyone' }, owner: 'm2' };
      vaccines.push(v);
      return json(v, 201);
    }
    if (sub === 'photo') { calls.push(`photo ${body.blobId}`); p.photo = body.blobId; p.photoRevision = (p.photoRevision ?? 0) + 1; p.revision++; return json(p); }
    if (sub === 'memorial') { p.memorial = body.memorial; p.revision++; return json(p); }
    if (sub === 'care-cards') {
      if (req.method() === 'GET') return json({ cards: cc.filter((x) => x.profileId === id) });
      const c = { id: `cc${cc.length + 1}`, profileId: id, recipient: body.recipient, template: body.template ?? '', picks: body.picks, allowPrint: !!body.allowPrint, createdBy: 'm1', createdAt: new Date().toISOString(), expiresAt: body.expiresAt, revokedAt: '', live: true, opened: 0, lastOpened: '', secret: 'cc_testsecret' + cc.length };
      cc.push(c);
      calls.push('picks ' + JSON.stringify(body.picks));
      return json({ card: c, secret: c.secret }, 201);
    }
    if (sub === 'sections') {
      const s = sec(id, { kind: body.kind, title: body.title ?? '', fields: (body.fields ?? []).map((f) => ({ id: `n${++n}`, label: f.label, value: f.value, updatedAt: new Date().toISOString() })), sensitive: body.kind === 'health', audience: body.audience ?? (body.kind === 'gifts' ? { kind: 'selected', ids: ['m1', 'm3'] } : { kind: 'everyone' }) });
      secs.push(s);
      return json(s, 201);
    }
    if (sub === 'link') { p.member = body.member; p.revision++; return json(p); }
    if (req.method() === 'GET') return json({ profile: p, sections: secs.filter((s) => s.profileId === id) });
    if (req.method() === 'DELETE') { db.splice(db.indexOf(p), 1); return route.fulfill({ status: 204 }); }
    if (req.method() === 'PATCH') { for (const k of ['name', 'preferredName', 'pronouns', 'birthday', 'emoji', 'color']) if (k in body) p[k] = body[k]; p.revision++; return json(p); }
    return route.abort();
  });
  await page.goto(base + '#/groups/profiles');
  await page.waitForSelector('section.card:has(h2:text("Profiles")) .person');
  return { ctx, page, db, secs, calls, cc, settings };
}
const box = (page) => page.locator('section.card:has(h2:text("Profiles"))');
const shot = async (page, name) => { if (shots) await box(page).screenshot({ path: path.join(shots, name + '.png') }); };

{
  const { ctx, page, db, secs, calls } = await start(390, 'light');
  const names = await box(page).locator('.person .name').allInnerTexts();
  check(names.join() === 'Robin,Casey,Pip,Rex', `people and pets were ${names}`);
  check((await box(page).locator('ul[aria-label=Pets]').innerText()).includes('Dog'), 'the pet list did not name the species');
  check((await box(page).locator('ul[aria-label=People] .person').count()) === 3, 'a pet was listed with the people');
  const pip = box(page).locator('.person', { hasText: 'Pip' });
  check((await pip.innerText()).includes('No account'), 'a card with no account did not say so');
  check((await box(page).locator('.person', { hasText: 'Robin' }).innerText()).includes('You'), 'my own card was not marked');
  await shot(page, 'profiles-list-phone');

  // Reminders: the two profile switches are listed (not the others), and turning one off reaches the server.
  const rem = box(page).locator('section[aria-label=Reminders]');
  check((await rem.locator('input[type=checkbox]').count()) === 2, 'the reminders were not the two profile switches');
  check(!(await rem.innerText()).includes('notification shows'), 'a setting from another area was listed here');
  await rem.getByLabel('Remind me when a vaccination is due or overdue').uncheck();
  await page.waitForFunction(() => true);
  await page.waitForTimeout(150);
  check(calls.includes('PUT setting profiles.vaccine_reminders false'), `calls: ${calls}`);
  await shot(page, 'profiles-reminders-phone');

  // Open Casey: sizes show how long ago each detail changed; health says it is sealed.
  await box(page).locator('.person', { hasText: 'Casey' }).click();
  await page.waitForSelector('.sec');
  const text = await box(page).innerText();
  check(text.includes('Shoe size') && text.includes('updated 2 months ago') && text.includes('updated 3 days ago'), `sizes did not show their ages: ${text}`);
  check(text.includes('Kept sealed.'), 'the health section did not say it is sealed');
  check(text.includes('age 10') || text.includes('age 9'), 'the age was not shown');
  await shot(page, 'profile-card-phone');
  // Food tags: shared on purpose, with no medical detail.
  await box(page).getByRole('button', { name: 'Add a food tag' }).click();
  await box(page).getByLabel('What').fill('Peanuts');
  await box(page).getByRole('button', { name: 'Add', exact: true }).click();
  await box(page).locator('.food li:has-text("Peanuts")').waitFor();
  check((await box(page).locator('.food').innerText()).includes('Must avoid'), 'the food level was not shown');
  check(calls.some((c) => /^diet \S+ Peanuts required$/.test(c)), `calls: ${calls}`);
  await shot(page, 'profile-food-phone');

  // Add a likes section with the starter labels, then fill one.
  await box(page).getByRole('button', { name: 'Add a section' }).click();
  check(!(await box(page).locator('.kinds').innerText()).includes('Sizes'), 'a kind the card has was offered again');
  await box(page).getByRole('button', { name: 'Likes and dislikes' }).click();
  await page.waitForSelector('dialog[open]');
  await page.locator('dialog textarea').first().fill('Pears');
  if (shots) await page.locator('dialog').screenshot({ path: path.join(shots, 'section-editor-phone.png') });
  await page.click('dialog button:has-text("Save")');
  await page.waitForFunction(() => document.body.innerText.includes('Favourite foods'));
  check(secs.some((s) => s.kind === 'likes' && s.profileId === 'p2' && s.fields[0].value === 'Pears'), 'the new section did not reach the server');

  // A gift ideas list: the person it is about is not offered as a reader.
  await box(page).getByRole('button', { name: 'All profiles' }).click();
  await box(page).locator('.person', { hasText: 'Casey' }).click();
  await page.waitForSelector('.sec');
  await box(page).getByRole('button', { name: 'Add a section' }).click();
  await box(page).getByRole('button', { name: 'Gift ideas' }).click();
  await page.waitForSelector('dialog[open]');
  await page.locator('dialog label:has-text("Only the people I choose") input').check();
  const readers = await page.locator('dialog .people label').allInnerTexts();
  check(!readers.some((r) => r.includes('Casey')) && readers.some((r) => r.includes('Robin')), `gift readers were ${readers}`);
  check(await page.locator('dialog label:has-text("Everyone in the group")').count() === 0, 'a gift ideas list offered everyone');
  if (shots) await page.locator('dialog').screenshot({ path: path.join(shots, 'gift-ideas-editor-phone.png') });
  await page.click('dialog button:has-text("Cancel")');

  // Change a card: link the account-less card to Jules.
  await box(page).getByRole('button', { name: 'All profiles' }).click();
  await box(page).locator('.person', { hasText: 'Pip' }).click();
  await page.waitForSelector('.sechead, .head');
  await box(page).getByRole('button', { name: 'Change', exact: true }).first().click();
  await page.waitForSelector('dialog[open]');
  check((await page.locator('dialog select option').allInnerTexts()).join() === 'Nobody (no account),Jules', 'the account choices offered people who already have a card');
  await page.locator('dialog select').selectOption({ label: 'Jules' });
  await page.click('dialog button:has-text("Save")');
  await page.waitForFunction(() => document.body.innerText.includes('Signs in as Jules'));
  check(db.find((p) => p.name === 'Pip').member === 'm3', 'linking did not reach the server');

  // New profile for someone without an account.
  await box(page).getByRole('button', { name: 'All profiles' }).click();
  await box(page).getByRole('button', { name: 'New profile' }).click();
  await page.locator('dialog input[maxlength="100"]').first().fill('Grandma Rae');
  await page.click('dialog button:has-text("Save")');
  await page.waitForFunction(() => document.body.innerText.includes('No account'));
  check(db.some((p) => p.name === 'Grandma Rae' && p.member === ''), 'a new card did not reach the server');
  await ctx.close();
}

{
  // A photo: choose, crop, keep, see it in the circle, take it off.
  const { ctx, page, db, calls } = await start(390, 'light');
  await box(page).locator('.person', { hasText: 'Casey' }).click();
  await box(page).getByRole('button', { name: 'Change', exact: true }).click();
  const dlg = page.locator('dialog[open]');
  await dlg.locator('input[type=file]').setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAEAAAAAwCAIAAAAuKetIAAAAZElEQVR4nO3PUQkAIBTAwJfTTAYzliH8OITBAtxm7fN1wwUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY0oAUNaEEDWtCAFjSgBQ1oQQNa0IAWNKAFDWhBA1rQgBY8dgEbrCktpP2nuQAAAABJRU5ErkJggg==', 'base64') });
  await dlg.getByRole('button', { name: 'Use this photo' }).waitFor();
  await dlg.getByRole('slider', { name: 'Zoom' }).fill('2');
  await dlg.getByRole('button', { name: 'Turn right' }).click();
  if (shots) await dlg.screenshot({ path: path.join(shots, 'profile-photo-crop-phone.png') });
  await dlg.getByRole('button', { name: 'Use this photo' }).click();
  await dlg.getByRole('button', { name: 'Remove photo' }).waitFor();
  check(calls.some((c) => c.startsWith('upload ?purpose=profile_photo')), `calls: ${calls}`);
  check(calls.includes('photo blob1'), `calls: ${calls}`);
  check(db.find((p) => p.name === 'Casey').photo === 'blob1', 'the photo did not reach the server');
  await dlg.locator('.photo img').waitFor();
  await dlg.getByRole('button', { name: 'Remove photo' }).click();
  await dlg.getByRole('button', { name: 'Add a photo' }).waitFor({ state: 'attached' }).catch(() => {});
  await page.waitForFunction(() => !document.querySelector('dialog[open] .photo img'));
  check(db.find((p) => p.name === 'Casey').photo === '', 'the photo was not taken off');
  await ctx.close();
}

{
  // Pets: one tap to say it is fed, a warning if someone just did, and a memorial.
  const { ctx, page, db, calls } = await start(390, 'light');
  await box(page).locator('.person', { hasText: 'Rex' }).click();
  await page.waitForSelector('.care');
  await box(page).getByRole('button', { name: 'Fed', exact: true }).click();
  await page.waitForFunction(() => document.body.innerText.includes('Fed today by Casey'));
  await box(page).getByRole('button', { name: 'Fed', exact: true }).click();
  await page.waitForSelector('text=already logged', { state: 'attached' }).catch(() => {});
  const warn = await box(page).innerText();
  check(warn.includes('logged "fed"'), `no double-feed warning: ${warn}`);
  if (shots) await box(page).screenshot({ path: path.join(shots, 'pet-care-phone.png') });
  await box(page).getByRole('button', { name: 'Log it again' }).click();
  await page.waitForFunction(() => !document.body.innerText.includes('Log it again'));
  await box(page).getByRole('button', { name: 'Vet visit' }).click();
  const vdlg = page.locator('dialog[open]');
  await vdlg.getByLabel('What happened').fill('Booster given');
  await vdlg.getByLabel('Put the next appointment on the calendar').check();
  await vdlg.getByLabel('Date').fill('2027-01-12');
  await vdlg.locator('text=One entry will be added to Family on 2027-01-12').waitFor();
  if (shots) await vdlg.screenshot({ path: path.join(shots, 'pet-vet-visit-phone.png') });
  await vdlg.getByRole('button', { name: 'Record the visit' }).click();
  await page.waitForFunction(() => !document.querySelector('dialog[open]'));
  check(calls.includes('visit Booster given next=2027-01-12/cal1'), `calls: ${calls}`);
  await box(page).getByRole('button', { name: 'Add a vaccination' }).click();
  const xdlg = page.locator('dialog[open]');
  await xdlg.getByLabel('Vaccine').fill('Rabies');
  await xdlg.getByLabel('Next due').fill('2020-01-01');
  await xdlg.getByRole('button', { name: 'Keep' }).click();
  await page.waitForFunction(() => document.body.innerText.includes('Rabies') && document.body.innerText.includes('overdue'));
  check(calls.includes('vaccine Rabies due=2020-01-01'), `calls: ${calls}`);
  if (shots) await box(page).screenshot({ path: path.join(shots, 'pet-vaccines-phone.png') });
  await box(page).getByRole('button', { name: 'Make a memorial' }).click();
  await page.waitForFunction(() => document.body.innerText.includes('memorial profile'));
  check((await box(page).locator('.care .btns').count()) === 0, 'care buttons showed on a memorial');
  check(db.find((p) => p.name === 'Rex').memorial === true, 'the memorial did not reach the server');
  const kindsOffered = await (async () => { await box(page).getByRole('button', { name: 'Add a section' }).click(); return box(page).locator('.kinds').innerText(); })();
  check(kindsOffered.includes('Feeding and walks') && !kindsOffered.includes('Sizes'), `a pet was offered: ${kindsOffered}`);
  await ctx.close();
}

{
  // Care Cards: pick details, see the link once, preview as the recipient, stop it.
  const { ctx, page, calls, cc } = await start(390, 'light');
  await box(page).locator('.person', { hasText: 'Casey' }).click();
  await page.waitForSelector('.cc');
  await box(page).getByRole('button', { name: 'New care card' }).click();
  await page.waitForSelector('dialog[open]');
  const offered = await page.locator('dialog legend').allInnerTexts();
  check(!offered.some((l) => l.includes('Gift')), `gift ideas were offered: ${offered}`);
  await page.locator('dialog input[maxlength="80"]').fill('Sam the sitter');
  const ticked = await page.locator('dialog fieldset input:checked').count();
  check(ticked >= 1, 'the babysitter template ticked nothing');
  if (shots) await page.locator('dialog').screenshot({ path: path.join(shots, 'care-card-editor-phone.png') });
  await page.click('dialog button:has-text("Make card")');
  await page.waitForFunction(() => document.body.innerText.includes('Care card ready'));
  const link = await page.locator('dialog input.link').inputValue();
  check(link.includes('/#/care/cc_testsecret'), `link was ${link}`);
  check(calls.some((c) => c.startsWith('picks') && !c.includes('gifts')), 'the picks were not sent');
  await page.click('dialog button:has-text("Done")');
  await page.waitForSelector('.cc .row');
  check((await page.locator('.cc .row').first().innerText()).includes('Sam the sitter'), 'the card was not listed');
  // The recipient opens the link in a fresh page with no sign-in.
  const guest = await ctx.browser().newContext({ viewport: { width: 390, height: 900 }, deviceScaleFactor: 2 });
  const gp = await guest.newPage();
  await gp.route('**/v1/**', (route) => {
    const req = route.request();
    const c = cc[0];
    if (new URL(req.url()).pathname === '/v1/care-cards/open' && req.postDataJSON().secret === c.secret && !c.revokedAt) { c.opened++; return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ name: 'Casey', recipient: c.recipient, expiresAt: c.expiresAt, allowPrint: false, sections: [{ kind: 'routines', title: '', fields: [{ label: 'Bedtime', value: '7:30' }] }] }) }); }
    return route.fulfill({ status: 404, contentType: 'application/json', body: '{"error":"this care card is not available"}' });
  });
  await gp.goto(link.replace(/^https?:\/\/[^/]+\//, base));
  await gp.waitForSelector('.care');
  const text = await gp.locator('main').innerText();
  check(text.includes('Bedtime') && !text.includes('Sign in'), `recipient page: ${text}`);
  if (shots) await gp.screenshot({ path: path.join(shots, 'care-card-recipient-phone.png') });
  cc[0].revokedAt = 'x';
  await gp.reload();
  await gp.waitForSelector('text=This care card is not available');
  await guest.close();
  // Preview and stop.
  await box(page).locator('.cc .row').first().click();
  await page.waitForSelector('dialog[open] .care');
  check((await page.locator('dialog').innerText()).includes('exactly what Sam the sitter sees'), 'the preview did not say it matches');
  await ctx.close();
}

{
  const { ctx, page } = await start(1100, 'dark');
  await box(page).locator('.person', { hasText: 'Casey' }).click();
  await page.waitForSelector('.sec');
  await shot(page, 'profile-card-wide-dark');
  await ctx.close();
}

await browser.close();
server.close();
if (failures.length) {
  console.error(`${failures.length} Profiles problems:\n` + failures.join('\n'));
  process.exit(1);
}
console.log('Profiles checks passed: list, no-account tag, sizes ages, sealed note, add section, gift readers, link account, new card');

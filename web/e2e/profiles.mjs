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
const card = (o) => ({ id: `p${++n}`, revision: 1, name: '', preferredName: '', pronouns: '', birthday: '', emoji: '', color: '', member: '', mine: false, createdAt: ago(10), updatedAt: ago(1), ...o });
const sec = (profileId, o) => ({ id: `s${++n}`, profileId, revision: 1, kind: 'likes', title: '', fields: [], audience: { kind: 'everyone' }, sensitive: false, owner: 'm1', updatedAt: ago(1), ...o });

async function start(width, scheme) {
  n = 0;
  const ctx = await browser.newContext({ viewport: { width, height: 1100 }, deviceScaleFactor: 2, colorScheme: scheme });
  const page = await ctx.newPage();
  const db = [card({ name: 'Robin', member: 'm1', mine: true, emoji: '🌲', color: '#bcd9c4', pronouns: 'she/her', birthday: '1988-05-14' }), card({ name: 'Casey', member: 'm2', emoji: '🚲', color: '#f3d9a4', birthday: '2016-04-09' }), card({ name: 'Pip', emoji: '🐣', color: '#f4c6c6', birthday: '2026-03-02' })];
  const secs = [
    sec('p2', { kind: 'sizes', fields: [{ id: 'f1', label: 'Shoe size', value: '3', updatedAt: ago(70) }, { id: 'f2', label: 'Shirt size', value: '10', updatedAt: ago(3) }] }),
    sec('p2', { kind: 'health', sensitive: true, audience: { kind: 'selected', ids: ['m1'] }, fields: [{ id: 'f3', label: 'Allergies', value: 'Peanuts', updatedAt: ago(30) }] }),
  ];
  const calls = [];
  await page.addInitScript(() => localStorage.setItem('famlogic.session', JSON.stringify({ token: 't', deviceId: 'd', accountId: 'a' })));
  await page.route('**/v1/**', (route) => {
    const req = route.request();
    const u = new URL(req.url());
    const json = (b, status = 200) => route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(b) });
    const body = req.method() === 'GET' || req.method() === 'DELETE' ? {} : req.postDataJSON?.() ?? {};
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
  await page.goto(base + '#/groups');
  await page.waitForSelector('section.card:has(h2:text("Profiles")) .person');
  return { ctx, page, db, secs, calls };
}
const box = (page) => page.locator('section.card:has(h2:text("Profiles"))');
const shot = async (page, name) => { if (shots) await box(page).screenshot({ path: path.join(shots, name + '.png') }); };

{
  const { ctx, page, db, secs } = await start(390, 'light');
  const names = await box(page).locator('.person .name').allInnerTexts();
  check(names.join() === 'Robin,Casey,Pip', `people were ${names}`);
  const pip = box(page).locator('.person', { hasText: 'Pip' });
  check((await pip.innerText()).includes('No account'), 'a card with no account did not say so');
  check((await box(page).locator('.person', { hasText: 'Robin' }).innerText()).includes('You'), 'my own card was not marked');
  await shot(page, 'profiles-list-phone');

  // Open Casey: sizes show how long ago each detail changed; health says it is sealed.
  await box(page).locator('.person', { hasText: 'Casey' }).click();
  await page.waitForSelector('.sec');
  const text = await box(page).innerText();
  check(text.includes('Shoe size') && text.includes('updated 2 months ago') && text.includes('updated 3 days ago'), `sizes did not show their ages: ${text}`);
  check(text.includes('Kept sealed.'), 'the health section did not say it is sealed');
  check(text.includes('age 10') || text.includes('age 9'), 'the age was not shown');
  await shot(page, 'profile-card-phone');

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
  await page.locator('dialog input').first().fill('Grandma Rae');
  await page.click('dialog button:has-text("Save")');
  await page.waitForFunction(() => document.body.innerText.includes('No account'));
  check(db.some((p) => p.name === 'Grandma Rae' && p.member === ''), 'a new card did not reach the server');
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
